package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/iacp/gateway/pkg/transpiler"
)

// Config holds all gateway configuration.
type Config struct {
	Port            string
	UpstreamBaseURL string
	UpstreamAPIKey  string
	UpstreamModel   string
	EnableTranspile bool
	EnableFinOps    bool
	SchemaLockDepth int
	StrictSchema    bool
}

// GatewayHandler is the main HTTP handler for the IACP Gateway proxy.
type GatewayHandler struct {
	cfg    Config
	client *http.Client
	finOps *transpiler.FinOpsLogger
}

// NewGatewayHandler creates a new gateway handler.
func NewGatewayHandler(cfg Config) *GatewayHandler {
	return &GatewayHandler{
		cfg:    cfg,
		client: &http.Client{Timeout: 120 * time.Second},
		finOps: transpiler.NewFinOpsLogger(),
	}
}

// ServeHTTP handles incoming requests, optimizes them, and forwards to the upstream provider.
func (h *GatewayHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now()

	if r.URL.Path == "/health" {
		h.handleHealth(w, r)
		return
	}

	if r.URL.Path == "/v1/stats" {
		h.handleStats(w, r)
		return
	}

	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		h.handleProxy(w, r, nil, r.Body)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"error":"failed to read body"}`, http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	originalTokens := countTokens(string(bodyBytes))
	optimizedBody := bodyBytes
	transpiled := false
	strippedThinks := false

	optimizedBody, transpiled, strippedThinks = h.optimizeRequest(bodyBytes)

	compressedTokens := countTokens(string(optimizedBody))

	if h.cfg.EnableFinOps {
		sessionID := r.Header.Get("X-IACP-Session-ID")
		if sessionID == "" {
			sessionID = "anonymous"
		}
		entry := transpiler.FinOpsEntry{
			Timestamp:        time.Now().Unix(),
			Model:            h.cfg.UpstreamModel,
			OriginalTokens:   originalTokens,
			CompressedTokens: compressedTokens,
			TokensSaved:      originalTokens - compressedTokens,
			SavingsPercent:   calcSavingsPercent(originalTokens, compressedTokens),
			RequestPath:      r.URL.Path,
			DurationMs:       time.Since(startTime).Milliseconds(),
			Transpiled:       transpiled,
			StrippedThinks:   strippedThinks,
		}
		h.finOps.Log(entry)
		if sessionID != "anonymous" {
			h.finOps.StartSession(sessionID)
			h.finOps.RecordSessionCall(sessionID, entry)
		}
	}

	log.Printf("[IACP] Request: %d tokens -> %d tokens (%.1f%% saved) | transpiled=%v stripped=%v",
		originalTokens, compressedTokens, calcSavingsPercent(originalTokens, compressedTokens), transpiled, strippedThinks)

	h.handleProxy(w, r, optimizedBody, io.NopCloser(bytes.NewReader(optimizedBody)))
}

// optimizeRequest runs the Context Optimizer Engine on the request body.
func (h *GatewayHandler) optimizeRequest(bodyBytes []byte) ([]byte, bool, bool) {
	if h.cfg.StrictSchema {
		return bodyBytes, false, false
	}

	var req OpenAIRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		return bodyBytes, false, false
	}

	transpiled := false
	strippedThinks := false

	msgTexts := make([]string, len(req.Messages))
	for i, m := range req.Messages {
		if content, ok := m["content"].(string); ok {
			msgTexts[i] = content
		}
	}

	if len(msgTexts) > 0 {
		originalMsgTexts := make([]string, len(msgTexts))
		copy(originalMsgTexts, msgTexts)
		msgTexts = transpiler.StripAllThinkBlocks(msgTexts)
		for i, original := range originalMsgTexts {
			if original != msgTexts[i] {
				strippedThinks = true
				break
			}
		}
	}

	if h.cfg.EnableTranspile {
		shouldTranspileAll := true
		for i, msg := range msgTexts {
			if i >= len(msgTexts)-1 {
				continue
			}
			if transpiler.CalculateMessageNestingDepth(msg) > h.cfg.SchemaLockDepth {
				shouldTranspileAll = false
				break
			}
		}
		if shouldTranspileAll {
			msgTexts = transpiler.TranspileConversationHistory(msgTexts, h.cfg.SchemaLockDepth)
			transpiled = true
		}
	}

	for i, msg := range msgTexts {
		msgTexts[i] = transpiler.StripFiller(msg)
	}

	for i, m := range req.Messages {
		if i < len(msgTexts) {
			m["content"] = msgTexts[i]
		}
	}

	optimizedBody, err := json.Marshal(req)
	if err != nil {
		return bodyBytes, false, false
	}

	return optimizedBody, transpiled, strippedThinks
}

// OpenAIRequest represents an OpenAI-compatible chat completion request.
type OpenAIRequest struct {
	Messages       []map[string]interface{} `json:"messages"`
	Model          string                   `json:"model,omitempty"`
	Temperature    float64                  `json:"temperature,omitempty"`
	MaxTokens      int                      `json:"max_tokens,omitempty"`
	Stream         bool                     `json:"stream,omitempty"`
	SystemMessage  string                   `json:"system_message,omitempty"`
	ResponseFormat interface{}              `json:"response_format,omitempty"`
}

func (h *GatewayHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "ok",
		"service":  "IACP Gateway v0.2.0",
		"upstream": h.cfg.UpstreamBaseURL,
	})
}

func (h *GatewayHandler) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	stats := h.finOps.GetStats()
	json.NewEncoder(w).Encode(map[string]interface{}{
		"service": "IACP Gateway FinOps",
		"stats":   stats,
	})
}

// handleProxy forwards a request to the upstream provider with retry logic.
func (h *GatewayHandler) handleProxy(w http.ResponseWriter, r *http.Request, bodyBytes []byte, bodyReader io.Reader) {
	maxRetries := 3
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 2 * time.Second
			log.Printf("[IACP] Retry attempt %d/%d after %v", attempt, maxRetries, backoff)
			time.Sleep(backoff)
		}

		upstreamURL := strings.TrimRight(h.cfg.UpstreamBaseURL, "/") + r.URL.Path
		if r.URL.RawQuery != "" {
			upstreamURL += "?" + r.URL.RawQuery
		}

		var body io.Reader
		if bodyBytes != nil {
			body = bytes.NewReader(bodyBytes)
		} else {
			body = bodyReader
		}

		req, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, body)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"upstream error: %v"}`, err), http.StatusBadGateway)
			return
		}

		for key, values := range r.Header {
			for _, v := range values {
				req.Header.Add(key, v)
			}
		}

		if h.cfg.UpstreamAPIKey != "" {
			req.Header.Set("Authorization", "Bearer "+h.cfg.UpstreamAPIKey)
		}
		req.Header.Set("X-IACP-Gateway", "v0.2.0")

		resp, err := h.client.Do(req)
		if err != nil {
			if isClientDisconnect(err) {
				log.Printf("[IACP] Client disconnected during upstream request")
				return
			}
			lastErr = err
			log.Printf("[IACP] Upstream connection error (attempt %d): %v", attempt+1, err)
			continue
		}

		// Handle rate limiting (HTTP 429)
		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			retryAfter := resp.Header.Get("Retry-After")
			wait := 5 * time.Second
			if retryAfter != "" {
				if d, err := time.ParseDuration(retryAfter + "s"); err == nil {
					wait = d
				}
			}
			log.Printf("[IACP] Rate limited (429). Waiting %v before retry %d", wait, attempt+1)
			time.Sleep(wait)
			continue
		}

		// Handle server errors (HTTP 5xx) - retry
		if resp.StatusCode >= 500 {
			resp.Body.Close()
			log.Printf("[IACP] Upstream 5xx error (attempt %d): HTTP %d", attempt+1, resp.StatusCode)
			lastErr = fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
			continue
		}

		defer resp.Body.Close()

		w.Header().Set("X-IACP-Gateway", "v0.2.0")
		for key, values := range resp.Header {
			for _, v := range values {
				w.Header().Add(key, v)
			}
		}
		w.WriteHeader(resp.StatusCode)

		_, copyErr := io.Copy(w, resp.Body)
		if copyErr != nil && isClientDisconnect(copyErr) {
			log.Printf("[IACP] Client disconnected during response streaming")
		}
		return
	}

	log.Printf("[IACP] All %d retries exhausted. Last error: %v", maxRetries+1, lastErr)
	http.Error(w, fmt.Sprintf(`{"error":"upstream unavailable after %d retries"}`, maxRetries+1), http.StatusBadGateway)
}

func isClientDisconnect(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "context canceled") ||
		strings.Contains(errStr, "client disconnected")
}

func countTokens(text string) int {
	return len(text) / 4
}

func calcSavingsPercent(original, compressed int) float64 {
	if original <= 0 {
		return 0
	}
	return float64(original-compressed) / float64(original) * 100
}

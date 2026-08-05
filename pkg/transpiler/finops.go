package transpiler

import (
	"sync"
	"time"
)

// FinOpsEntry represents a single API call through the gateway.
type FinOpsEntry struct {
	Timestamp        int64   `json:"timestamp"`
	Model            string  `json:"model"`
	OriginalTokens   int     `json:"original_tokens"`
	CompressedTokens int     `json:"compressed_tokens"`
	TokensSaved      int     `json:"tokens_saved"`
	SavingsPercent   float64 `json:"savings_percent"`
	RequestPath      string  `json:"request_path"`
	DurationMs       int64   `json:"duration_ms"`
	Transpiled       bool    `json:"transpiled"`
	StrippedThinks   bool    `json:"stripped_thinks"`
}

// SessionStats aggregates usage for a user session.
type SessionStats struct {
	mu               sync.Mutex
	SessionID        string        `json:"session_id"`
	StartTime        time.Time     `json:"start_time"`
	TotalCalls       int           `json:"total_calls"`
	OriginalTokens   int           `json:"original_tokens"`
	CompressedTokens int           `json:"compressed_tokens"`
	TokensSaved      int           `json:"tokens_saved"`
	Entries          []FinOpsEntry `json:"entries"`
}

// FinOpsLogger handles asynchronous logging of gateway transactions.
type FinOpsLogger struct {
	mu       sync.Mutex
	entries  []FinOpsEntry
	sessions map[string]*SessionStats
}

// NewFinOpsLogger creates a new FinOps logger.
func NewFinOpsLogger() *FinOpsLogger {
	return &FinOpsLogger{
		entries:  make([]FinOpsEntry, 0, 1024),
		sessions: make(map[string]*SessionStats),
	}
}

func (l *FinOpsLogger) Log(entry FinOpsEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

func (l *FinOpsLogger) StartSession(sessionID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, exists := l.sessions[sessionID]; !exists {
		l.sessions[sessionID] = &SessionStats{
			SessionID: sessionID,
			StartTime: time.Now(),
			Entries:   make([]FinOpsEntry, 0),
		}
	}
}

func (l *FinOpsLogger) RecordSessionCall(sessionID string, entry FinOpsEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s, ok := l.sessions[sessionID]; ok {
		s.TotalCalls++
		s.OriginalTokens += entry.OriginalTokens
		s.CompressedTokens += entry.CompressedTokens
		s.TokensSaved += entry.TokensSaved
		s.Entries = append(s.Entries, entry)
	}
}

func (l *FinOpsLogger) GetStats() map[string]interface{} {
	l.mu.Lock()
	defer l.mu.Unlock()

	totalOriginal := 0
	totalCompressed := 0
	totalCalls := len(l.entries)

	for _, e := range l.entries {
		totalOriginal += e.OriginalTokens
		totalCompressed += e.CompressedTokens
	}

	savings := float64(0)
	if totalOriginal > 0 {
		savings = float64(totalOriginal-totalCompressed) / float64(totalOriginal) * 100
	}

	return map[string]interface{}{
		"total_calls":         totalCalls,
		"original_tokens":     totalOriginal,
		"compressed_tokens":   totalCompressed,
		"tokens_saved":        totalOriginal - totalCompressed,
		"overall_savings_pct": savings,
	}
}

func (l *FinOpsLogger) GetSessionStats(sessionID string) *SessionStats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sessions[sessionID]
}

// EstimateCostSavings approximates cost savings in USD.
func EstimateCostSavings(tokensSaved int, model string) float64 {
	costPerMillion := map[string]float64{
		"gpt-4o":                  2.50,
		"gpt-4o-mini":             0.15,
		"claude-3-5-sonnet":       3.00,
		"claude-3-5-haiku":        0.80,
		"llama-3.1-8b-instant":    0.05,
		"llama-3.3-70b-versatile": 0.59,
		"gemini-2.0-flash":        0.10,
		"gemini-flash-latest":     0.10,
	}

	cost, ok := costPerMillion[model]
	if !ok {
		cost = 0.15
	}

	return float64(tokensSaved) / 1_000_000 * cost
}

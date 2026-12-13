package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOptimizeRequest(t *testing.T) {
	h := NewGatewayHandler(Config{})
	body := `{"model":"m","temperature":0,"top_p":0.5,"stop":["x"],"tools":[{"type":"function"}],"tool_choice":"auto","stream_options":{"include_usage":true},` +
		`"messages":[` +
		`{"role":"system","content":"Sure! system prompt"},` +
		`{"role":"user","content":"Great! user text"},` +
		`{"role":"assistant","content":"Sure! old answer"},` +
		`{"role":"user","content":[{"type":"text","text":"Sure! part"}]},` +
		`{"role":"assistant","content":null,"tool_calls":[{"id":"1"}]},` +
		`{"role":"assistant","content":"Sure! last"}]}`
	out, _, _ := h.optimizeRequest([]byte(body))

	var req map[string]json.RawMessage
	if err := json.Unmarshal(out, &req); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"temperature", "top_p", "stop", "tools", "tool_choice", "stream_options"} {
		if _, ok := req[k]; !ok {
			t.Errorf("field %q was dropped", k)
		}
	}
	if string(req["temperature"]) != "0" {
		t.Errorf("temperature = %s, want 0", req["temperature"])
	}

	var msgs []map[string]json.RawMessage
	json.Unmarshal(req["messages"], &msgs)
	tests := []struct {
		idx  int
		want string
	}{
		{0, `"Sure! system prompt"`},                 // system untouched
		{1, `"Great! user text"`},                    // user untouched
		{2, `"old answer"`},                          // historical assistant stripped
		{3, `[{"type":"text","text":"Sure! part"}]`}, // array untouched
		{4, `null`},         // null untouched
		{5, `"Sure! last"`}, // last message untouched
	}
	for _, tt := range tests {
		if got := string(msgs[tt.idx]["content"]); got != tt.want {
			t.Errorf("message %d content = %s, want %s", tt.idx, got, tt.want)
		}
	}
	if _, ok := msgs[4]["tool_calls"]; !ok {
		t.Error("tool_calls dropped")
	}
}

func TestAuth(t *testing.T) {
	tests := []struct {
		name, token, path, header string
		want                      int
	}{
		{"no token configured", "", "/v1/stats", "", 200},
		{"missing header", "s3", "/v1/stats", "", 401},
		{"wrong token", "s3", "/v1/stats", "Bearer nope", 401},
		{"wrong scheme", "s3", "/v1/stats", "s3", 401},
		{"correct token", "s3", "/v1/stats", "Bearer s3", 200},
		{"health exempt", "s3", "/health", "", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewGatewayHandler(Config{AuthToken: tt.token})
			r := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.header != "" {
				r.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestBodyTooLarge(t *testing.T) {
	h := NewGatewayHandler(Config{})
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(strings.Repeat("a", maxBodyBytes+1)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", w.Code)
	}
}

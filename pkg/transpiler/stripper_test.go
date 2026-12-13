package transpiler

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStripThinkBlocks(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "no think block",
			input:    "RESULT|coder|orchestrator|T1|ok\nnotes: done",
			expected: "RESULT|coder|orchestrator|T1|ok\nnotes: done",
		},
		{
			name:     "single think block",
			input:    "<think>I need to consider edge cases</think>\nRESULT|coder|orchestrator|T1|ok\n---\ndef parse_csv(): pass",
			expected: "RESULT|coder|orchestrator|T1|ok\n---\ndef parse_csv(): pass",
		},
		{
			name:     "multiline think block",
			input:    "<think>\nStep 1: Check requirements\nStep 2: Handle errors\nStep 3: Write function\n</think>\nRESULT|coder|orchestrator|T1|ok",
			expected: "RESULT|coder|orchestrator|T1|ok",
		},
		{
			name:     "multiple think blocks",
			input:    "<think>first</think>\nsome text\n<think>second</think>\nmore text",
			expected: "some text\nmore text",
		},
		{
			name:     "empty think block",
			input:    "<think></think>\nactual content",
			expected: "actual content",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := StripThinkBlocks(tt.input)
			if result != tt.expected {
				t.Errorf("StripThinkBlocks() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestStripAllThinkBlocks(t *testing.T) {
	messages := []string{
		"<think>old reasoning 1</think>\nold message 1",
		"<think>old reasoning 2</think>\nold message 2",
		"<think>current reasoning</think>\ncurrent message",
	}

	result := StripAllThinkBlocks(messages)

	if strings.Contains(result[0], "old reasoning") {
		t.Errorf("Historical message 0 should have thinks stripped")
	}
	if strings.Contains(result[1], "old reasoning") {
		t.Errorf("Historical message 1 should have thinks stripped")
	}
	if !strings.Contains(result[2], "current reasoning") {
		t.Errorf("Current message should preserve think blocks, got: %q", result[2])
	}
}

func TestStripFiller(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Sure! Here is the code:\nprint('hello')", "code:\nprint('hello')"},
		{"I hope this helps!", ""},
		{"Great! Let me know if you need anything.", ""},
		{"Here is the implementation:\ndef foo(): pass", "implementation:\ndef foo(): pass"},
		{"As an AI assistant, I'll help you.", "I'll help you."},
		{"normal code without filler", "normal code without filler"},
	}

	for _, tt := range tests {
		result := StripFiller(tt.input)
		if result != tt.expected {
			t.Errorf("StripFiller(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestCalculateMessageNestingDepth(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{`{"key": "value"}`, 1},
		{`{"outer": {"inner": "val"}}`, 2},
		{`{"a": {"b": {"c": {"d": "deep"}}}}`, 4},
		{`{"arr": [1, [2, [3]]]}`, 4},
		{`plain text`, 0},
	}

	for _, tt := range tests {
		result := CalculateMessageNestingDepth(tt.input)
		if result != tt.expected {
			t.Errorf("CalculateMessageNestingDepth(%q) = %d, want %d", tt.input, result, tt.expected)
		}
	}
}

func TestTranspileJSONToIACP(t *testing.T) {
	input := `{"status": "ok", "agent": "coder", "recipient": "orchestrator", "task_id": "T1", "notes": "Task completed", "artifact": "def parse_csv(): pass"}`
	result, err := TranspileJSONToIACP(input)
	if err != nil {
		t.Fatalf("TranspileJSONToIACP failed: %v", err)
	}
	if !strings.Contains(result, "RESULT|coder|orchestrator|T1|ok") {
		t.Errorf("IACP output should contain header: %q", result)
	}
	if !strings.Contains(result, "def parse_csv(): pass") {
		t.Errorf("IACP output should contain artifact: %q", result)
	}
}

func TestShouldTranspile(t *testing.T) {
	json1 := `{"status": "ok", "notes": "done", "artifact": "code"}`
	if !ShouldTranspile(json1, 4) {
		t.Error("Should transpile simple agent JSON")
	}

	json2 := `{"outer":{"mid1":{"mid2":{"inner":{"deep":"val"}}}}}`
	if ShouldTranspile(json2, 4) {
		t.Error("Should NOT transpile deeply nested JSON (Schema Lock)")
	}

	if ShouldTranspile("plain text message", 4) {
		t.Error("Should NOT transpile non-JSON")
	}
}

func TestTranspileNotesTruncationUTF8(t *testing.T) {
	notes := strings.Repeat("é", 400) // 800 bytes; byte 500 falls mid-rune
	out, _ := TranspileJSONToIACP(`{"status":"ok","notes":"` + notes + `"}`)
	if !utf8.ValidString(out) {
		t.Errorf("output is not valid UTF-8: %q", out)
	}
}

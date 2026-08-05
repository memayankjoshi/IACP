package transpiler

import (
	"strings"
	"testing"
)

func TestParseIACP(t *testing.T) {
	result := ParseIACP("RESULT|coder|orchestrator|T3|ok\nnotes: Task done\n---\ndef parse_csv(): pass")

	if result == nil {
		t.Fatal("ParseIACP returned nil for valid IACP")
	}
	if !result.Valid {
		t.Error("Expected Valid=true")
	}
	if result.MsgType != "RESULT" {
		t.Errorf("Expected RESULT, got %s", result.MsgType)
	}
	if result.Sender != "coder" {
		t.Errorf("Expected coder, got %s", result.Sender)
	}
	if result.Recipient != "orchestrator" {
		t.Errorf("Expected orchestrator, got %s", result.Recipient)
	}
	if result.TaskID != "T3" {
		t.Errorf("Expected T3, got %s", result.TaskID)
	}
	if result.Status != "ok" {
		t.Errorf("Expected ok, got %s", result.Status)
	}
	if result.Notes != "Task done" {
		t.Errorf("Expected 'Task done', got %s", result.Notes)
	}
	if !strings.Contains(result.Artifact, "def parse_csv") {
		t.Errorf("Artifact should contain code: %s", result.Artifact)
	}
}

func TestParseIACP_ERRMessage(t *testing.T) {
	result := ParseIACP("ERR|coder|orchestrator|T3|INPUT_INVALID\ndetail: missing required field\nfix: add field X\nretry: yes")

	if result == nil {
		t.Fatal("ParseIACP returned nil for valid ERR")
	}
	if result.MsgType != "ERR" {
		t.Errorf("Expected ERR, got %s", result.MsgType)
	}
	if result.Errors != "missing required field" {
		t.Errorf("Expected error detail: %s", result.Errors)
	}
}

func TestParseIACP_Invalid(t *testing.T) {
	result := ParseIACP("Hello, how are you?")
	if result != nil {
		t.Error("Expected nil for non-IACP text")
	}

	result2 := ParseIACP("RESULT|coder")
	if result2 != nil {
		t.Error("Expected nil for partial IACP header")
	}
}

func TestIsValidIACP(t *testing.T) {
	if !IsValidIACP("TASK|orch|coder|T1\ngoal: write parser") {
		t.Error("Valid TASK should be recognized")
	}
	if IsValidIACP("plain text") {
		t.Error("Plain text should NOT be valid IACP")
	}
}

func TestAttemptIAMPCorrection_JSONFallback(t *testing.T) {
	jsonInput := `{"type": "RESULT", "agent": "coder", "recipient": "orchestrator", "task_id": "T2", "status": "ok", "notes": "done", "artifact": "code here"}`
	result := AttemptIAMPCorrection(jsonInput)
	if !strings.Contains(result, "RESULT|coder|orchestrator|T2|ok") {
		t.Errorf("Correction should produce IACP header: %s", result)
	}
}

func TestAttemptIAMPCorrection_AlreadyValid(t *testing.T) {
	iacpMsg := "RESULT|coder|orchestrator|T1|ok\n---\ndef foo(): pass"
	result := AttemptIAMPCorrection(iacpMsg)
	if result != iacpMsg {
		t.Errorf("Already valid IACP should be returned as-is: %s", result)
	}
}

func TestDetectFormatBreak(t *testing.T) {
	valid, format := DetectFormatBreak("RESULT|coder|orchestrator|T1|ok\nnotes: done")
	if !valid || format != "IACP" {
		t.Errorf("Expected valid IACP, got valid=%v format=%s", valid, format)
	}

	valid, format = DetectFormatBreak(`{"status": "ok", "output": "hello"}`)
	if !valid || format != "JSON" {
		t.Errorf("Expected valid JSON, got valid=%v format=%s", valid, format)
	}

	valid, format = DetectFormatBreak("")
	if valid {
		t.Errorf("Empty should not be valid, got format=%s", format)
	}

	valid, format = DetectFormatBreak("<think>reasoning</think>")
	if valid {
		t.Errorf("Pure think block should not be valid, got format=%s", format)
	}
}

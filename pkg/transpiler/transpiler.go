package transpiler

import (
	"encoding/json"
	"fmt"
	"strings"
)

// TranspileJSONToIACP converts a verbose JSON agent message into dense IACP v0.2 format.
// The IACP v0.2 format:
//
//	RESULT|sender|recipient|task_id|status
//	notes: <summary>
//	---
//	<artifact>
func TranspileJSONToIACP(jsonMessage string) (string, error) {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(jsonMessage), &data); err != nil {
		return jsonMessage, nil
	}

	var sb strings.Builder

	status := getStringField(data, "status", "ok")
	agent := getStringField(data, "agent", getStringField(data, "sender", "agent"))
	recipient := getStringField(data, "recipient", "next")
	taskID := getStringField(data, "task_id", getStringField(data, "taskId", "T1"))

	sb.WriteString(fmt.Sprintf("RESULT|%s|%s|%s|%s\n", agent, recipient, taskID, status))

	notes := getStringField(data, "notes", getStringField(data, "reasoning", ""))
	if notes != "" && len(notes) > 500 {
		notes = strings.ToValidUTF8(notes[:500], "") + "..."
	}
	if len(notes) > 0 {
		sb.WriteString(fmt.Sprintf("notes: %s\n", strings.ReplaceAll(notes, "\n", " ")))
	}

	if errs := getStringField(data, "errors", ""); errs != "" {
		sb.WriteString(fmt.Sprintf("errors: %s\n", strings.ReplaceAll(errs, "\n", " ")))
	}

	artifact := getStringField(data, "artifact", getStringField(data, "artifacts", ""))
	if artifact == "" {
		artifact = findBestArtifact(data)
	}

	if artifact != "" {
		sb.WriteString("---\n")
		sb.WriteString(artifact)
	}

	return strings.TrimSpace(sb.String()), nil
}

// ShouldTranspile determines if transpilation should be attempted for a given message.
// Respects Schema Lock: if nesting depth > maxDepth, returns false.
func ShouldTranspile(jsonMessage string, maxDepth int) bool {
	if maxDepth <= 0 {
		maxDepth = 4
	}
	jsonMessage = strings.TrimSpace(jsonMessage)
	if !strings.HasPrefix(jsonMessage, "{") {
		return false
	}

	if CalculateMessageNestingDepth(jsonMessage) > maxDepth {
		return false
	}

	var data map[string]interface{}
	if err := json.Unmarshal([]byte(jsonMessage), &data); err != nil {
		return false
	}

	agentFields := []string{"status", "agent", "sender", "reasoning", "notes", "artifact", "artifacts", "task_id", "taskId"}
	for _, f := range agentFields {
		if _, ok := data[f]; ok {
			return true
		}
	}
	return false
}

// TranspileConversationHistory processes an entire messages array,
// converting verbose JSON messages to dense IACP format where possible.
// Preserves the last message (current turn) intact for the model.
func TranspileConversationHistory(messages []string, maxNestingDepth int) []string {
	result := make([]string, len(messages))
	for i, msg := range messages {
		if i < len(messages)-1 && ShouldTranspile(msg, maxNestingDepth) {
			if transpiled, err := TranspileJSONToIACP(msg); err == nil && transpiled != "" {
				result[i] = transpiled
				continue
			}
		}
		result[i] = msg
	}
	return result
}

func getStringField(data map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if v, ok := data[key]; ok {
			switch val := v.(type) {
			case string:
				return val
			case nil:
				continue
			default:
				if b, err := json.Marshal(val); err == nil {
					return string(b)
				}
			}
		}
	}
	return ""
}

func findBestArtifact(data map[string]interface{}) string {
	candidates := []string{"code", "output", "content", "result", "body", "response", "answer", "solution", "script", "implementation"}
	for _, c := range candidates {
		if v := getStringField(data, c); v != "" && len(v) > 20 {
			return v
		}
	}
	return ""
}

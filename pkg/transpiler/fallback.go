package transpiler

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// IACPParseResult holds the parsed fields of an IACP-formatted message.
type IACPParseResult struct {
	Valid     bool
	MsgType   string
	Sender    string
	Recipient string
	TaskID    string
	Status    string
	Notes     string
	Errors    string
	Artifact  string
	RawFields map[string]string
}

var iacpHeaderRegex = regexp.MustCompile(
	`^(TASK|RESULT|QUERY|ERR|ACK|DEFINE)\|([^|]+)\|([^|]+)\|([^|\n]+)(\|(ok|partial|blocked|\w+))?`)

// ParseIACP attempts to parse an IACP-formatted message.
func ParseIACP(text string) *IACPParseResult {
	text = strings.TrimSpace(text)
	lines := strings.SplitN(text, "\n", 2)
	if len(lines) == 0 {
		return nil
	}

	header := strings.TrimSpace(lines[0])
	matches := iacpHeaderRegex.FindStringSubmatch(header)
	if matches == nil {
		return nil
	}

	result := &IACPParseResult{
		Valid:     true,
		MsgType:   matches[1],
		Sender:    matches[2],
		Recipient: matches[3],
		TaskID:    matches[4],
		Status:    matches[6],
		RawFields: make(map[string]string),
	}

	if len(lines) > 1 {
		body := lines[1]
		parts := strings.SplitN(body, "---", 2)
		fieldSection := parts[0]

		for _, line := range strings.Split(fieldSection, "\n") {
			line = strings.TrimSpace(line)
			if colon := strings.Index(line, ":"); colon > 0 {
				key := strings.TrimSpace(line[:colon])
				val := strings.TrimSpace(line[colon+1:])
				result.RawFields[key] = val

				switch key {
				case "notes":
					result.Notes = val
				case "detail":
					result.Errors = val
				case "errors":
					result.Errors = val
				}
			}
		}

		if len(parts) > 1 {
			result.Artifact = strings.TrimSpace(parts[1])
		}
	}

	return result
}

// IsValidIACP checks if a string is valid IACP format.
func IsValidIACP(text string) bool {
	return ParseIACP(text) != nil
}

// AttemptIAMPCorrection tries to fix common formatting issues in a broken IACP message.
func AttemptIAMPCorrection(text string) string {
	text = strings.TrimSpace(text)

	if strings.HasPrefix(text, "{") {
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(text), &data); err == nil {
			msgType := getStr(data, "type", "RESULT")
			sender := getStr(data, "agent", getStr(data, "sender", "agent"))
			recipient := getStr(data, "recipient", "receiver")
			taskID := getStr(data, "task_id", getStr(data, "taskId", "T1"))
			status := getStr(data, "status", "ok")
			notes := getStr(data, "notes", getStr(data, "reasoning", ""))
			artifact := getStr(data, "artifact", getStr(data, "artifacts", getStr(data, "code", "")))

			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("%s|%s|%s|%s|%s\n", msgType, sender, recipient, taskID, status))
			if notes != "" {
				sb.WriteString(fmt.Sprintf("notes: %s\n", notes))
			}
			if artifact != "" {
				sb.WriteString("---\n")
				sb.WriteString(artifact)
			}
			return sb.String()
		}
	}

	if strings.Contains(text, "|") {
		parts := strings.SplitN(text, "\n", 2)
		fields := strings.Split(parts[0], "|")
		if len(fields) >= 4 {
			return text
		}
	}

	return text
}

func getStr(data map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := data[k]; ok {
			switch val := v.(type) {
			case string:
				return val
			case nil:
				continue
			default:
				return fmt.Sprintf("%v", val)
			}
		}
	}
	return ""
}

// DetectFormatBreak checks if a response has formatting issues.
func DetectFormatBreak(response string) (bool, string) {
	response = strings.TrimSpace(response)

	if IsValidIACP(response) {
		return true, "IACP"
	}

	var js json.RawMessage
	if json.Unmarshal([]byte(response), &js) == nil {
		return true, "JSON"
	}

	if response == "" {
		return false, "EMPTY"
	}

	re := regexp.MustCompile(`^<think>.*?</think>$`)
	if re.MatchString(response) {
		return false, "THINK_ONLY"
	}

	if strings.Contains(response, "|") {
		corrected := AttemptIAMPCorrection(response)
		if corrected != response {
			return false, "CORRECTED"
		}
	}

	return true, "TEXT"
}

package transpiler

import (
	"regexp"
	"strings"
)

var (
	thinkRe    = regexp.MustCompile(`(?s)<think>.*?</think>\s*`)
	collapseRe = regexp.MustCompile(`\n{3,}`)
)

// StripThinkBlocks removes all <think>...</think> blocks from the given text.
func StripThinkBlocks(text string) string {
	result := strings.TrimSpace(thinkRe.ReplaceAllString(text, ""))
	result = collapseRe.ReplaceAllString(result, "\n\n")
	return result
}

// StripAllThinkBlocks operates on a slice of message contents.
// Historical messages have think blocks stripped; the last message preserves them.
func StripAllThinkBlocks(messages []string) []string {
	result := make([]string, len(messages))
	for i, msg := range messages {
		if i < len(messages)-1 {
			result[i] = StripThinkBlocks(msg)
		} else {
			result[i] = msg
		}
	}
	return result
}

// StripConversationalFiller removes common LLM pleasantries that bloat inter-agent messages.
var fillerPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^(sure!?|certainly!?|of course!?|absolutely!?|great!?|thanks!?|thank you[!.]?)\s*`),
	regexp.MustCompile(`(?i)(i hope this helps[!.]?|let me know if you need.*?\.|please let me know.*?\.|feel free to ask.*?\.)\s*$`),
	regexp.MustCompile(`(?i)^(here is|here are|i have created|i've created|i generated|i've generated)\s*(the|a)?\s*`),
	regexp.MustCompile(`(?i)^as an ai (assistant|language model)[,.]?\s*`),
}

func StripFiller(text string) string {
	for _, p := range fillerPatterns {
		text = p.ReplaceAllString(text, "")
	}
	return strings.TrimSpace(text)
}

// CalculateMessageNestingDepth estimates the JSON nesting depth of a message.
func CalculateMessageNestingDepth(text string) int {
	maxDepth := 0
	currentDepth := 0
	for _, c := range text {
		switch c {
		case '{', '[':
			currentDepth++
			if currentDepth > maxDepth {
				maxDepth = currentDepth
			}
		case '}', ']':
			currentDepth--
		}
	}
	return maxDepth
}

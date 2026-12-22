package llmx

import "strings"

// codeFence opens and closes a markdown code block
const codeFence = "```"

// Truncate cuts markdown to about limit runes, ending at a line break when there is one, then closes a code block it cut into and appends an ellipsis
func Truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	if limit <= 0 {
		return ""
	}

	cut := string(runes[:limit])
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i]
	}

	cut = strings.TrimSpace(cut)

	if strings.Count(cut, codeFence)%2 == 1 {
		cut += "\n" + codeFence
	}

	return cut + "\n…"
}

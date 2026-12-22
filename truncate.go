package llmx

import "strings"

// codeFence opens and closes a markdown code block
const codeFence = "```"

// Truncate cuts markdown to at most limit runes, ending at a line break when there is one and closing a code block it cuts into
func Truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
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

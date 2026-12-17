package widgets

import (
	"strings"
	"unicode"
)

// MatchesSearch reports whether every token of the query appears in text.
func MatchesSearch(text, query string) bool {
	return matchesSearch(text, query)
}

// matchesSearch reports whether every token of the query appears in text.
// Separators and letter/digit boundaries are ignored, so "alma 9 cloud",
// "alma9" and "cloudinit" all match "AlmaLinux 9 Cloud-init".
func matchesSearch(text, query string) bool {
	tokens := searchTokens(query)
	if len(tokens) == 0 {
		return true
	}
	haystack := normalizeSearch(text)
	compact := strings.ReplaceAll(haystack, " ", "")
	for _, token := range tokens {
		if !strings.Contains(haystack, token) && !strings.Contains(compact, token) {
			return false
		}
	}
	return true
}

func normalizeSearch(text string) string {
	var builder strings.Builder
	space := false
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			space = false
			continue
		}
		if !space && builder.Len() > 0 {
			builder.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(builder.String())
}

func searchTokens(query string) []string {
	normalized := normalizeSearch(query)
	if normalized == "" {
		return nil
	}
	parts := strings.Fields(normalized)
	tokens := make([]string, 0, len(parts))
	for _, part := range parts {
		start := 0
		var previousDigit bool
		hasPrevious := false
		for index, r := range part {
			digit := unicode.IsDigit(r)
			if hasPrevious && digit != previousDigit {
				if token := part[start:index]; token != "" {
					tokens = append(tokens, token)
				}
				start = index
			}
			previousDigit = digit
			hasPrevious = true
		}
		if token := part[start:]; token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

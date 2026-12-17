package ai

import "strings"

// thinkFilter strips inline reasoning tags (<think>…</think> or
// <thinking>…) from streamed model output. Some local and hosted models put
// their chain of thought in the content text instead of a separate reasoning
// field. The filter works across arbitrary chunk boundaries, so a tag split
// between two deltas is still recognized.
type thinkFilter struct {
	inside   bool
	closing  string
	pending  string
	thinking strings.Builder
}

// Write consumes a content delta and returns the answer and thinking text
// that can be emitted right now.
func (f *thinkFilter) Write(delta string) (answer, thinking string) {
	if delta == "" {
		return "", ""
	}
	input := f.pending + delta
	f.pending = ""
	var out strings.Builder
	var thought strings.Builder
	for len(input) > 0 {
		if f.inside {
			index, length := indexClosingTag(input, f.closing)
			if index >= 0 {
				thought.WriteString(input[:index])
				input = input[index+length:]
				f.inside = false
				f.closing = ""
				continue
			}
			// Keep a suffix that could be the start of the closing tag.
			keep := partialSuffix(input, []string{"</think>", "</thinking>"})
			thought.WriteString(input[:len(input)-keep])
			f.pending = input[len(input)-keep:]
			input = ""
			continue
		}
		index, tag, length := indexOpeningTag(input)
		if index >= 0 {
			out.WriteString(input[:index])
			input = input[index+length:]
			f.inside = true
			if tag == "<think>" {
				f.closing = "</think>"
			} else {
				f.closing = "</thinking>"
			}
			continue
		}
		// A closing tag without an opening one is stripped as well.
		if closeIndex, closeLen := indexAny(input, []string{"</think>", "</thinking>"}); closeIndex >= 0 {
			out.WriteString(input[:closeIndex])
			input = input[closeIndex+closeLen:]
			continue
		}
		keep := partialSuffix(input, []string{"<think>", "<thinking>", "</think>", "</thinking>"})
		out.WriteString(input[:len(input)-keep])
		f.pending = input[len(input)-keep:]
		input = ""
	}
	return out.String(), thought.String()
}

// Flush emits whatever is still buffered at the end of a stream.
func (f *thinkFilter) Flush() (answer, thinking string) {
	if f.pending == "" {
		return "", ""
	}
	pending := f.pending
	f.pending = ""
	if f.inside {
		if pending == f.closing || strings.HasPrefix(f.closing, pending) {
			return "", ""
		}
		return "", pending
	}
	return pending, ""
}

func indexOpeningTag(input string) (int, string, int) {
	bestIndex := -1
	bestTag := ""
	for _, tag := range []string{"<think>", "<thinking>"} {
		if index := strings.Index(input, tag); index >= 0 && (bestIndex < 0 || index < bestIndex) {
			bestIndex = index
			bestTag = tag
		}
	}
	if bestIndex < 0 {
		return -1, "", 0
	}
	return bestIndex, bestTag, len(bestTag)
}

func indexClosingTag(input, closing string) (int, int) {
	if closing == "" {
		closing = "</think>"
	}
	return indexAny(input, []string{closing, "</think>", "</thinking>"})
}

func indexAny(input string, tags []string) (int, int) {
	bestIndex := -1
	bestLen := 0
	for _, tag := range tags {
		if index := strings.Index(input, tag); index >= 0 && (bestIndex < 0 || index < bestIndex) {
			bestIndex = index
			bestLen = len(tag)
		}
	}
	return bestIndex, bestLen
}

// partialSuffix returns the length of the longest suffix of input that is a
// prefix of one of the tags.
func partialSuffix(input string, tags []string) int {
	longest := 0
	for _, tag := range tags {
		maxCheck := min(len(tag)-1, len(input))
		for length := maxCheck; length > 0; length-- {
			if strings.HasSuffix(input, tag[:length]) {
				if length > longest {
					longest = length
				}
				break
			}
		}
	}
	return longest
}

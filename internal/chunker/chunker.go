package chunker

import (
	"strings"
	"unicode"
)

type Chunk struct {
	Text  string
	Index int    // chunk position within the source
	Tag   string // optional tag carried from the loader (e.g. "page 3")
}

// Split breaks text into roughly `size`-rune chunks with `overlap` rune overlap,
// preferring sentence/paragraph boundaries when close to the boundary.
func Split(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if size <= 0 {
		size = 1000
	}
	if overlap < 0 || overlap >= size {
		overlap = size / 5
	}

	runes := []rune(text)
	var out []string
	for start := 0; start < len(runes); {
		end := start + size
		if end >= len(runes) {
			out = append(out, strings.TrimSpace(string(runes[start:])))
			break
		}
		// try to back up to a sentence/paragraph boundary in the last 20% of the window
		look := end
		minBoundary := max(end-size/5, start+1)
		for i := look; i > minBoundary; i-- {
			r := runes[i]
			if r == '\n' || r == '.' || r == '!' || r == '?' {
				look = i + 1
				break
			}
			if unicode.IsSpace(r) && look == end {
				look = i
			}
		}
		out = append(out, strings.TrimSpace(string(runes[start:look])))
		start = max(look-overlap, 0)
	}
	// drop empties
	cleaned := out[:0]
	for _, c := range out {
		if c != "" {
			cleaned = append(cleaned, c)
		}
	}
	return cleaned
}

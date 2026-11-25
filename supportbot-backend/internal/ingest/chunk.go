package ingest

import (
	"strings"
	"unicode"
)

const (
	DefaultChunkSize    = 1200
	DefaultChunkOverlap = DefaultChunkSize / 6 // ~200 characters
)

type Chunk struct {
	Content string
	PageNo  *int32
}

// ChunkPages splits each page into chunks of at most maxCharacters runes,
// carrying roughly maxCharacters/6 of trailing context into the next chunk.
func ChunkPages(pages []PageText, maxCharacters int) []Chunk {
	if maxCharacters < 1 {
		maxCharacters = DefaultChunkSize
	}
	return ChunkPagesWithOverlap(pages, maxCharacters, maxCharacters/6)
}

// ChunkPagesWithOverlap packs whole paragraphs, then whole sentences, into
// chunks so that answers are not cut mid-sentence. Text that cannot be split
// on those boundaries falls back to a word-boundary (then hard) split. The
// overlap is built only from whole segments, so it never starts mid-sentence.
// Chunks never span pages, so page numbers stay accurate for citations.
func ChunkPagesWithOverlap(pages []PageText, maxCharacters, overlap int) []Chunk {
	if maxCharacters < 1 {
		maxCharacters = DefaultChunkSize
	}
	if overlap < 0 || overlap >= maxCharacters {
		overlap = 0
	}
	chunks := make([]Chunk, 0)
	for _, page := range pages {
		for _, content := range packSegments(segmentText(page.Text, maxCharacters), maxCharacters, overlap) {
			chunks = append(chunks, Chunk{Content: content, PageNo: cloneInt32(page.PageNo)})
		}
	}
	return chunks
}

// segment is a piece of text no longer than the chunk limit. sep is what
// separates it from the previous segment when they share a chunk.
type segment struct {
	text string
	sep  string
	size int // rune length of text
}

func segmentText(text string, max int) []segment {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var segments []segment
	for _, paragraph := range splitParagraphs(text) {
		pieces := splitSentences(paragraph, max)
		for i, piece := range pieces {
			sep := " "
			if i == 0 {
				sep = "\n\n"
			}
			segments = append(segments, segment{text: piece, sep: sep, size: len([]rune(piece))})
		}
	}
	return segments
}

func splitParagraphs(text string) []string {
	var paragraphs []string
	var current []string
	flush := func() {
		if len(current) > 0 {
			paragraphs = append(paragraphs, strings.Join(current, "\n"))
			current = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		current = append(current, strings.TrimSpace(line))
	}
	flush()
	return paragraphs
}

// splitSentences returns the paragraph whole when it fits, otherwise breaks it
// after sentence-ending punctuation (including the Devanagari danda used in
// Hindi and Marathi), and finally at word boundaries for over-long sentences.
func splitSentences(paragraph string, max int) []string {
	if len([]rune(paragraph)) <= max {
		return []string{paragraph}
	}
	runes := []rune(paragraph)
	var sentences []string
	start := 0
	for i, r := range runes {
		if (r == '.' || r == '!' || r == '?' || r == '।' || r == '。') && (i+1 == len(runes) || unicode.IsSpace(runes[i+1])) {
			if s := strings.TrimSpace(string(runes[start : i+1])); s != "" {
				sentences = append(sentences, s)
			}
			start = i + 1
		}
	}
	if s := strings.TrimSpace(string(runes[start:])); s != "" {
		sentences = append(sentences, s)
	}
	var pieces []string
	for _, sentence := range sentences {
		pieces = append(pieces, splitWords(sentence, max)...)
	}
	return pieces
}

func splitWords(text string, max int) []string {
	runes := []rune(text)
	var pieces []string
	for len(runes) > max {
		end := max
		for end > max/2 && !unicode.IsSpace(runes[end]) {
			end--
		}
		if end <= max/2 {
			end = max // no whitespace found: hard split
		}
		if piece := strings.TrimSpace(string(runes[:end])); piece != "" {
			pieces = append(pieces, piece)
		}
		runes = runes[end:]
	}
	if piece := strings.TrimSpace(string(runes)); piece != "" {
		pieces = append(pieces, piece)
	}
	return pieces
}

func joinedSize(segments []segment) int {
	total := 0
	for i, s := range segments {
		total += s.size
		if i > 0 {
			total += len(s.sep)
		}
	}
	return total
}

func joinSegments(segments []segment) string {
	var b strings.Builder
	for i, s := range segments {
		if i > 0 {
			b.WriteString(s.sep)
		}
		b.WriteString(s.text)
	}
	return b.String()
}

func packSegments(segments []segment, max, overlap int) []string {
	var out []string
	var current []segment
	for _, seg := range segments {
		if len(current) > 0 && joinedSize(current)+len(seg.sep)+seg.size > max {
			out = append(out, joinSegments(current))
			current = carryOverlap(current, seg, max, overlap)
		}
		current = append(current, seg)
	}
	if len(current) > 0 {
		out = append(out, joinSegments(current))
	}
	return out
}

// carryOverlap keeps the last whole segments of the emitted chunk (up to
// overlap runes) as the start of the next chunk, shrinking it if needed so the
// incoming segment still fits.
func carryOverlap(prev []segment, next segment, max, overlap int) []segment {
	if overlap <= 0 {
		return nil
	}
	start := len(prev)
	for start > 0 {
		candidate := prev[start-1:]
		if joinedSize(candidate) > overlap {
			break
		}
		start--
	}
	tail := append([]segment(nil), prev[start:]...)
	for len(tail) > 0 && joinedSize(tail)+len(next.sep)+next.size > max {
		tail = tail[1:]
	}
	return tail
}

func cloneInt32(value *int32) *int32 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

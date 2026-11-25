package ingest

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func page(n int32, text string) PageText { return PageText{PageNo: &n, Text: text} }

func TestChunkKeepsShortParagraphsWhole(t *testing.T) {
	text := "Refunds take 5 days.\n\nShipping is free over $50."
	chunks := ChunkPages([]PageText{page(1, text)}, 1200)
	if len(chunks) != 1 || chunks[0].Content != "Refunds take 5 days.\n\nShipping is free over $50." {
		t.Fatalf("unexpected chunks: %+v", chunks)
	}
}

func TestChunkRespectsMaxAndNeverCutsSentences(t *testing.T) {
	sentence := "This is a complete sentence about returns. "
	text := strings.Repeat(sentence, 60)
	chunks := ChunkPagesWithOverlap([]PageText{page(1, text)}, 300, 80)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for _, c := range chunks {
		if utf8.RuneCountInString(c.Content) > 300 {
			t.Fatalf("chunk too long: %d", utf8.RuneCountInString(c.Content))
		}
		if !strings.HasSuffix(c.Content, ".") || !strings.HasPrefix(c.Content, "This") {
			t.Fatalf("chunk cut mid-sentence: %q", c.Content)
		}
	}
}

func TestChunkOverlapRepeatsTrailingSentence(t *testing.T) {
	text := "Alpha one is here. Bravo two is here. Charlie three is here. Delta four is here."
	chunks := ChunkPagesWithOverlap([]PageText{page(1, text)}, 50, 25)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d: %+v", len(chunks), chunks)
	}
	for i := 1; i < len(chunks); i++ {
		prevLast := chunks[i-1].Content[strings.LastIndex(chunks[i-1].Content, ". ")+2:]
		if !strings.Contains(chunks[i].Content, strings.TrimSpace(prevLast)) {
			t.Fatalf("chunk %d does not overlap previous: %q -> %q", i, chunks[i-1].Content, chunks[i].Content)
		}
	}
}

func TestChunkNeverSpansPagesAndKeepsPageNumbers(t *testing.T) {
	chunks := ChunkPages([]PageText{page(1, "Page one text."), page(2, "Page two text.")}, 1200)
	if len(chunks) != 2 || *chunks[0].PageNo != 1 || *chunks[1].PageNo != 2 {
		t.Fatalf("unexpected: %+v", chunks)
	}
	if strings.Contains(chunks[0].Content, "two") {
		t.Fatal("chunk spans pages")
	}
}

func TestChunkHandlesUnbrokenTextAndTerminates(t *testing.T) {
	text := strings.Repeat("x", 1000)
	chunks := ChunkPagesWithOverlap([]PageText{page(1, text)}, 100, 20)
	if len(chunks) != 10 {
		t.Fatalf("got %d chunks", len(chunks))
	}
}

func TestChunkSplitsDevanagariDanda(t *testing.T) {
	text := strings.Repeat("हमारी वापसी नीति सरल है। ", 40)
	chunks := ChunkPagesWithOverlap([]PageText{page(1, text)}, 200, 0)
	for _, c := range chunks {
		if utf8.RuneCountInString(c.Content) > 200 || !strings.HasSuffix(c.Content, "।") {
			t.Fatalf("bad chunk: %q", c.Content)
		}
	}
}

func TestChunkSkipsBlankPages(t *testing.T) {
	if got := ChunkPages([]PageText{page(1, "  \n\n "), {Text: ""}}, 1200); len(got) != 0 {
		t.Fatalf("expected none, got %+v", got)
	}
}

func TestChunkOverlapNeverExceedsMax(t *testing.T) {
	text := strings.Repeat("Word sentence here. ", 200)
	for _, c := range ChunkPagesWithOverlap([]PageText{page(1, text)}, 120, 100) {
		if utf8.RuneCountInString(c.Content) > 120 {
			t.Fatalf("exceeds max: %d", utf8.RuneCountInString(c.Content))
		}
	}
}

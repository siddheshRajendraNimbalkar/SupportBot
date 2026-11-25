package llm

import "testing"

func TestEmbedPrefixes(t *testing.T) {
	q, d := EmbedPrefixes("nomic-embed-text:latest")
	if q != "search_query: " || d != "search_document: " {
		t.Fatalf("got %q %q", q, d)
	}
	if q, d := EmbedPrefixes("bge-m3"); q != "" || d != "" {
		t.Fatalf("expected no prefixes, got %q %q", q, d)
	}
}

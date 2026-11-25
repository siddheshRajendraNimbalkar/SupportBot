package llm

import "strings"

// EmbedPrefixes returns the task prefixes an embedding model expects for
// search queries and for documents being indexed. nomic-embed-text is trained
// with these prefixes and retrieves noticeably worse without them. Models that
// need no prefix return empty strings.
func EmbedPrefixes(model string) (query, document string) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "nomic-embed-text") {
		return "search_query: ", "search_document: "
	}
	return "", ""
}

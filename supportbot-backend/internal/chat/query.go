package chat

import "strings"

// shortFollowUpWords is the length at or below which a message is treated as a
// likely follow-up ("how much does it cost?", "and for international?").
const shortFollowUpWords = 6

// RetrievalQuery returns the text to embed for retrieval. A short message
// carries little meaning on its own, so it is searched together with the
// user's previous question; longer messages are searched as written. This
// avoids an extra model call while fixing the common "it"/"that" follow-up.
func RetrievalQuery(history []Message, userMessage string) string {
	if len(strings.Fields(userMessage)) > shortFollowUpWords {
		return userMessage
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && strings.TrimSpace(history[i].Content) != "" {
			return strings.TrimSpace(history[i].Content) + "\n" + userMessage
		}
	}
	return userMessage
}

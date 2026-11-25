package chat

import "testing"

func TestRetrievalQueryUsesPreviousQuestionForShortFollowUp(t *testing.T) {
	history := []Message{
		{Role: "user", Content: "What is your refund policy?"},
		{Role: "assistant", Content: "Refunds take 5 days."},
	}
	want := "What is your refund policy?\nand for digital items?"
	if got := RetrievalQuery(history, "and for digital items?"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRetrievalQueryLeavesLongMessagesAlone(t *testing.T) {
	history := []Message{{Role: "user", Content: "earlier question"}}
	msg := "How do I reset my password if I lost access to my email?"
	if got := RetrievalQuery(history, msg); got != msg {
		t.Fatalf("got %q", got)
	}
}

func TestRetrievalQueryWithoutHistory(t *testing.T) {
	if got := RetrievalQuery(nil, "pricing?"); got != "pricing?" {
		t.Fatalf("got %q", got)
	}
}

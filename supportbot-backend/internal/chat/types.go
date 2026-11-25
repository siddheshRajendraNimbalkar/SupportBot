package chat

type Intent string

const (
	IntentGreeting  Intent = "greeting"
	IntentSmalltalk Intent = "smalltalk"
	IntentQuestion  Intent = "question"
)

type Source struct {
	Filename string `json:"filename"`
	PageNo   *int32 `json:"page_no,omitempty"`
}

type Reply struct {
	Reply     string   `json:"reply"`
	Type      string   `json:"type"`
	Sources   []Source `json:"sources"`
	SessionID string   `json:"session_id"`
	TopScore  *float64 `json:"-"`
}

type Message struct {
	Role    string
	Content string
}

type StreamEvent struct {
	Type      string
	Content   string
	Sources   []Source
	ReplyType string
	SessionID string
	TopScore  *float64
	Err       error
}

type BotDetails struct {
	ID                  string
	Name                string
	CompanyName         string
	Greeting            string
	Tone                string
	StyleNotes          string
	ResponseRules       string
	OutOfScopeReply     string
	Language            string
	SimilarityThreshold float64
	ConfigVersion       int32
}

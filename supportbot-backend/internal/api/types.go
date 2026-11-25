package api

type ErrorEnvelope struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ChatRequest struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
}

type ChatSource struct {
	Document string `json:"document"`
	Page     *int32 `json:"page,omitempty"`
}

type ChatResponse struct {
	Reply     string       `json:"reply"`
	Type      string       `json:"type"`
	Sources   []ChatSource `json:"sources"`
	SessionID string       `json:"session_id"`
}

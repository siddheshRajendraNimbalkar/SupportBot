package handlers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nimbalkar/supportbot/internal/chat"
)

type mockChatOrchestrator struct {
	reply chat.Reply
	err   error
}

func (m mockChatOrchestrator) Handle(context.Context, string, string, string) (chat.Reply, error) {
	return m.reply, m.err
}
func (m mockChatOrchestrator) HandleStream(context.Context, string, string, string) (<-chan chat.StreamEvent, error) {
	events := make(chan chat.StreamEvent, 1)
	if m.err != nil {
		close(events)
		return events, m.err
	}
	events <- chat.StreamEvent{Type: "done", ReplyType: m.reply.Type, SessionID: m.reply.SessionID}
	close(events)
	return events, nil
}

func performChatRequest(t *testing.T, handler *ChatHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/v1/bots/:bot_id/chat", handler.Chat)
	request := httptest.NewRequest(http.MethodPost, "/v1/bots/00000000-0000-0000-0000-000000000001/chat", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func ptrInt32(value int32) *int32 { return &value }

func TestChatSuccessContract(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{reply: chat.Reply{
		Reply:     "Answer",
		Type:      "answer",
		Sources:   []chat.Source{{Filename: "guide.pdf", PageNo: ptrInt32(2)}},
		SessionID: "session-1",
	}})
	recorder := performChatRequest(t, handler, `{"session_id":"session-1","message":"How do I?"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte(`"document":"guide.pdf"`)) {
		t.Fatalf("unexpected response: %s", recorder.Body.String())
	}
}

func TestChatStreamSSEContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewChatHandler(mockChatOrchestrator{
		reply: chat.Reply{Reply: "Answer", Type: "answer", Sources: []chat.Source{}, SessionID: "session-1"},
	})
	router := gin.New()
	router.POST("/v1/bots/:bot_id/chat/stream", handler.ChatStream)
	request := httptest.NewRequest(http.MethodPost,
		"/v1/bots/00000000-0000-0000-0000-000000000001/chat/stream",
		bytes.NewBufferString(`{"session_id":"session-1","message":"Hi"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
	}
	body := recorder.Body.String()
	if !bytes.Contains([]byte(body), []byte("event: start")) ||
		!bytes.Contains([]byte(body), []byte("event: done")) {
		t.Fatalf("unexpected SSE: %s", body)
	}
}

func TestChatInvalidJSON(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{})
	if recorder := performChatRequest(t, handler, `{`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestChatInvalidFields(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{})
	if recorder := performChatRequest(t, handler, `{"session_id":"","message":""}`); recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestChatOversizedBody(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{})
	body := `{"session_id":"s","message":"` + string(bytes.Repeat([]byte("x"), 17*1024)) + `"}`
	if recorder := performChatRequest(t, handler, body); recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", recorder.Code)
	}
}

func TestChatBotNotFound(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{err: chat.ErrBotNotFound})
	if recorder := performChatRequest(t, handler, `{"session_id":"s","message":"question"}`); recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestChatBotNotReady(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{err: chat.ErrBotConfigMissing})
	if recorder := performChatRequest(t, handler, `{"session_id":"s","message":"question"}`); recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestChatLLMUnavailable(t *testing.T) {
	handler := NewChatHandler(mockChatOrchestrator{err: errors.New("generate chat response: provider unavailable")})
	if recorder := performChatRequest(t, handler, `{"session_id":"s","message":"question"}`); recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nimbalkar/supportbot/internal/chat"
)

type ChatOrchestrator interface {
	Handle(ctx context.Context, botID, sessionID, message string) (chat.Reply, error)
	HandleStream(ctx context.Context, botID, sessionID, message string) (<-chan chat.StreamEvent, error)
}

type ChatHandler struct {
	orchestrator ChatOrchestrator
}

func NewChatHandler(orchestrator ChatOrchestrator) *ChatHandler {
	return &ChatHandler{orchestrator: orchestrator}
}

type chatRequest struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
}

type chatSource struct {
	Document string `json:"document"`
	Page     *int32 `json:"page,omitempty"`
}

type chatResponse struct {
	Reply     string       `json:"reply"`
	Type      string       `json:"type"`
	Sources   []chatSource `json:"sources"`
	SessionID string       `json:"session_id"`
}

func writeChatError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func (h *ChatHandler) Chat(c *gin.Context) {
	if c.Request.ContentLength > 16*1024 {
		writeChatError(c, http.StatusRequestEntityTooLarge, "file_too_large", "The request body is too large.")
		return
	}
	contentType := c.GetHeader("Content-Type")
	if contentType == "" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "application/json") {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 16*1024+1))
	if err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if len(body) > 16*1024 {
		writeChatError(c, http.StatusRequestEntityTooLarge, "file_too_large", "The request body is too large.")
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var request chatRequest
	if err := decoder.Decode(&request); err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		} else if err != nil {
			writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		}
		return
	}

	botID := c.Param("bot_id")
	if _, err := uuid.Parse(botID); err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	request.SessionID = strings.TrimSpace(request.SessionID)
	if len(request.SessionID) < 1 || len(request.SessionID) > 64 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	request.Message = strings.TrimSpace(request.Message)
	if request.Message == "" || utf8.RuneCountInString(request.Message) > 1000 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()
	reply, err := h.orchestrator.Handle(ctx, botID, request.SessionID, request.Message)
	if err != nil {
		h.mapError(c, err)
		return
	}

	sources := make([]chatSource, 0, len(reply.Sources))
	for _, source := range reply.Sources {
		sources = append(sources, chatSource{Document: source.Filename, Page: source.PageNo})
	}
	c.JSON(http.StatusOK, chatResponse{
		Reply:     reply.Reply,
		Type:      reply.Type,
		Sources:   sources,
		SessionID: reply.SessionID,
	})
}

func (h *ChatHandler) mapError(c *gin.Context, err error) {
	if errors.Is(err, chat.ErrBotNotFound) {
		writeChatError(c, http.StatusNotFound, "bot_not_found", "The bot was not found.")
		return
	}
	if errors.Is(err, chat.ErrBotConfigMissing) {
		writeChatError(c, http.StatusConflict, "bot_not_ready", "The bot is not ready.")
		return
	}
	message := err.Error()
	lower := strings.ToLower(message)
	if strings.Contains(lower, "chat model") ||
		strings.Contains(lower, "generate chat response") ||
		strings.Contains(lower, "embedding provider") ||
		strings.Contains(lower, "generate query embedding") ||
		strings.Contains(lower, "ollama") ||
		strings.Contains(lower, "provider") {
		writeChatError(c, http.StatusServiceUnavailable, "llm_unavailable", "The language model is unavailable.")
		return
	}
	writeChatError(c, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.")
}

func (h *ChatHandler) ChatStream(c *gin.Context) {
	request, valid := h.validateChatRequest(c)
	if !valid {
		return
	}
	botID := c.Param("bot_id")

	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()
	events, err := h.orchestrator.HandleStream(ctx, botID, request.SessionID, request.Message)
	if err != nil {
		h.mapError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	if err := writeSSE(c, "start", gin.H{"session_id": request.SessionID}); err != nil {
		return
	}
	for event := range events {
		if ctx.Err() != nil {
			return
		}
		switch event.Type {
		case "token":
			if err := writeSSE(c, "token", gin.H{"content": event.Content}); err != nil {
				return
			}
		case "sources":
			sources := make([]chatSource, 0, len(event.Sources))
			for _, source := range event.Sources {
				sources = append(sources, chatSource{Document: source.Filename, Page: source.PageNo})
			}
			if err := writeSSE(c, "sources", gin.H{"sources": sources}); err != nil {
				return
			}
		case "done":
			if err := writeSSE(c, "done", gin.H{"type": event.ReplyType, "session_id": event.SessionID}); err != nil {
				return
			}
			return
		case "error":
			code := "llm_unavailable"
			message := "The language model is unavailable."
			if event.Err != nil {
				text := strings.ToLower(event.Err.Error())
				if strings.Contains(text, "persist") || strings.Contains(text, "database") {
					code = "service_unavailable"
					message = "The service is temporarily unavailable."
				}
			}
			_ = writeSSE(c, "error", gin.H{"error": gin.H{"code": code, "message": message}})
			return
		}
	}
}

func (h *ChatHandler) validateChatRequest(c *gin.Context) (chatRequest, bool) {
	if c.Request.ContentLength > 16*1024 {
		writeChatError(c, http.StatusRequestEntityTooLarge, "file_too_large", "The request body is too large.")
		return chatRequest{}, false
	}
	contentType := c.GetHeader("Content-Type")
	if contentType == "" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "application/json") {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return chatRequest{}, false
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 16*1024+1))
	if err != nil || len(body) > 16*1024 {
		writeChatError(c, http.StatusRequestEntityTooLarge, "file_too_large", "The request body is too large.")
		return chatRequest{}, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var request chatRequest
	if err := decoder.Decode(&request); err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return chatRequest{}, false
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return chatRequest{}, false
	}
	botID := c.Param("bot_id")
	if _, err := uuid.Parse(botID); err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return chatRequest{}, false
	}
	request.SessionID = strings.TrimSpace(request.SessionID)
	request.Message = strings.TrimSpace(request.Message)
	if len(request.SessionID) < 1 || len(request.SessionID) > 64 ||
		request.Message == "" || utf8.RuneCountInString(request.Message) > 1000 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return chatRequest{}, false
	}
	return request, true
}

func writeSSE(c *gin.Context, event string, data interface{}) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	c.Writer.(interface{ Flush() }).Flush()
	return nil
}

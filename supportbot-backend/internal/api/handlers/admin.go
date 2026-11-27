package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/auth"
	"github.com/nimbalkar/supportbot/internal/store"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

type AdminHandler struct {
	repository *store.Repository
}

func NewAdminHandler(repository *store.Repository) *AdminHandler {
	return &AdminHandler{repository: repository}
}

func tenantFromContext(c *gin.Context) (pgtype.UUID, bool) {
	value, exists := c.Get("tenant_id")
	if !exists {
		return pgtype.UUID{}, false
	}
	parsed, err := uuid.Parse(value.(string))
	if err != nil {
		return pgtype.UUID{}, false
	}
	return pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}, true
}

func parseUUIDParam(c *gin.Context) (pgtype.UUID, bool) {
	parsed, err := uuid.Parse(c.Param("bot_id"))
	if err != nil {
		return pgtype.UUID{}, false
	}
	return pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}, true
}

func pagination(c *gin.Context) (int32, int32, bool) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		return 0, 0, false
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		return 0, 0, false
	}
	return int32(limit), int32(offset), true
}

func adminError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func (h *AdminHandler) ensureBot(c *gin.Context, botID pgtype.UUID, tenantID pgtype.UUID) (generated.GetBotRow, bool) {
	bot, err := h.repository.GetBotForTenant(c.Request.Context(), botID, tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			adminError(c, http.StatusNotFound, "bot_not_found", "The bot was not found.")
		} else {
			adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		}
		return generated.GetBotRow{}, false
	}
	return bot, true
}

type createBotRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *AdminHandler) CreateBot(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	var request createBotRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	if len(request.Name) < 1 || len(request.Name) > 120 || len(request.Description) > 1000 {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	botArg := generated.CreateBotParams{
		TenantID:    tenantID,
		Name:        request.Name,
		Description: request.Description,
		Status:      "pending",
	}
	configArg := generated.CreateBotConfigParams{
		BotName:             request.Name,
		CompanyName:         "",
		Greeting:            "Hello!",
		Tone:                "friendly",
		StyleNotes:          "",
		ResponseRules:       "",
		OutOfScopeReply:     "I cannot answer that.",
		EscalationContact:   "",
		Language:            "en",
		SimilarityThreshold: 0.55,
	}
	bot, _, err := h.repository.CreateBotWithDefaultConfig(c.Request.Context(), botArg, configArg)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The bot could not be initialized.")
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id": botIDText(bot.ID), "tenant_id": tenantIDText(tenantID),
		"name": bot.Name, "description": request.Description,
		"status": "pending", "created_at": bot.CreatedAt,
	})
}

func tenantIDText(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

func validBrowserOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	if parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	return true
}

func botIDText(id pgtype.UUID) string {
	return tenantIDText(id)
}

func (h *AdminHandler) ListBots(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	limit, offset, ok := pagination(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	bots, err := h.repository.ListBotsByTenant(c.Request.Context(), tenantID, limit, offset)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	items := make([]gin.H, 0, len(bots))
	for _, bot := range bots {
		items = append(items, gin.H{
			"id": botIDText(bot.ID), "name": bot.Name, "description": botDescription(bot),
			"status": botStatus(bot), "created_at": bot.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"bots": items, "limit": limit, "offset": offset})
}

func (h *AdminHandler) GetDashboardOverview(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	overview, err := h.repository.GetDashboardOverview(c.Request.Context(), tenantID)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The dashboard could not be loaded.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"bots": json.RawMessage(overview.Bots), "documents": overview.Documents,
		"processing_documents": overview.ProcessingDocuments,
		"api_keys":             overview.APIKeys, "conversations": json.RawMessage(overview.Conversations),
	})
}

func (h *AdminHandler) GetBot(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	bot, ok := h.ensureBot(c, botID, tenantID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": tenantIDText(bot.ID), "name": bot.Name, "description": bot.Description,
		"status": bot.Status, "created_at": bot.CreatedAt,
	})
}

func (h *AdminHandler) GetBotStats(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	stats, err := h.repository.GetBotReplyStats(c.Request.Context(), botID)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "Bot reply statistics could not be loaded.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"answered": stats.Answered, "cached": stats.Cached, "fallback": stats.Fallback,
		"greetings": stats.Greetings, "unanswered_questions": json.RawMessage(stats.UnansweredQuestions),
	})
}

func (h *AdminHandler) ClearBotCache(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	if err := h.repository.ClearQueryCache(c.Request.Context(), botID); err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The cache could not be cleared.")
		return
	}
	c.Status(http.StatusNoContent)
}

type updateBotRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

func (h *AdminHandler) UpdateBot(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	var request updateBotRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if request.Name != nil {
		*request.Name = strings.TrimSpace(*request.Name)
		if len(*request.Name) < 1 || len(*request.Name) > 120 {
			adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
			return
		}
	}
	if request.Description != nil && len(*request.Description) > 1000 {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	updated, err := h.repository.UpdateBot(c.Request.Context(), generated.UpdateBotParams{
		ID: botID, TenantID: tenantID, Name: request.Name, Description: request.Description,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": tenantIDText(updated.ID), "name": updated.Name, "description": updated.Description,
		"status": updated.Status, "created_at": updated.CreatedAt,
	})
}

func (h *AdminHandler) DeleteBot(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	if err := h.repository.DeleteBot(c.Request.Context(), botID, tenantID); err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	c.Status(http.StatusNoContent)
}

type botConfigRequest struct {
	BotName             string  `json:"bot_name"`
	CompanyName         string  `json:"company_name"`
	Greeting            string  `json:"greeting"`
	Tone                string  `json:"tone"`
	StyleNotes          string  `json:"style_notes"`
	ResponseRules       string  `json:"response_rules"`
	OutOfScopeReply     string  `json:"out_of_scope_reply"`
	EscalationContact   string  `json:"escalation_contact"`
	Language            string  `json:"language"`
	SimilarityThreshold float64 `json:"similarity_threshold"`
}

func (h *AdminHandler) GetBotConfig(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	config, err := h.repository.GetBotConfig(c.Request.Context(), botID)
	if err != nil {
		adminError(c, http.StatusConflict, "bot_not_ready", "The bot configuration is not ready.")
		return
	}
	c.JSON(http.StatusOK, botConfigRequest{
		BotName: config.BotName, CompanyName: config.CompanyName, Greeting: config.Greeting,
		Tone: config.Tone, StyleNotes: config.StyleNotes, ResponseRules: config.ResponseRules,
		OutOfScopeReply: config.OutOfScopeReply, EscalationContact: config.EscalationContact,
		Language: config.Language, SimilarityThreshold: config.SimilarityThreshold,
	})
}

func (h *AdminHandler) PutBotConfig(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	var request botConfigRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if strings.TrimSpace(request.BotName) == "" || len(request.BotName) > 120 ||
		request.SimilarityThreshold < 0 || request.SimilarityThreshold > 1 ||
		len(request.Language) > 35 || len(request.OutOfScopeReply) > 2000 {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	updated, err := h.repository.UpdateBotConfig(c.Request.Context(), generated.UpdateBotConfigParams{
		BotID: botID, BotName: request.BotName, CompanyName: request.CompanyName,
		Greeting: request.Greeting, Tone: request.Tone, StyleNotes: request.StyleNotes,
		ResponseRules: request.ResponseRules, OutOfScopeReply: request.OutOfScopeReply,
		EscalationContact: request.EscalationContact, Language: request.Language,
		SimilarityThreshold: request.SimilarityThreshold,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	c.JSON(http.StatusOK, botConfigRequest{
		BotName: updated.BotName, CompanyName: updated.CompanyName, Greeting: updated.Greeting,
		Tone: updated.Tone, StyleNotes: updated.StyleNotes, ResponseRules: updated.ResponseRules,
		OutOfScopeReply: updated.OutOfScopeReply, EscalationContact: updated.EscalationContact,
		Language: updated.Language, SimilarityThreshold: updated.SimilarityThreshold,
	})
}

func (h *AdminHandler) UploadDocument(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 5*1024*1024)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			adminError(c, http.StatusRequestEntityTooLarge, "file_too_large", "The upload is too large.")
		} else {
			adminError(c, http.StatusBadRequest, "invalid_request", "The upload is invalid.")
		}
		return
	}
	defer file.Close()
	extension := strings.ToLower(filepath.Ext(header.Filename))
	if extension != ".pdf" && extension != ".md" && extension != ".txt" {
		adminError(c, http.StatusBadRequest, "invalid_request", "Only PDF, Markdown, and TXT uploads are supported.")
		return
	}
	if extension == ".pdf" {
		signature := make([]byte, 5)
		n, readErr := io.ReadFull(file, signature)
		if readErr != nil || n != 5 || string(signature) != "%PDF-" {
			adminError(c, http.StatusBadRequest, "invalid_request", "The PDF file is invalid.")
			return
		}
		if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
			adminError(c, http.StatusBadRequest, "invalid_request", "The upload is invalid.")
			return
		}
	}
	safeFilename := filepath.Base(header.Filename)
	document, err := h.repository.CreateDocument(c.Request.Context(), generated.CreateDocumentParams{
		BotID:    botID,
		Filename: safeFilename,
	})
	if err != nil {
		slog.Error("upload: create document record", "err", err)
		adminError(c, http.StatusInternalServerError, "internal_error", "The document could not be created.")
		return
	}

	uploadDir := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		slog.Error("upload: mkdir", "dir", uploadDir, "err", err)
		adminError(c, http.StatusInternalServerError, "internal_error", "The document could not be stored.")
		return
	}
	docID := tenantIDText(document.ID)
	storagePath := filepath.Join(uploadDir, docID+extension)
	dst, err := os.OpenFile(storagePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		slog.Error("upload: open file", "path", storagePath, "err", err)
		adminError(c, http.StatusInternalServerError, "internal_error", "The document could not be stored.")
		return
	}
	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		os.Remove(storagePath)
		slog.Error("upload: copy file", "path", storagePath, "err", err)
		adminError(c, http.StatusInternalServerError, "internal_error", "The document could not be stored.")
		return
	}
	dst.Close()

	if _, err := h.repository.SetDocumentStoragePath(c.Request.Context(), generated.SetDocumentStoragePathParams{
		ID:          document.ID,
		BotID:       botID,
		StoragePath: &storagePath,
	}); err != nil {
		os.Remove(storagePath)
		slog.Error("upload: set storage path", "doc_id", docID, "err", err)
		adminError(c, http.StatusInternalServerError, "internal_error", "The document could not be stored.")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id": docID, "filename": document.Filename,
		"status": "pending", "created_at": document.CreatedAt,
	})
}

func (h *AdminHandler) ListDocuments(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	limit, offset, ok := pagination(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	documents, err := h.repository.ListDocumentsByBot(c.Request.Context(), generated.ListDocumentsByBotParams{
		BotID: botID, Limit: limit, Offset: offset,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	items := make([]gin.H, 0, len(documents))
	for _, document := range documents {
		items = append(items, gin.H{
			"id": tenantIDText(document.ID), "filename": document.Filename,
			"status": document.Status, "error": document.Error, "created_at": document.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"documents": items, "limit": limit, "offset": offset})
}

func (h *AdminHandler) GetDocument(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	documentID, err := uuid.Parse(c.Param("document_id"))
	if err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	document, err := h.repository.GetDocument(c.Request.Context(), generated.GetDocumentParams{
		ID: pgtype.UUID{Bytes: [16]byte(documentID), Valid: true}, BotID: botID,
	})
	if err != nil {
		adminError(c, http.StatusNotFound, "document_not_found", "The document was not found.")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": tenantIDText(document.ID), "filename": document.Filename,
		"status": document.Status, "error": document.Error, "created_at": document.CreatedAt,
	})
}

func (h *AdminHandler) DeleteDocument(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	documentID, err := uuid.Parse(c.Param("document_id"))
	if err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	err = h.repository.DeleteDocument(c.Request.Context(), generated.DeleteDocumentParams{
		ID: pgtype.UUID{Bytes: [16]byte(documentID), Valid: true}, BotID: botID,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	c.Status(http.StatusNoContent)
}

type createAPIKeyRequest struct {
	Name           string   `json:"name"`
	AllowedOrigins []string `json:"allowed_origins"`
}

func (h *AdminHandler) CreateAPIKey(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	var request createAPIKeyRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if len(request.Name) > 120 {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	for _, origin := range request.AllowedOrigins {
		if !validBrowserOrigin(origin) {
			adminError(c, http.StatusBadRequest, "invalid_request", "An allowed origin is invalid.")
			return
		}
	}
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The API key could not be created.")
		return
	}
	secret := "sb_" + hex.EncodeToString(secretBytes)
	prefix := secret[:12]
	key, err := h.repository.CreateAPIKey(c.Request.Context(), generated.CreateAPIKeyParams{
		BotID:          botID,
		KeyHash:        auth.HashAPIKey(secret),
		KeyPrefix:      prefix,
		Label:          request.Name,
		AllowedOrigins: request.AllowedOrigins,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The API key could not be created.")
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id":              tenantIDText(key.ID),
		"key":             secret,
		"prefix":          key.KeyPrefix,
		"name":            key.Label,
		"allowed_origins": key.AllowedOrigins,
		"created_at":      key.CreatedAt,
	})
}

func (h *AdminHandler) ListAPIKeys(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	keys, err := h.repository.ListAPIKeysByBot(c.Request.Context(), botID)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	items := make([]gin.H, 0, len(keys))
	for _, key := range keys {
		status := "active"
		if key.RevokedAt.Valid {
			status = "revoked"
		}
		items = append(items, gin.H{
			"id":              tenantIDText(key.ID),
			"name":            key.Label,
			"prefix":          key.KeyPrefix,
			"allowed_origins": key.AllowedOrigins,
			"status":          status,
			"created_at":      key.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"api_keys": items})
}

func (h *AdminHandler) RevokeAPIKey(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	keyID, err := uuid.Parse(c.Param("key_id"))
	if err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	_, err = h.repository.RevokeAPIKey(c.Request.Context(), generated.RevokeAPIKeyParams{
		ID:    pgtype.UUID{Bytes: [16]byte(keyID), Valid: true},
		BotID: botID,
	})
	if err != nil {
		adminError(c, http.StatusNotFound, "api_key_not_found", "The API key was not found.")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AdminHandler) ListConversations(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	limit, offset, ok := pagination(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	search := strings.TrimSpace(c.Query("q"))
	if len(search) > 200 {
		adminError(c, http.StatusBadRequest, "invalid_request", "Search text is too long.")
		return
	}
	conversations, total, err := h.repository.SearchConversationsByBot(c.Request.Context(), botID, search, limit, offset)
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	items := make([]gin.H, 0, len(conversations))
	for _, conversation := range conversations {
		items = append(items, gin.H{
			"id":         tenantIDText(conversation.ID),
			"session_id": conversation.SessionID,
			"created_at": conversation.CreatedAt,
			"preview":    conversation.Preview,
		})
	}
	c.JSON(http.StatusOK, gin.H{"conversations": items, "total": total, "limit": limit, "offset": offset})
}

func (h *AdminHandler) GetConversation(c *gin.Context) {
	tenantID, ok := tenantFromContext(c)
	if !ok {
		adminError(c, http.StatusUnauthorized, "unauthorized", "Authentication is required.")
		return
	}
	botID, ok := parseUUIDParam(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	conversationID, err := uuid.Parse(c.Param("conversation_id"))
	if err != nil {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	if _, ok := h.ensureBot(c, botID, tenantID); !ok {
		return
	}
	conversation, err := h.repository.GetConversation(c.Request.Context(), generated.GetConversationParams{
		ID: pgtype.UUID{Bytes: [16]byte(conversationID), Valid: true}, BotID: botID,
	})
	if err != nil {
		adminError(c, http.StatusNotFound, "conversation_not_found", "The conversation was not found.")
		return
	}
	limit, offset, ok := pagination(c)
	if !ok {
		adminError(c, http.StatusBadRequest, "invalid_request", "The request is invalid.")
		return
	}
	messages, err := h.repository.ListMessages(c.Request.Context(), generated.ListMessagesParams{
		ConversationID: conversation.ID, Limit: limit, Offset: offset,
	})
	if err != nil {
		adminError(c, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
		return
	}
	items := make([]gin.H, 0, len(messages))
	for _, message := range messages {
		items = append(items, gin.H{
			"id":         tenantIDText(message.ID),
			"role":       message.Role,
			"content":    message.Content,
			"reply_type": message.ReplyType,
			"top_score":  message.TopScore,
			"sources":    json.RawMessage(message.Sources),
			"created_at": message.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"id":         tenantIDText(conversation.ID),
		"session_id": conversation.ExternalSessionID,
		"created_at": conversation.CreatedAt,
		"messages":   items,
	})
}

func botDescription(bot generated.Bot) string { return bot.Description }
func botStatus(bot generated.Bot) string      { return bot.Status }

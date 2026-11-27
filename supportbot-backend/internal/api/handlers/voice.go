package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const maxVoiceUpload = 10 << 20

type VoiceHandler struct {
	apiKey string
	client *http.Client
}

func NewVoiceHandler(apiKey string) *VoiceHandler {
	return &VoiceHandler{apiKey: apiKey, client: &http.Client{Timeout: 45 * time.Second}}
}

func (h *VoiceHandler) Transcribe(c *gin.Context) {
	if h.apiKey == "" {
		writeChatError(c, http.StatusServiceUnavailable, "voice_unavailable", "Voice features are not configured.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxVoiceUpload)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_audio", "Record a short voice message and try again.")
		return
	}
	defer file.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", header.Filename)
	if err == nil {
		_, err = io.Copy(part, file)
	}
	if err == nil {
		err = mw.WriteField("model", "saaras:v4")
	}
	if err == nil {
		err = mw.WriteField("mode", "transcribe")
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		writeChatError(c, http.StatusBadRequest, "invalid_audio", "The microphone recording could not be processed.")
		return
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "https://api.sarvam.ai/speech-to-text", &body)
	if err != nil {
		writeChatError(c, http.StatusInternalServerError, "voice_error", "Speech recognition failed.")
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("api-subscription-key", h.apiKey)
	resp, err := h.client.Do(req)
	if err != nil {
		writeChatError(c, http.StatusBadGateway, "voice_error", "Speech recognition is unavailable.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeChatError(c, http.StatusBadGateway, "voice_error", "Speech recognition failed. Try again.")
		return
	}
	var result struct {
		Transcript string `json:"transcript"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || strings.TrimSpace(result.Transcript) == "" {
		writeChatError(c, http.StatusBadGateway, "voice_error", "No speech was detected.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"transcript": result.Transcript})
}

func (h *VoiceHandler) Speak(c *gin.Context) {
	if h.apiKey == "" {
		writeChatError(c, http.StatusServiceUnavailable, "voice_unavailable", "Voice features are not configured.")
		return
	}
	var input struct {
		Text     string `json:"text"`
		Language string `json:"language_code"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Text) == "" || len([]rune(input.Text)) > 2500 {
		writeChatError(c, http.StatusBadRequest, "invalid_request", "Text must contain between 1 and 2500 characters.")
		return
	}
	if input.Language == "" {
		input.Language = "en-IN"
	}
	body, _ := json.Marshal(map[string]string{"text": input.Text, "target_language_code": input.Language, "model": "bulbul:v3", "speaker": "ishita"})
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "https://api.sarvam.ai/text-to-speech", bytes.NewReader(body))
	if err != nil {
		writeChatError(c, http.StatusInternalServerError, "voice_error", "Speech synthesis failed.")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-subscription-key", h.apiKey)
	resp, err := h.client.Do(req)
	if err != nil {
		writeChatError(c, http.StatusBadGateway, "voice_error", "Speech synthesis is unavailable.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeChatError(c, http.StatusBadGateway, "voice_error", "Speech synthesis failed. Try again.")
		return
	}
	var result struct {
		Audios []string `json:"audios"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 5<<20)).Decode(&result); err != nil || len(result.Audios) == 0 {
		writeChatError(c, http.StatusBadGateway, "voice_error", "Speech synthesis returned no audio.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"audio": result.Audios[0]})
}

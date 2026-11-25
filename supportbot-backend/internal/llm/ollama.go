package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type OllamaProvider struct {
	baseURL    string
	chatModel  string
	embedModel string
	client     *http.Client
}

type ollamaEmbedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

type ollamaEmbedResponse struct {
	Embedding  []float32   `json:"embedding"`
	Embeddings [][]float32 `json:"embeddings"`
}

type ollamaChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type ollamaChatResponse struct {
	Message *struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Response string `json:"response"`
	Error    string `json:"error"`
}

type ollamaTagsResponse struct {
	Models []struct {
		Name  string `json:"name"`
		Model string `json:"model"`
	} `json:"models"`
}

func NewOllamaProvider(baseURL, chatModel, embedModel string, timeout time.Duration) (*OllamaProvider, error) {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return NewOllamaProviderWithClient(baseURL, chatModel, embedModel, &http.Client{Timeout: timeout})
}

func NewOllamaProviderWithClient(baseURL, chatModel, embedModel string, client *http.Client) (*OllamaProvider, error) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("OLLAMA_URL is required")
	}
	if strings.TrimSpace(chatModel) == "" {
		return nil, fmt.Errorf("CHAT_MODEL is required")
	}
	if strings.TrimSpace(embedModel) == "" {
		return nil, fmt.Errorf("EMBED_MODEL is required")
	}
	if client == nil {
		return nil, fmt.Errorf("HTTP client is required")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid OLLAMA_URL")
	}
	return &OllamaProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		chatModel:  chatModel,
		embedModel: embedModel,
		client:     client,
	}, nil
}

func (p *OllamaProvider) Embed(ctx context.Context, input string) ([]float32, error) {
	if strings.TrimSpace(input) == "" {
		return nil, fmt.Errorf("embedding input cannot be empty")
	}
	body, err := json.Marshal(ollamaEmbedRequest{Model: p.embedModel, Input: input})
	if err != nil {
		return nil, fmt.Errorf("encode Ollama embedding request: %w", err)
	}
	resp, err := p.post(ctx, "/api/embed", body)
	if err != nil {
		return nil, err
	}
	var parsed ollamaEmbedResponse
	if err := json.Unmarshal(resp, &parsed); err != nil {
		return nil, fmt.Errorf("decode Ollama embedding response: %w", err)
	}
	if len(parsed.Embeddings) > 0 {
		if len(parsed.Embeddings[0]) == 0 {
			return nil, fmt.Errorf("Ollama returned an empty embedding")
		}
		return parsed.Embeddings[0], nil
	}
	if len(parsed.Embedding) == 0 {
		return nil, fmt.Errorf("Ollama returned an empty embedding")
	}
	return parsed.Embedding, nil
}

func (p *OllamaProvider) Chat(ctx context.Context, messages []Message) (string, error) {
	if len(messages) == 0 {
		return "", fmt.Errorf("chat messages cannot be empty")
	}
	for i, message := range messages {
		role := strings.TrimSpace(message.Role)
		if role != "system" && role != "user" && role != "assistant" {
			return "", fmt.Errorf("chat message %d has invalid role %q", i, role)
		}
		if strings.TrimSpace(message.Content) == "" {
			return "", fmt.Errorf("chat message %d has empty content", i)
		}
	}
	body, err := json.Marshal(ollamaChatRequest{Model: p.chatModel, Messages: messages, Stream: false})
	if err != nil {
		return "", fmt.Errorf("encode Ollama chat request: %w", err)
	}
	resp, err := p.post(ctx, "/api/chat", body)
	if err != nil {
		return "", err
	}
	var parsed ollamaChatResponse
	if err := json.Unmarshal(resp, &parsed); err != nil {
		return "", fmt.Errorf("decode Ollama chat response: %w", err)
	}
	if parsed.Error != "" {
		return "", fmt.Errorf("Ollama chat failed: %s", parsed.Error)
	}
	content := strings.TrimSpace(parsed.Response)
	if parsed.Message != nil && strings.TrimSpace(parsed.Message.Content) != "" {
		content = strings.TrimSpace(parsed.Message.Content)
	}
	if content == "" {
		return "", fmt.Errorf("Ollama returned an empty chat response")
	}
	return content, nil
}

func (p *OllamaProvider) ChatStream(ctx context.Context, messages []Message) (<-chan StreamChunk, error) {
	if len(messages) == 0 {
		return nil, fmt.Errorf("chat messages cannot be empty")
	}
	for i, message := range messages {
		role := strings.TrimSpace(message.Role)
		if role != "system" && role != "user" && role != "assistant" {
			return nil, fmt.Errorf("chat message %d has invalid role %q", i, role)
		}
		if strings.TrimSpace(message.Content) == "" {
			return nil, fmt.Errorf("chat message %d has empty content", i)
		}
	}

	body, err := json.Marshal(ollamaChatRequest{Model: p.chatModel, Messages: messages, Stream: true})
	if err != nil {
		return nil, fmt.Errorf("encode Ollama chat stream request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Ollama chat stream request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if errorsIsTimeout(err) {
			return nil, fmt.Errorf("Ollama chat stream timed out: %w", err)
		}
		return nil, fmt.Errorf("connect to Ollama chat stream: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if readErr != nil {
			return nil, fmt.Errorf("read Ollama chat stream error response: %w", readErr)
		}
		message := strings.TrimSpace(string(responseBody))
		if len(message) > 500 {
			message = message[:500]
		}
		return nil, fmt.Errorf("Ollama chat stream returned HTTP %d: %s", resp.StatusCode, message)
	}

	chunks := make(chan StreamChunk)
	go func() {
		defer close(chunks)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 4096), 4<<20)
		sawContent := false
		for scanner.Scan() {
			if ctx.Err() != nil {
				chunks <- StreamChunk{Err: ctx.Err()}
				return
			}
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var parsed ollamaChatResponse
			if err := json.Unmarshal([]byte(line), &parsed); err != nil {
				chunks <- StreamChunk{Err: fmt.Errorf("decode Ollama chat stream response: %w", err)}
				return
			}
			if parsed.Error != "" {
				chunks <- StreamChunk{Err: fmt.Errorf("Ollama chat stream failed")}
				return
			}
			content := ""
			if parsed.Message != nil {
				content = parsed.Message.Content
			} else if parsed.Response != "" {
				content = parsed.Response
			}
			if content != "" {
				sawContent = true
				select {
				case chunks <- StreamChunk{Content: content}:
				case <-ctx.Done():
					chunks <- StreamChunk{Err: ctx.Err()}
					return
				}
			}
		}
		if err := scanner.Err(); err != nil {
			chunks <- StreamChunk{Err: fmt.Errorf("read Ollama chat stream: %w", err)}
			return
		}
		if ctx.Err() != nil {
			chunks <- StreamChunk{Err: ctx.Err()}
			return
		}
		if !sawContent {
			chunks <- StreamChunk{Err: fmt.Errorf("Ollama returned an empty chat stream")}
			return
		}
		select {
		case chunks <- StreamChunk{Done: true}:
		case <-ctx.Done():
			chunks <- StreamChunk{Err: ctx.Err()}
		}
	}()
	return chunks, nil
}

// Check verifies Ollama connectivity and that both configured models are available.
func (p *OllamaProvider) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/tags", nil)
	if err != nil {
		return fmt.Errorf("create Ollama health request: %w", err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if errorsIsTimeout(err) {
			return fmt.Errorf("Ollama health check timed out: %w", err)
		}
		return fmt.Errorf("cannot connect to Ollama at %s: %w", p.baseURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read Ollama model list: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Ollama model list returned HTTP %d", resp.StatusCode)
	}
	var tags ollamaTagsResponse
	if err := json.Unmarshal(body, &tags); err != nil {
		return fmt.Errorf("decode Ollama model list: %w", err)
	}
	if err := p.checkModel(tags, p.chatModel, "chat"); err != nil {
		return err
	}
	if err := p.checkModel(tags, p.embedModel, "embedding"); err != nil {
		return err
	}
	return nil
}

func (p *OllamaProvider) checkModel(tags ollamaTagsResponse, model, kind string) error {
	for _, listed := range tags.Models {
		names := []string{listed.Name, listed.Model}
		for _, name := range names {
			if name == model || name == model+":latest" ||
				(!strings.Contains(model, ":") && strings.TrimSuffix(name, ":latest") == model) {
				return nil
			}
		}
	}
	return fmt.Errorf("%s model %q is not available in Ollama; pull it with: docker compose exec ollama ollama pull %s", kind, model, model)
}

func (p *OllamaProvider) post(ctx context.Context, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Ollama request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if errorsIsTimeout(err) {
			return nil, fmt.Errorf("Ollama request timed out: %w", err)
		}
		return nil, fmt.Errorf("connect to Ollama: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read Ollama response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(responseBody))
		if message == "" {
			message = resp.Status
		}
		if len(message) > 500 {
			message = message[:500]
		}
		return nil, fmt.Errorf("Ollama returned HTTP %d: %s", resp.StatusCode, message)
	}
	return responseBody, nil
}

func errorsIsTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestProvider(t *testing.T, handler http.HandlerFunc) (*OllamaProvider, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	provider, err := NewOllamaProviderWithClient(server.URL, "chat-test", "embed-test", server.Client())
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	return provider, server
}

func TestOllamaEmbedParsesEmbeddings(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embed" {
			t.Errorf("path = %s, want /api/embed", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"embeddings":[[0.25,-0.5,1.0]]}`))
	})
	defer server.Close()

	embedding, err := provider.Embed(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if len(embedding) != 3 || embedding[0] != 0.25 || embedding[2] != 1 {
		t.Fatalf("unexpected embedding: %v", embedding)
	}
}

func TestOllamaEmbedParsesLegacyEmbedding(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"embedding":[1,2,3]}`))
	})
	defer server.Close()

	embedding, err := provider.Embed(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if len(embedding) != 3 {
		t.Fatalf("embedding length = %d, want 3", len(embedding))
	}
}

func TestOllamaChatParsesResponse(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s, want /api/chat", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"Hello there"}}`))
	})
	defer server.Close()

	answer, err := provider.Chat(context.Background(), []Message{
		{Role: "system", Content: "Be helpful"},
		{Role: "user", Content: "Hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if answer != "Hello there" {
		t.Fatalf("answer = %q", answer)
	}
}

func TestOllamaHTTPError(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
	})
	defer server.Close()

	_, err := provider.Chat(context.Background(), []Message{{Role: "user", Content: "Hi"}})
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("expected HTTP 404 error, got %v", err)
	}
}

func TestOllamaTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte(`{"embeddings":[[1]]}`))
	}))
	defer server.Close()
	provider, err := NewOllamaProviderWithClient(server.URL, "chat-test", "embed-test", &http.Client{Timeout: 10 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Embed(context.Background(), "hello")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestOllamaInvalidAndEmptyResponses(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		embed bool
	}{
		{name: "malformed chat", body: `{`, embed: false},
		{name: "empty chat", body: `{"message":{"role":"assistant","content":" "}}`, embed: false},
		{name: "malformed embedding", body: `{`, embed: true},
		{name: "empty embedding", body: `{"embeddings":[[]]}`, embed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			})
			defer server.Close()
			var err error
			if tt.embed {
				_, err = provider.Embed(context.Background(), "hello")
			} else {
				_, err = provider.Chat(context.Background(), []Message{{Role: "user", Content: "Hi"}})
			}
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestOllamaRejectsInvalidMessages(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {})
	defer server.Close()

	_, err := provider.Chat(context.Background(), []Message{{Role: "tool", Content: "Hi"}})
	if err == nil {
		t.Fatal("expected invalid role error")
	}
}

func TestOllamaChatStream(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"We \"}}"))
		_, _ = w.Write([]byte("\n"))
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"offer support\"},\"done\":true}"))
	})
	defer server.Close()

	chunks, err := provider.ChatStream(context.Background(), []Message{{Role: "user", Content: "Hi"}})
	if err != nil {
		t.Fatal(err)
	}
	var content strings.Builder
	for chunk := range chunks {
		if chunk.Err != nil {
			t.Fatal(chunk.Err)
		}
		content.WriteString(chunk.Content)
	}
	if content.String() != "We offer support" {
		t.Fatalf("stream content = %q", content.String())
	}
}

func TestOllamaChatStreamMalformedResponse(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{malformed"))
	})
	defer server.Close()

	chunks, err := provider.ChatStream(context.Background(), []Message{{Role: "user", Content: "Hi"}})
	if err != nil {
		t.Fatal(err)
	}
	chunk := <-chunks
	if chunk.Err == nil {
		t.Fatal("expected malformed stream error")
	}
}

func TestOllamaChatStreamCancellation(t *testing.T) {
	provider, server := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"message\":{\"role\":\"assistant\",\"content\":\"partial\"}}"))
	})
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	chunks, err := provider.ChatStream(ctx, []Message{{Role: "user", Content: "Hi"}})
	if err == nil {
		<-chunks
		t.Fatal("expected cancellation error")
	}
}

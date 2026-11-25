package store

import (
	"context"
	"os"
	"testing"

	generated "github.com/nimbalkar/supportbot/internal/store/db"
	pgvector "github.com/pgvector/pgvector-go"
)

func TestDatabaseIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL/pgvector integration tests")
	}
	ctx := context.Background()
	database, err := OpenDatabase(ctx, DatabaseConfig{URL: databaseURL, MaxConns: 5, MinConns: 0})
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer database.Close()
	repository := NewRepository(database)

	tenant, err := repository.CreateTenant(ctx, "Test Tenant")
	if err != nil {
		t.Fatal(err)
	}
	bot, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Test Bot"})
	if err != nil {
		t.Fatal(err)
	}
	botA := bot
	botB, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Other Bot"})
	if err != nil {
		t.Fatal(err)
	}

	document, err := repository.CreateDocument(ctx, generated.CreateDocumentParams{
		BotID:    botA.ID,
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatal(err)
	}
	valuesA := make([]float32, 768)
	valuesA[0] = 1
	vectorA := pgvector.NewVector(valuesA)
	_, err = repository.CreateChunk(ctx, generated.CreateChunkParams{
		DocumentID: document.ID,
		BotID:      botA.ID,
		Content:    "bot A content",
		Embedding:  vectorA,
	})
	if err != nil {
		t.Fatal(err)
	}

	otherDocument, err := repository.CreateDocument(ctx, generated.CreateDocumentParams{
		BotID:    botB.ID,
		Filename: "other.txt",
	})
	if err != nil {
		t.Fatal(err)
	}
	valuesB := make([]float32, 768)
	valuesB[1] = 1
	vectorB := pgvector.NewVector(valuesB)
	_, err = repository.CreateChunk(ctx, generated.CreateChunkParams{
		DocumentID: otherDocument.ID,
		BotID:      botB.ID,
		Content:    "bot B content",
		Embedding:  vectorB,
	})
	if err != nil {
		t.Fatal(err)
	}

	results, err := repository.SearchChunksByBot(ctx, generated.SearchChunksByBotParams{
		Embedding:   vectorA,
		BotID:       botA.ID,
		ResultLimit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].BotID != botA.ID {
		t.Fatalf("bot-scoped vector search returned unexpected rows: %+v", results)
	}

	_, err = repository.CreateConversation(ctx, generated.CreateConversationParams{
		BotID:             botA.ID,
		ExternalSessionID: "unique-session",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreateConversation(ctx, generated.CreateConversationParams{
		BotID:             botA.ID,
		ExternalSessionID: "unique-session",
	}); err == nil {
		t.Fatal("duplicate (bot_id, external_session_id) should fail")
	}

	_, err = repository.CreateAPIKey(ctx, generated.CreateAPIKeyParams{
		BotID:          botA.ID,
		KeyHash:        "test-key-hash",
		KeyPrefix:      "sk_test",
		Label:          "test",
		AllowedOrigins: []string{"https://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repository.CreateAPIKey(ctx, generated.CreateAPIKeyParams{
		BotID:          botB.ID,
		KeyHash:        "test-key-hash",
		KeyPrefix:      "sk_test",
		Label:          "duplicate",
		AllowedOrigins: []string{},
	}); err == nil {
		t.Fatal("duplicate API key hash should fail")
	}

	if err := repository.DeleteDocument(ctx, generated.DeleteDocumentParams{
		ID:    document.ID,
		BotID: botA.ID,
	}); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := database.Pool().QueryRow(ctx,
		"SELECT COUNT(*) FROM chunks WHERE document_id = $1", document.ID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("document deletion left %d chunks", remaining)
	}
}

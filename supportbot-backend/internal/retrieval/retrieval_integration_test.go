package retrieval_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/retrieval"
	"github.com/nimbalkar/supportbot/internal/store"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
	pgvector "github.com/pgvector/pgvector-go"
)

type integrationEmbedding struct {
	vector []float32
}

func (p integrationEmbedding) Embed(context.Context, string) ([]float32, error) {
	return p.vector, nil
}

func TestRetrievalPostgreSQLIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL/pgvector retrieval integration tests")
	}
	ctx := context.Background()
	database, err := store.OpenDatabase(ctx, store.DatabaseConfig{URL: databaseURL, MaxConns: 5, MinConns: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	repository := store.NewRepository(database)

	tenant, err := repository.CreateTenant(ctx, "Retrieval Test Tenant")
	if err != nil {
		t.Fatal(err)
	}
	botA, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Bot A"})
	if err != nil {
		t.Fatal(err)
	}
	botB, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Bot B"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = repository.CreateBotConfig(ctx, generated.CreateBotConfigParams{
		BotID:               botA.ID,
		SimilarityThreshold: 0.55,
		CompanyName:         "A",
		Language:            "en",
	})
	if err != nil {
		t.Fatal(err)
	}

	queryVector := make([]float32, 768)
	queryVector[0] = 1

	createReadyDocument := func(botID pgtype.UUID, filename string) generated.Document {
		document, createErr := repository.CreateDocument(ctx, generated.CreateDocumentParams{
			BotID:    botID,
			Filename: filename,
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		document, createErr = repository.UpdateDocumentStatus(ctx, generated.UpdateDocumentStatusParams{
			ID:     document.ID,
			BotID:  botID,
			Status: "ready",
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		return document
	}

	readyA := createReadyDocument(botA.ID, "bot-a.pdf")
	for i := 0; i < 5; i++ {
		values := make([]float32, 768)
		values[0] = 1
		values[1] = float32(i) * -0.1
		_, err = repository.CreateChunk(ctx, generated.CreateChunkParams{
			DocumentID: readyA.ID,
			BotID:      botA.ID,
			Content:    "bot A ready chunk",
			Embedding:  pgvector.NewVector(values),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	pendingA, err := repository.CreateDocument(ctx, generated.CreateDocumentParams{BotID: botA.ID, Filename: "pending.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repository.CreateChunk(ctx, generated.CreateChunkParams{
		DocumentID: pendingA.ID,
		BotID:      botA.ID,
		Content:    "must not be retrieved",
		Embedding:  pgvector.NewVector(queryVector),
	})
	if err != nil {
		t.Fatal(err)
	}

	readyB := createReadyDocument(botB.ID, "bot-b.pdf")
	valuesB := make([]float32, 768)
	valuesB[1] = 1
	_, err = repository.CreateChunk(ctx, generated.CreateChunkParams{
		DocumentID: readyB.ID,
		BotID:      botB.ID,
		Content:    "bot B chunk",
		Embedding:  pgvector.NewVector(valuesB),
	})
	if err != nil {
		t.Fatal(err)
	}

	service := retrieval.NewService(integrationEmbedding{vector: queryVector}, repository, 768)
	result, err := service.Retrieve(ctx, uuid.UUID(botA.ID.Bytes).String(), "test query")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Chunks) != 4 {
		t.Fatalf("got %d bot A chunks, want 4", len(result.Chunks))
	}
	for _, chunk := range result.Chunks {
		if chunk.Filename != "bot-a.pdf" || chunk.Content == "must not be retrieved" {
			t.Fatalf("cross-bot or pending chunk leaked: %+v", chunk)
		}
	}
	for i := 1; i < len(result.Chunks); i++ {
		if result.Chunks[i].CosineSimilarity > result.Chunks[i-1].CosineSimilarity {
			t.Fatalf("results are not ordered by relevance: %+v", result.Chunks)
		}
	}
	if !result.PassedThreshold {
		t.Fatalf("expected retrieval to pass threshold: %+v", result)
	}
}

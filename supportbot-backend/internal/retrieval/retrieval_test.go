package retrieval

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	pgvector "github.com/pgvector/pgvector-go"
)

type mockEmbeddingProvider struct {
	embedding []float32
	err       error
}

func (m mockEmbeddingProvider) Embed(context.Context, string) ([]float32, error) {
	return m.embedding, m.err
}

type mockStorage struct {
	exists       bool
	threshold    float64
	rows         []ChunkSearchResult
	searchErr    error
	thresholdErr error
	botID        pgtype.UUID
}

func (m *mockStorage) BotExists(_ context.Context, botID pgtype.UUID) (bool, error) {
	m.botID = botID
	return m.exists, nil
}

func (m *mockStorage) SimilarityThreshold(context.Context, pgtype.UUID) (float64, error) {
	if m.thresholdErr != nil {
		return 0, m.thresholdErr
	}
	return m.threshold, nil
}

func (m *mockStorage) SearchChunks(context.Context, pgtype.UUID, pgvector.Vector, int32) ([]ChunkSearchResult, error) {
	return m.rows, m.searchErr
}

func validEmbedding() []float32 {
	return make([]float32, DefaultEmbeddingDimensions)
}

func TestRetrievePassesThreshold(t *testing.T) {
	store := &mockStorage{
		exists:    true,
		threshold: 0.55,
		rows:      []ChunkSearchResult{{Content: "answer", CosineDistance: 0.2, CosineSimilarity: 0.8}},
	}
	service := NewService(mockEmbeddingProvider{embedding: validEmbedding()}, store, DefaultEmbeddingDimensions)

	result, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !result.PassedThreshold || len(result.Chunks) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.BestSimilarity != 0.8 {
		t.Fatalf("best similarity = %f, want 0.8", result.BestSimilarity)
	}
}

func TestRetrieveFailsThreshold(t *testing.T) {
	store := &mockStorage{
		exists:    true,
		threshold: 0.75,
		rows:      []ChunkSearchResult{{CosineDistance: 0.5}},
	}
	service := NewService(mockEmbeddingProvider{embedding: validEmbedding()}, store, DefaultEmbeddingDimensions)
	result, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if result.PassedThreshold {
		t.Fatalf("expected threshold failure: %+v", result)
	}
}

func TestRetrieveEmptyResults(t *testing.T) {
	store := &mockStorage{exists: true, threshold: 0.55}
	service := NewService(mockEmbeddingProvider{embedding: validEmbedding()}, store, DefaultEmbeddingDimensions)
	result, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if result.PassedThreshold || len(result.Chunks) != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestRetrieveRejectsWrongEmbeddingDimension(t *testing.T) {
	store := &mockStorage{exists: true, threshold: 0.55}
	service := NewService(mockEmbeddingProvider{embedding: make([]float32, 384)}, store, DefaultEmbeddingDimensions)
	_, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err == nil {
		t.Fatal("expected dimension mismatch")
	}
}

func TestRetrieveProviderFailure(t *testing.T) {
	store := &mockStorage{exists: true, threshold: 0.55}
	service := NewService(mockEmbeddingProvider{err: errors.New("provider unavailable")}, store, DefaultEmbeddingDimensions)
	_, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err == nil {
		t.Fatal("expected provider failure")
	}
}

func TestCosineSimilarity(t *testing.T) {
	if got := CosineSimilarity(0.25); got != 0.75 {
		t.Fatalf("cosine similarity = %f, want 0.75", got)
	}
}

func TestRetrieveRejectsUnknownBot(t *testing.T) {
	store := &mockStorage{exists: false}
	service := NewService(mockEmbeddingProvider{embedding: validEmbedding()}, store, DefaultEmbeddingDimensions)
	_, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err == nil {
		t.Fatal("expected unknown bot error")
	}
}

func TestRetrieveDropsChunksBelowThreshold(t *testing.T) {
	store := &mockStorage{
		exists:    true,
		threshold: 0.55,
		rows: []ChunkSearchResult{
			{Content: "strong", CosineDistance: 0.2},
			{Content: "weak", CosineDistance: 0.6},
		},
	}
	service := NewService(mockEmbeddingProvider{embedding: validEmbedding()}, store, DefaultEmbeddingDimensions)
	result, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !result.PassedThreshold || len(result.Chunks) != 1 || result.Chunks[0].Content != "strong" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

type recordingEmbedder struct{ got string }

func (r *recordingEmbedder) Embed(_ context.Context, input string) ([]float32, error) {
	r.got = input
	return validEmbedding(), nil
}

func TestRetrieveAppliesQueryPrefix(t *testing.T) {
	embedder := &recordingEmbedder{}
	service := NewService(embedder, &mockStorage{exists: true, threshold: 0.55}, DefaultEmbeddingDimensions)
	service.SetQueryPrefix("search_query: ")
	if _, err := service.Retrieve(context.Background(), "00000000-0000-0000-0000-000000000001", "refunds"); err != nil {
		t.Fatal(err)
	}
	if embedder.got != "search_query: refunds" {
		t.Fatalf("embedded %q", embedder.got)
	}
}

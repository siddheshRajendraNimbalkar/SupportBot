package retrieval

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	pgvector "github.com/pgvector/pgvector-go"
)

const (
	DefaultEmbeddingDimensions = 768
	DefaultTopK                = 4
	DefaultSimilarityThreshold = 0.55
)

type EmbeddingProvider interface {
	Embed(ctx context.Context, input string) ([]float32, error)
}

type RetrievedChunk struct {
	ChunkID          string
	DocumentID       string
	Filename         string
	Content          string
	PageNo           *int32
	CosineDistance   float64
	CosineSimilarity float64
}

type RetrievalResult struct {
	Chunks          []RetrievedChunk
	BestSimilarity  float64
	Threshold       float64
	PassedThreshold bool
}

type ChunkSearchResult struct {
	ChunkID          pgtype.UUID
	DocumentID       pgtype.UUID
	Filename         string
	Content          string
	PageNo           *int32
	CosineDistance   float64
	CosineSimilarity float64
}

type Storage interface {
	BotExists(ctx context.Context, botID pgtype.UUID) (bool, error)
	SimilarityThreshold(ctx context.Context, botID pgtype.UUID) (float64, error)
	SearchChunks(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, limit int32) ([]ChunkSearchResult, error)
}

type Service struct {
	embeddings EmbeddingProvider
	storage    Storage
	dimensions int
	topK       int
	// queryPrefix is prepended to the query before embedding (see llm.EmbedPrefixes).
	queryPrefix string
}

func NewService(embeddings EmbeddingProvider, storage Storage, dimensions int) *Service {
	if dimensions <= 0 {
		dimensions = DefaultEmbeddingDimensions
	}
	return &Service{
		embeddings: embeddings,
		storage:    storage,
		dimensions: dimensions,
		topK:       DefaultTopK,
	}
}

func (s *Service) SetTopK(topK int) error {
	if topK < 1 {
		return fmt.Errorf("top-k must be greater than zero")
	}
	s.topK = topK
	return nil
}

// SetQueryPrefix sets the task prefix prepended to queries before embedding.
func (s *Service) SetQueryPrefix(prefix string) { s.queryPrefix = prefix }

func CosineSimilarity(distance float64) float64 {
	similarity := 1 - distance
	if similarity < -1 {
		return -1
	}
	if similarity > 1 {
		return 1
	}
	return similarity
}

func (s *Service) Retrieve(ctx context.Context, botIDText, query string) (RetrievalResult, error) {
	if strings.TrimSpace(query) == "" {
		return RetrievalResult{}, fmt.Errorf("query cannot be empty")
	}
	if s.embeddings == nil {
		return RetrievalResult{}, fmt.Errorf("embedding provider is not configured")
	}
	if s.storage == nil {
		return RetrievalResult{}, fmt.Errorf("retrieval storage is not configured")
	}

	parsedBotID, err := uuid.Parse(botIDText)
	if err != nil {
		return RetrievalResult{}, fmt.Errorf("invalid bot ID")
	}
	botID := pgtype.UUID{Bytes: [16]byte(parsedBotID), Valid: true}
	exists, err := s.storage.BotExists(ctx, botID)
	if err != nil {
		return RetrievalResult{}, fmt.Errorf("validate bot: %w", err)
	}
	if !exists {
		return RetrievalResult{}, fmt.Errorf("bot not found")
	}

	threshold, err := s.storage.SimilarityThreshold(ctx, botID)
	if err != nil {
		return RetrievalResult{}, fmt.Errorf("load bot similarity threshold: %w", err)
	}

	embedding, err := s.embeddings.Embed(ctx, s.queryPrefix+query)
	if err != nil {
		return RetrievalResult{}, fmt.Errorf("generate query embedding: %w", err)
	}
	if len(embedding) != s.dimensions {
		return RetrievalResult{}, fmt.Errorf("query embedding dimension mismatch: got %d, want %d", len(embedding), s.dimensions)
	}

	rows, err := s.storage.SearchChunks(ctx, botID, pgvector.NewVector(embedding), int32(s.topK))
	if err != nil {
		return RetrievalResult{}, fmt.Errorf("search bot document chunks: %w", err)
	}

	result := RetrievalResult{
		Chunks:    make([]RetrievedChunk, 0, len(rows)),
		Threshold: threshold,
	}
	for _, row := range rows {
		result.Chunks = append(result.Chunks, RetrievedChunk{
			ChunkID:          uuidText(row.ChunkID),
			DocumentID:       uuidText(row.DocumentID),
			Filename:         row.Filename,
			Content:          row.Content,
			PageNo:           row.PageNo,
			CosineDistance:   row.CosineDistance,
			CosineSimilarity: CosineSimilarity(row.CosineDistance),
		})
	}
	if len(result.Chunks) == 0 {
		result.PassedThreshold = false
		return result, nil
	}
	result.BestSimilarity = result.Chunks[0].CosineSimilarity
	result.PassedThreshold = result.BestSimilarity >= threshold
	if result.PassedThreshold {
		// Only hand the model chunks that are themselves relevant. Without
		// this, a strong top hit drags weak neighbours into the prompt, which
		// distracts small models and adds unrelated sources to the reply.
		kept := result.Chunks[:0]
		for _, chunk := range result.Chunks {
			if chunk.CosineSimilarity >= threshold {
				kept = append(kept, chunk)
			}
		}
		result.Chunks = kept
	}
	return result, nil
}

func uuidText(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

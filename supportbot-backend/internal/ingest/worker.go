package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/llm"
	"github.com/nimbalkar/supportbot/internal/store"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
	pgvector "github.com/pgvector/pgvector-go"
)

type Worker struct {
	repository      *store.Repository
	provider        llm.Provider
	pollInterval    time.Duration
	embedDimensions int
	documentPrefix  string
}

func NewWorker(repository *store.Repository, provider llm.Provider, embedDimensions int) *Worker {
	if embedDimensions <= 0 {
		embedDimensions = 768
	}
	return &Worker{
		repository:      repository,
		provider:        provider,
		pollInterval:    2 * time.Second,
		embedDimensions: embedDimensions,
	}
}

// SetDocumentPrefix sets the task prefix prepended to chunks before embedding
// (see llm.EmbedPrefixes). Stored chunk text is not changed.
func (w *Worker) SetDocumentPrefix(prefix string) { w.documentPrefix = prefix }

func (w *Worker) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		documents, err := w.repository.ClaimPendingDocuments(ctx, 10)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(w.pollInterval):
				continue
			}
		}
		for _, document := range documents {
			if err := w.Process(ctx, document); err != nil {
				errorText := "Document processing failed"
				_, _ = w.repository.MarkDocumentFailed(ctx, generated.MarkDocumentFailedParams{
					ID:    document.ID,
					BotID: document.BotID,
					Error: &errorText,
				})
			}
		}
		if len(documents) == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(w.pollInterval):
			}
		}
	}
}

func (w *Worker) Process(ctx context.Context, document generated.ClaimPendingDocumentsRow) error {
	if document.StoragePath == nil || strings.TrimSpace(*document.StoragePath) == "" {
		return fmt.Errorf("document storage path is missing")
	}
	pages, err := ExtractText(*document.StoragePath, document.Filename)
	if err != nil {
		return err
	}
	chunks := ChunkPages(pages, DefaultChunkSize)
	if len(chunks) == 0 {
		return fmt.Errorf("document produced no chunks")
	}
	createChunks := make([]generated.CreateChunkParams, 0, len(chunks))
	for _, chunk := range chunks {
		embedding, err := w.provider.Embed(ctx, w.documentPrefix+chunk.Content)
		if err != nil {
			return fmt.Errorf("embed document chunk")
		}
		if len(embedding) != w.embedDimensions {
			return fmt.Errorf("embedding dimension mismatch")
		}
		createChunks = append(createChunks, generated.CreateChunkParams{
			DocumentID: document.ID,
			BotID:      document.BotID,
			Content:    chunk.Content,
			PageNo:     chunk.PageNo,
			Embedding:  pgvector.NewVector(embedding),
		})
	}
	if err := w.repository.ReplaceDocumentChunks(ctx, document.ID, document.BotID, createChunks); err != nil {
		return err
	}
	// The bot's knowledge base just changed, so answers cached from the old
	// content may be wrong. A failed purge is not fatal: entries still expire
	// by TTL, and failing here would needlessly mark a good document as failed.
	if err := w.repository.PurgeQueryCache(ctx, document.BotID); err != nil {
		slog.Warn("ingest: purge query cache after document change", "err", err)
	}
	if _, err := w.repository.MarkDocumentReady(ctx, generated.MarkDocumentReadyParams{
		ID:    document.ID,
		BotID: document.BotID,
	}); err != nil {
		return err
	}
	if err := w.repository.MarkBotReady(ctx, document.BotID); err != nil {
		return err
	}
	return nil
}

func StorageDirectory() (string, error) {
	directory := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
	if directory == "" {
		directory = "./uploads"
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", fmt.Errorf("create upload directory")
	}
	return directory, nil
}

var _ pgtype.UUID

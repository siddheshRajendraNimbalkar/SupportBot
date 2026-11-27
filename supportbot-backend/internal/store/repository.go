package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/retrieval"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
	pgvector "github.com/pgvector/pgvector-go"
)

type Repository struct {
	queries  *generated.Queries
	database *Database
}

func NewRepository(database *Database) *Repository {
	return &Repository{queries: generated.New(database.Pool()), database: database}
}

func (r *Repository) CreateTenant(ctx context.Context, name string) (generated.Tenant, error) {
	result, err := r.queries.CreateTenant(ctx, name)
	if err != nil {
		return generated.Tenant{}, fmt.Errorf("create tenant: %w", err)
	}
	return result, nil
}

func (r *Repository) CreateTenantWithInitialUser(ctx context.Context, tenantName, username, passwordHash string) (generated.Tenant, generated.User, error) {
	tx, err := r.database.Pool().Begin(ctx)
	if err != nil {
		return generated.Tenant{}, generated.User{}, fmt.Errorf("begin signup transaction")
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	tenant, err := q.CreateTenant(ctx, tenantName)
	if err != nil {
		return generated.Tenant{}, generated.User{}, fmt.Errorf("create tenant")
	}
	user, err := q.CreateUser(ctx, generated.CreateUserParams{
		TenantID:     tenant.ID,
		Username:     username,
		PasswordHash: passwordHash,
		Status:       "active",
	})
	if err != nil {
		return generated.Tenant{}, generated.User{}, fmt.Errorf("create initial user")
	}
	if err := tx.Commit(ctx); err != nil {
		return generated.Tenant{}, generated.User{}, fmt.Errorf("commit signup")
	}
	return tenant, user, nil
}

func (r *Repository) GetTenant(ctx context.Context, id pgtype.UUID) (generated.Tenant, error) {
	result, err := r.queries.GetTenant(ctx, id)
	if err != nil {
		return generated.Tenant{}, fmt.Errorf("get tenant: %w", err)
	}
	return result, nil
}

func (r *Repository) ListTenants(ctx context.Context, limit, offset int32) ([]generated.Tenant, error) {
	result, err := r.queries.ListTenants(ctx, generated.ListTenantsParams{Limit: limit, Offset: offset})
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	return result, nil
}

func (r *Repository) CreateBot(ctx context.Context, arg generated.CreateBotParams) (generated.Bot, error) {
	result, err := r.queries.CreateBot(ctx, arg)
	if err != nil {
		return generated.Bot{}, fmt.Errorf("create bot: %w", err)
	}
	return generated.Bot{ID: result.ID, TenantID: result.TenantID, Name: result.Name, Description: result.Description, Status: result.Status, CreatedAt: result.CreatedAt}, nil
}

func (r *Repository) CreateBotWithDefaultConfig(
	ctx context.Context,
	botArg generated.CreateBotParams,
	configArg generated.CreateBotConfigParams,
) (generated.CreateBotRow, generated.CreateBotConfigRow, error) {
	tx, err := r.database.Pool().Begin(ctx)
	if err != nil {
		return generated.CreateBotRow{}, generated.CreateBotConfigRow{}, fmt.Errorf("begin bot creation: %w", err)
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	bot, err := q.CreateBot(ctx, botArg)
	if err != nil {
		return generated.CreateBotRow{}, generated.CreateBotConfigRow{}, fmt.Errorf("create bot: %w", err)
	}
	configArg.BotID = bot.ID
	config, err := q.CreateBotConfig(ctx, configArg)
	if err != nil {
		return generated.CreateBotRow{}, generated.CreateBotConfigRow{}, fmt.Errorf("create bot config: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return generated.CreateBotRow{}, generated.CreateBotConfigRow{}, fmt.Errorf("commit bot creation: %w", err)
	}
	return bot, config, nil
}

func (r *Repository) GetBot(ctx context.Context, id pgtype.UUID) (generated.Bot, error) {
	result, err := r.queries.GetBotByID(ctx, id)
	if err != nil {
		return generated.Bot{}, fmt.Errorf("get bot: %w", err)
	}
	return generated.Bot{ID: result.ID, TenantID: result.TenantID, Name: result.Name, Description: result.Description, Status: result.Status, CreatedAt: result.CreatedAt}, nil
}

func (r *Repository) ListBotsByTenant(ctx context.Context, tenantID pgtype.UUID, limit, offset int32) ([]generated.Bot, error) {
	result, err := r.queries.ListBotsByTenant(ctx, generated.ListBotsByTenantParams{
		TenantID: tenantID,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list bots by tenant: %w", err)
	}
	converted := make([]generated.Bot, 0, len(result))
	for _, row := range result {
		converted = append(converted, generated.Bot{ID: row.ID, TenantID: row.TenantID, Name: row.Name, Description: row.Description, Status: row.Status, CreatedAt: row.CreatedAt})
	}
	return converted, nil
}

func (r *Repository) GetBotForTenant(ctx context.Context, id, tenantID pgtype.UUID) (generated.GetBotRow, error) {
	result, err := r.queries.GetBot(ctx, generated.GetBotParams{ID: id, TenantID: tenantID})
	if err != nil {
		return generated.GetBotRow{}, fmt.Errorf("get tenant bot: %w", err)
	}
	return result, nil
}

func (r *Repository) UpdateBot(ctx context.Context, arg generated.UpdateBotParams) (generated.UpdateBotRow, error) {
	result, err := r.queries.UpdateBot(ctx, arg)
	if err != nil {
		return generated.UpdateBotRow{}, fmt.Errorf("update bot: %w", err)
	}
	return result, nil
}

func (r *Repository) DeleteBot(ctx context.Context, id, tenantID pgtype.UUID) error {
	if err := r.queries.DeleteBot(ctx, generated.DeleteBotParams{ID: id, TenantID: tenantID}); err != nil {
		return fmt.Errorf("delete bot: %w", err)
	}
	return nil
}

func (r *Repository) CreateBotConfig(ctx context.Context, arg generated.CreateBotConfigParams) (generated.BotConfig, error) {
	result, err := r.queries.CreateBotConfig(ctx, arg)
	if err != nil {
		return generated.BotConfig{}, fmt.Errorf("create bot config: %w", err)
	}
	return generated.BotConfig{
		BotID: result.BotID, BotName: result.BotName, CompanyName: result.CompanyName, Greeting: result.Greeting,
		Tone: result.Tone, StyleNotes: result.StyleNotes, ResponseRules: result.ResponseRules,
		OutOfScopeReply: result.OutOfScopeReply, EscalationContact: result.EscalationContact,
		Language: result.Language, SimilarityThreshold: result.SimilarityThreshold,
		Version: result.Version, UpdatedAt: result.UpdatedAt,
	}, nil
}

func (r *Repository) GetBotConfig(ctx context.Context, botID pgtype.UUID) (generated.BotConfig, error) {
	result, err := r.queries.GetBotConfig(ctx, botID)
	if err != nil {
		return generated.BotConfig{}, fmt.Errorf("get bot config: %w", err)
	}
	return generated.BotConfig{
		BotID: result.BotID, BotName: result.BotName, CompanyName: result.CompanyName, Greeting: result.Greeting,
		Tone: result.Tone, StyleNotes: result.StyleNotes, ResponseRules: result.ResponseRules,
		OutOfScopeReply: result.OutOfScopeReply, EscalationContact: result.EscalationContact,
		Language: result.Language, SimilarityThreshold: result.SimilarityThreshold,
		Version: result.Version, UpdatedAt: result.UpdatedAt,
	}, nil
}

func (r *Repository) UpdateBotConfig(ctx context.Context, arg generated.UpdateBotConfigParams) (generated.BotConfig, error) {
	result, err := r.queries.UpdateBotConfig(ctx, arg)
	if err != nil {
		return generated.BotConfig{}, fmt.Errorf("update bot config: %w", err)
	}
	return generated.BotConfig{
		BotID: result.BotID, BotName: result.BotName, CompanyName: result.CompanyName, Greeting: result.Greeting,
		Tone: result.Tone, StyleNotes: result.StyleNotes, ResponseRules: result.ResponseRules,
		OutOfScopeReply: result.OutOfScopeReply, EscalationContact: result.EscalationContact,
		Language: result.Language, SimilarityThreshold: result.SimilarityThreshold,
		Version: result.Version, UpdatedAt: result.UpdatedAt,
	}, nil
}

func (r *Repository) CreateDocument(ctx context.Context, arg generated.CreateDocumentParams) (generated.Document, error) {
	result, err := r.queries.CreateDocument(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("create document: %w", err)
	}
	return generated.Document{
		ID: result.ID, BotID: result.BotID, Filename: result.Filename,
		Status: result.Status, Error: result.Error, CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) SetDocumentStoragePath(ctx context.Context, arg generated.SetDocumentStoragePathParams) (generated.Document, error) {
	result, err := r.queries.SetDocumentStoragePath(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("set document storage path: %w", err)
	}
	return generated.Document{
		ID:        result.ID,
		BotID:     result.BotID,
		Filename:  result.Filename,
		Status:    result.Status,
		Error:     result.Error,
		CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) ClaimPendingDocuments(ctx context.Context, limit int32) ([]generated.ClaimPendingDocumentsRow, error) {
	rows, err := r.queries.ClaimPendingDocuments(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("claim pending documents: %w", err)
	}
	return rows, nil
}

func (r *Repository) MarkDocumentReady(ctx context.Context, arg generated.MarkDocumentReadyParams) (generated.Document, error) {
	result, err := r.queries.MarkDocumentReady(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("mark document ready: %w", err)
	}
	return generated.Document{
		ID:        result.ID,
		BotID:     result.BotID,
		Filename:  result.Filename,
		Status:    result.Status,
		Error:     result.Error,
		CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) MarkDocumentFailed(ctx context.Context, arg generated.MarkDocumentFailedParams) (generated.Document, error) {
	result, err := r.queries.MarkDocumentFailed(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("mark document failed: %w", err)
	}
	return generated.Document{
		ID:        result.ID,
		BotID:     result.BotID,
		Filename:  result.Filename,
		Status:    result.Status,
		Error:     result.Error,
		CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) MarkBotReady(ctx context.Context, botID pgtype.UUID) error {
	if err := r.queries.MarkBotReady(ctx, botID); err != nil {
		return fmt.Errorf("mark bot ready: %w", err)
	}
	return nil
}

func (r *Repository) ReplaceDocumentChunks(ctx context.Context, documentID, botID pgtype.UUID, chunks []generated.CreateChunkParams) error {
	tx, err := r.database.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin chunk transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	if err := q.DeleteChunksByDocument(ctx, generated.DeleteChunksByDocumentParams{
		DocumentID: documentID,
		BotID:      botID,
	}); err != nil {
		return fmt.Errorf("delete existing document chunks: %w", err)
	}
	for _, chunk := range chunks {
		if _, err := q.CreateChunk(ctx, chunk); err != nil {
			return fmt.Errorf("create document chunk: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit document chunks: %w", err)
	}
	return nil
}

func (r *Repository) GetDocument(ctx context.Context, arg generated.GetDocumentParams) (generated.Document, error) {
	result, err := r.queries.GetDocument(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("get document: %w", err)
	}
	return generated.Document{
		ID: result.ID, BotID: result.BotID, Filename: result.Filename,
		Status: result.Status, Error: result.Error, CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) ListDocumentsByBot(ctx context.Context, arg generated.ListDocumentsByBotParams) ([]generated.Document, error) {
	result, err := r.queries.ListDocumentsByBot(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list documents by bot: %w", err)
	}
	docs := make([]generated.Document, 0, len(result))
	for _, row := range result {
		docs = append(docs, generated.Document{
			ID: row.ID, BotID: row.BotID, Filename: row.Filename,
			Status: row.Status, Error: row.Error, CreatedAt: row.CreatedAt,
		})
	}
	return docs, nil
}

func (r *Repository) UpdateDocumentStatus(ctx context.Context, arg generated.UpdateDocumentStatusParams) (generated.Document, error) {
	result, err := r.queries.UpdateDocumentStatus(ctx, arg)
	if err != nil {
		return generated.Document{}, fmt.Errorf("update document status: %w", err)
	}
	return generated.Document{
		ID: result.ID, BotID: result.BotID, Filename: result.Filename,
		Status: result.Status, Error: result.Error, CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) DeleteDocument(ctx context.Context, arg generated.DeleteDocumentParams) error {
	tx, err := r.database.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin document deletion transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	if err := q.DeleteDocument(ctx, arg); err != nil {
		return fmt.Errorf("delete document: %w", err)
	}
	// Version bump makes in-flight cache writes from before the deletion
	// unreachable, even if they complete after this transaction commits.
	if _, err := tx.Exec(ctx, `UPDATE bot_configs SET version = version + 1, updated_at = NOW() WHERE bot_id = $1`, arg.BotID); err != nil {
		return fmt.Errorf("invalidate bot cache version after document deletion: %w", err)
	}
	if err := q.PurgeQueryCacheByBot(ctx, arg.BotID); err != nil {
		return fmt.Errorf("purge query cache after document deletion: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit document deletion: %w", err)
	}
	return nil
}

func (r *Repository) CreateChunk(ctx context.Context, arg generated.CreateChunkParams) (generated.Chunk, error) {
	result, err := r.queries.CreateChunk(ctx, arg)
	if err != nil {
		return generated.Chunk{}, fmt.Errorf("create chunk: %w", err)
	}
	return result, nil
}

func (r *Repository) CreateChunks(ctx context.Context, args []generated.CreateChunksParams) (int64, error) {
	result, err := r.queries.CreateChunks(ctx, args)
	if err != nil {
		return 0, fmt.Errorf("create chunks: %w", err)
	}
	return result, nil
}

func (r *Repository) SearchChunksByBot(ctx context.Context, arg generated.SearchChunksByBotParams) ([]generated.SearchChunksByBotRow, error) {
	result, err := r.queries.SearchChunksByBot(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("search chunks by bot: %w", err)
	}
	return result, nil
}

func (r *Repository) DeleteChunksByDocument(ctx context.Context, arg generated.DeleteChunksByDocumentParams) error {
	if err := r.queries.DeleteChunksByDocument(ctx, arg); err != nil {
		return fmt.Errorf("delete chunks by document: %w", err)
	}
	return nil
}

func (r *Repository) CreateAPIKey(ctx context.Context, arg generated.CreateAPIKeyParams) (generated.ApiKey, error) {
	result, err := r.queries.CreateAPIKey(ctx, arg)
	if err != nil {
		return generated.ApiKey{}, fmt.Errorf("create API key: %w", err)
	}
	return generated.ApiKey{
		ID: result.ID, BotID: result.BotID, KeyHash: result.KeyHash, KeyPrefix: result.KeyPrefix,
		Label: result.Label, AllowedOrigins: result.AllowedOrigins,
		CreatedAt: result.CreatedAt, RevokedAt: result.RevokedAt,
	}, nil
}

func (r *Repository) GetAPIKeyByHash(ctx context.Context, keyHash string) (generated.ApiKey, error) {
	result, err := r.queries.GetAPIKeyByHash(ctx, keyHash)
	if err != nil {
		return generated.ApiKey{}, fmt.Errorf("get API key by hash: %w", err)
	}
	return generated.ApiKey{
		ID: result.ID, BotID: result.BotID, KeyHash: result.KeyHash, KeyPrefix: result.KeyPrefix,
		Label: result.Label, AllowedOrigins: result.AllowedOrigins,
		CreatedAt: result.CreatedAt, RevokedAt: result.RevokedAt,
	}, nil
}

func (r *Repository) ListAPIKeysByBot(ctx context.Context, botID pgtype.UUID) ([]generated.ApiKey, error) {
	result, err := r.queries.ListAPIKeysByBot(ctx, botID)
	if err != nil {
		return nil, fmt.Errorf("list API keys by bot: %w", err)
	}
	converted := make([]generated.ApiKey, 0, len(result))
	for _, row := range result {
		converted = append(converted, generated.ApiKey{
			ID: row.ID, BotID: row.BotID, KeyHash: row.KeyHash, KeyPrefix: row.KeyPrefix,
			Label: row.Label, AllowedOrigins: row.AllowedOrigins,
			CreatedAt: row.CreatedAt, RevokedAt: row.RevokedAt,
		})
	}
	return converted, nil
}

func (r *Repository) RevokeAPIKey(ctx context.Context, arg generated.RevokeAPIKeyParams) (generated.ApiKey, error) {
	result, err := r.queries.RevokeAPIKey(ctx, arg)
	if err != nil {
		return generated.ApiKey{}, fmt.Errorf("revoke API key: %w", err)
	}
	return generated.ApiKey{
		ID: result.ID, BotID: result.BotID, KeyHash: result.KeyHash, KeyPrefix: result.KeyPrefix,
		Label: result.Label, AllowedOrigins: result.AllowedOrigins,
		CreatedAt: result.CreatedAt, RevokedAt: result.RevokedAt,
	}, nil
}

func (r *Repository) CreateConversation(ctx context.Context, arg generated.CreateConversationParams) (generated.Conversation, error) {
	result, err := r.queries.CreateConversation(ctx, arg)
	if err != nil {
		return generated.Conversation{}, fmt.Errorf("create conversation: %w", err)
	}
	return result, nil
}

func (r *Repository) GetConversation(ctx context.Context, arg generated.GetConversationParams) (generated.Conversation, error) {
	result, err := r.queries.GetConversation(ctx, arg)
	if err != nil {
		return generated.Conversation{}, fmt.Errorf("get conversation: %w", err)
	}
	return result, nil
}

func (r *Repository) CreateMessage(ctx context.Context, arg generated.CreateMessageParams) (generated.Message, error) {
	result, err := r.queries.CreateMessage(ctx, arg)
	if err != nil {
		return generated.Message{}, fmt.Errorf("create message: %w", err)
	}
	return generated.Message{
		ID: result.ID, ConversationID: result.ConversationID, Role: result.Role,
		Content: result.Content, ReplyType: result.ReplyType, TopScore: result.TopScore,
		Sources: result.Sources, ConfigVersion: result.ConfigVersion,
		CreatedAt: result.CreatedAt,
	}, nil
}

func (r *Repository) CreateIdempotentMessage(ctx context.Context, arg generated.CreateIdempotentMessageParams) error {
	if err := r.queries.CreateIdempotentMessage(ctx, arg); err != nil {
		return fmt.Errorf("create idempotent message: %w", err)
	}
	return nil
}

func (r *Repository) GetUserByUsername(ctx context.Context, username string) (generated.User, error) {
	result, err := r.queries.GetUserByUsername(ctx, username)
	if err != nil {
		return generated.User{}, fmt.Errorf("get user by username: %w", err)
	}
	return result, nil
}

func (r *Repository) GetUserByID(ctx context.Context, id pgtype.UUID) (generated.User, error) {
	result, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		return generated.User{}, fmt.Errorf("get user by ID: %w", err)
	}
	return result, nil
}

func (r *Repository) CreateUser(ctx context.Context, arg generated.CreateUserParams) (generated.User, error) {
	result, err := r.queries.CreateUser(ctx, arg)
	if err != nil {
		return generated.User{}, fmt.Errorf("create user: %w", err)
	}
	return result, nil
}

func (r *Repository) RevokeToken(ctx context.Context, arg generated.RevokeTokenParams) error {
	if err := r.queries.RevokeToken(ctx, arg); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	return nil
}

func (r *Repository) IsTokenRevoked(ctx context.Context, jti string) (bool, error) {
	revoked, err := r.queries.IsTokenRevoked(ctx, jti)
	if err != nil {
		return false, fmt.Errorf("check revoked token: %w", err)
	}
	return revoked, nil
}

func (r *Repository) ListMessages(ctx context.Context, arg generated.ListMessagesParams) ([]generated.Message, error) {
	result, err := r.queries.ListMessages(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	messages := make([]generated.Message, 0, len(result))
	for _, row := range result {
		messages = append(messages, generated.Message{
			ID: row.ID, ConversationID: row.ConversationID, Role: row.Role,
			Content: row.Content, ReplyType: row.ReplyType, TopScore: row.TopScore,
			Sources: row.Sources, ConfigVersion: row.ConfigVersion, CreatedAt: row.CreatedAt,
		})
	}
	return messages, nil
}

func (r *Repository) ListConversationsByBot(ctx context.Context, arg generated.ListConversationsByBotParams) ([]generated.Conversation, error) {
	result, err := r.queries.ListConversationsByBot(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list conversations by bot: %w", err)
	}
	return result, nil
}

type ConversationPreview struct {
	ID        pgtype.UUID
	SessionID string
	CreatedAt pgtype.Timestamptz
	Preview   string
}

func (r *Repository) SearchConversationsByBot(ctx context.Context, botID pgtype.UUID, search string, limit, offset int32) ([]ConversationPreview, int64, error) {
	rows, err := r.database.Pool().Query(ctx, `
		SELECT c.id, c.external_session_id, c.created_at,
		       COALESCE((SELECT m.content FROM messages m
		                 WHERE m.conversation_id = c.id AND m.role = 'user'
		                 ORDER BY m.created_at, m.id LIMIT 1), ''),
	       COUNT(*) OVER ()
		FROM conversations c
		WHERE c.bot_id = $1
		  AND ($2 = '' OR c.external_session_id ILIKE '%' || $2 || '%'
		       OR EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id
		                  AND m.role = 'user' AND m.content ILIKE '%' || $2 || '%'))
		ORDER BY c.created_at DESC
		LIMIT $3 OFFSET $4`, botID, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("search conversations: %w", err)
	}
	defer rows.Close()
	items := make([]ConversationPreview, 0)
	var total int64
	for rows.Next() {
		var item ConversationPreview
		if err := rows.Scan(&item.ID, &item.SessionID, &item.CreatedAt, &item.Preview, &total); err != nil {
			return nil, 0, fmt.Errorf("scan conversation preview: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read conversation previews: %w", err)
	}
	return items, total, nil
}

type BotReplyStats struct {
	Answered            int64
	Cached              int64
	Fallback            int64
	Greetings           int64
	UnansweredQuestions []byte
}

func (r *Repository) GetBotReplyStats(ctx context.Context, botID pgtype.UUID) (BotReplyStats, error) {
	var stats BotReplyStats
	err := r.database.Pool().QueryRow(ctx, `
		WITH ordered AS (
			SELECT m.conversation_id, m.role, m.reply_type, m.content, m.created_at, c.external_session_id,
			       LAG(m.role) OVER (PARTITION BY m.conversation_id ORDER BY m.created_at, m.id) AS previous_role,
			       LAG(m.content) OVER (PARTITION BY m.conversation_id ORDER BY m.created_at, m.id) AS previous_content
			FROM messages m JOIN conversations c ON c.id = m.conversation_id
			WHERE c.bot_id = $1
		)
		SELECT
			COUNT(*) FILTER (WHERE role = 'assistant' AND reply_type = 'answer'),
			COUNT(*) FILTER (WHERE role = 'assistant' AND reply_type = 'cached'),
			COUNT(*) FILTER (WHERE role = 'assistant' AND reply_type = 'fallback'),
			COUNT(*) FILTER (WHERE role = 'assistant' AND reply_type IN ('greeting', 'smalltalk')),
			COALESCE((SELECT jsonb_agg(jsonb_build_object(
				'question', question, 'session_id', session_id, 'conversation_id', conversation_id, 'created_at', created_at
			) ORDER BY created_at DESC) FROM (
				SELECT previous_content AS question, external_session_id AS session_id, conversation_id, created_at
				FROM ordered
				WHERE role = 'assistant' AND reply_type = 'fallback' AND previous_role = 'user'
				ORDER BY created_at DESC LIMIT 20
			) unanswered), '[]'::jsonb)
		FROM ordered`, botID).Scan(&stats.Answered, &stats.Cached, &stats.Fallback, &stats.Greetings, &stats.UnansweredQuestions)
	if err != nil {
		return BotReplyStats{}, fmt.Errorf("get bot reply stats: %w", err)
	}
	return stats, nil
}

type DashboardOverview struct {
	Bots                []byte
	Documents           int64
	ProcessingDocuments int64
	APIKeys             int64
	Conversations       []byte
}

func (r *Repository) GetDashboardOverview(ctx context.Context, tenantID pgtype.UUID) (DashboardOverview, error) {
	var overview DashboardOverview
	err := r.database.Pool().QueryRow(ctx, `
		WITH tenant_bots AS (
			SELECT id, name, description, status, created_at FROM bots WHERE tenant_id = $1
		), recent AS (
			SELECT c.id, c.external_session_id, c.created_at, b.id AS bot_id, b.name AS bot_name
			FROM conversations c JOIN tenant_bots b ON b.id = c.bot_id
			ORDER BY c.created_at DESC LIMIT 5
		)
		SELECT
			COALESCE((SELECT jsonb_agg(jsonb_build_object(
				'id', id::text, 'name', name, 'description', description, 'status', status, 'created_at', created_at
			) ORDER BY created_at DESC) FROM tenant_bots), '[]'::jsonb),
			(SELECT COUNT(*) FROM documents d JOIN tenant_bots b ON b.id = d.bot_id),
			(SELECT COUNT(*) FROM documents d JOIN tenant_bots b ON b.id = d.bot_id WHERE d.status IN ('pending', 'processing')),
			(SELECT COUNT(*) FROM api_keys k JOIN tenant_bots b ON b.id = k.bot_id),
			COALESCE((SELECT jsonb_agg(jsonb_build_object(
				'id', id::text, 'session_id', external_session_id, 'created_at', created_at,
				'bot_id', bot_id::text, 'bot_name', bot_name
			) ORDER BY created_at DESC) FROM recent), '[]'::jsonb)`, tenantID).
		Scan(&overview.Bots, &overview.Documents, &overview.ProcessingDocuments, &overview.APIKeys, &overview.Conversations)
	if err != nil {
		return DashboardOverview{}, fmt.Errorf("get dashboard overview: %w", err)
	}
	return overview, nil
}

func (r *Repository) ClearQueryCache(ctx context.Context, botID pgtype.UUID) error {
	tx, err := r.database.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cache clear transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE bot_configs SET version = version + 1, updated_at = NOW() WHERE bot_id = $1`, botID); err != nil {
		return fmt.Errorf("invalidate bot cache version: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM query_cache WHERE bot_id = $1`, botID); err != nil {
		return fmt.Errorf("clear query cache: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit cache clear: %w", err)
	}
	return nil
}

func (r *Repository) BotExists(ctx context.Context, botID pgtype.UUID) (bool, error) {
	_, err := r.queries.GetBotByID(ctx, botID)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return false, fmt.Errorf("check bot existence: %w", err)
}

func (r *Repository) SimilarityThreshold(ctx context.Context, botID pgtype.UUID) (float64, error) {
	config, err := r.queries.GetBotConfig(ctx, botID)
	if err == nil {
		return config.SimilarityThreshold, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return retrieval.DefaultSimilarityThreshold, nil
	}
	return 0, fmt.Errorf("get bot similarity threshold: %w", err)
}

func (r *Repository) SearchChunks(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, limit int32) ([]retrieval.ChunkSearchResult, error) {
	rows, err := r.queries.SearchChunksByBot(ctx, generated.SearchChunksByBotParams{
		Embedding:   embedding,
		BotID:       botID,
		ResultLimit: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("search bot chunks: %w", err)
	}
	results := make([]retrieval.ChunkSearchResult, 0, len(rows))
	for _, row := range rows {
		results = append(results, retrieval.ChunkSearchResult{
			ChunkID:          row.ChunkID,
			DocumentID:       row.DocumentID,
			Filename:         row.Filename,
			Content:          row.Content,
			PageNo:           row.PageNo,
			CosineDistance:   row.CosineDistance,
			CosineSimilarity: row.CosineSimilarity,
		})
	}
	return results, nil
}

func (r *Repository) GetConversationBySession(ctx context.Context, botID pgtype.UUID, sessionID string) (generated.Conversation, error) {
	result, err := r.queries.GetConversationBySession(ctx, generated.GetConversationBySessionParams{
		BotID:             botID,
		ExternalSessionID: sessionID,
	})
	if err != nil {
		return generated.Conversation{}, fmt.Errorf("get conversation by session: %w", err)
	}
	return result, nil
}

func (r *Repository) EnsureConversation(ctx context.Context, botID pgtype.UUID, sessionID string) (generated.Conversation, error) {
	result, err := r.queries.CreateConversation(ctx, generated.CreateConversationParams{
		BotID:             botID,
		ExternalSessionID: sessionID,
	})
	if err != nil {
		return generated.Conversation{}, fmt.Errorf("ensure conversation: %w", err)
	}
	return result, nil
}

func (r *Repository) InsertQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, reply string, sources []byte, configVersion int32) error {
	if err := r.queries.InsertQueryCache(ctx, botID, embedding, reply, sources, configVersion); err != nil {
		return fmt.Errorf("insert query cache: %w", err)
	}
	return nil
}

// SearchQueryCache returns the closest cached answer for the bot that was
// generated under configVersion and is no older than notBefore. pgx.ErrNoRows
// (wrapped) means there is no such entry.
func (r *Repository) SearchQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, configVersion int32, notBefore time.Time) (string, []byte, float64, error) {
	row, err := r.queries.SearchQueryCache(ctx, botID, embedding, configVersion, notBefore)
	if err != nil {
		return "", nil, 0, fmt.Errorf("search query cache: %w", err)
	}
	return row.Reply, row.Sources, row.Similarity, nil
}

// PruneQueryCache removes a bot's entries that can no longer be served: those
// from another config version or older than notBefore.
func (r *Repository) PruneQueryCache(ctx context.Context, botID pgtype.UUID, configVersion int32, notBefore time.Time) error {
	if err := r.queries.PruneQueryCache(ctx, botID, configVersion, notBefore); err != nil {
		return fmt.Errorf("prune query cache: %w", err)
	}
	return nil
}

// PurgeQueryCache removes every cached answer for a bot. Call it whenever the
// bot's knowledge base changes (document ready or deleted).
func (r *Repository) PurgeQueryCache(ctx context.Context, botID pgtype.UUID) error {
	if err := r.queries.PurgeQueryCacheByBot(ctx, botID); err != nil {
		return fmt.Errorf("purge query cache: %w", err)
	}
	return nil
}

func (r *Repository) ListRecentMessages(ctx context.Context, conversationID pgtype.UUID, limit int32) ([]generated.Message, error) {
	result, err := r.queries.ListRecentMessages(ctx, generated.ListRecentMessagesParams{
		ConversationID: conversationID,
		Limit:          limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list recent messages: %w", err)
	}
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	messages := make([]generated.Message, 0, len(result))
	for _, row := range result {
		messages = append(messages, generated.Message{
			ID: row.ID, ConversationID: row.ConversationID, Role: row.Role,
			Content: row.Content, ReplyType: row.ReplyType, TopScore: row.TopScore,
			Sources: row.Sources, ConfigVersion: row.ConfigVersion, CreatedAt: row.CreatedAt,
		})
	}
	return messages, nil
}

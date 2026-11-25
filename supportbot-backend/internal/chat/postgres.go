package chat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/store"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

var ErrBotNotFound = errors.New("bot not found")
var ErrBotConfigMissing = errors.New("bot configuration missing")

type PostgresBotStore struct {
	repository *store.Repository
}

func NewPostgresBotStore(repository *store.Repository) *PostgresBotStore {
	return &PostgresBotStore{repository: repository}
}

func (s *PostgresBotStore) LoadBot(ctx context.Context, botID string) (BotDetails, error) {
	parsed, err := uuid.Parse(botID)
	if err != nil {
		return BotDetails{}, fmt.Errorf("invalid bot ID")
	}
	id := pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}
	bot, err := s.repository.GetBot(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BotDetails{}, ErrBotNotFound
		}
		return BotDetails{}, fmt.Errorf("get bot: %w", err)
	}
	config, err := s.repository.GetBotConfig(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BotDetails{}, ErrBotConfigMissing
		}
		return BotDetails{}, fmt.Errorf("get bot configuration: %w", err)
	}
	return BotDetails{
		ID:                  botID,
		Name:                bot.Name,
		CompanyName:         config.CompanyName,
		Greeting:            config.Greeting,
		Tone:                config.Tone,
		StyleNotes:          config.StyleNotes,
		ResponseRules:       config.ResponseRules,
		OutOfScopeReply:     config.OutOfScopeReply,
		Language:            config.Language,
		SimilarityThreshold: config.SimilarityThreshold,
		ConfigVersion:       config.Version,
	}, nil
}

type PostgresHistoryStore struct {
	repository *store.Repository
}

func NewPostgresHistoryStore(repository *store.Repository) *PostgresHistoryStore {
	return &PostgresHistoryStore{repository: repository}
}

func (s *PostgresHistoryStore) conversation(ctx context.Context, botID, sessionID string) (generated.Conversation, error) {
	parsed, err := uuid.Parse(botID)
	if err != nil {
		return generated.Conversation{}, fmt.Errorf("invalid bot ID")
	}
	id := pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}
	return s.repository.GetConversationBySession(ctx, id, sessionID)
}

func (s *PostgresHistoryStore) Load(ctx context.Context, botID, sessionID string) ([]Message, error) {
	conversation, err := s.conversation(ctx, botID, sessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []Message{}, nil
		}
		return nil, fmt.Errorf("load conversation: %w", err)
	}
	rows, err := s.repository.ListRecentMessages(ctx, conversation.ID, 8)
	if err != nil {
		return nil, fmt.Errorf("load recent history: %w", err)
	}
	history := make([]Message, 0, len(rows))
	for _, row := range rows {
		history = append(history, Message{Role: row.Role, Content: row.Content})
	}
	return history, nil
}

func (s *PostgresHistoryStore) Save(ctx context.Context, botID, sessionID string, messages []Message) error {
	parsed, err := uuid.Parse(botID)
	if err != nil {
		return fmt.Errorf("invalid bot ID")
	}
	id := pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}
	conversation, err := s.repository.EnsureConversation(ctx, id, sessionID)
	if err != nil {
		return fmt.Errorf("ensure conversation: %w", err)
	}
	for _, message := range messages {
		if message.Role != "user" && message.Role != "assistant" {
			continue
		}
		_, err := s.repository.CreateMessage(ctx, generated.CreateMessageParams{
			ConversationID: conversation.ID,
			Role:           message.Role,
			Content:        message.Content,
			Sources:        []byte("[]"),
		})
		if err != nil {
			return fmt.Errorf("save conversation message: %w", err)
		}
	}
	return nil
}

type PostgresConversationPersistence struct {
	repository *store.Repository
}

func NewPostgresConversationPersistence(repository *store.Repository) *PostgresConversationPersistence {
	return &PostgresConversationPersistence{repository: repository}
}

func (s *PostgresConversationPersistence) Persist(
	ctx context.Context,
	botID, sessionID, userMessage, assistantMessage, replyType string,
	topScore *float64,
	sources []Source,
	configVersion int32,
) error {
	parsed, err := uuid.Parse(botID)
	if err != nil {
		return fmt.Errorf("invalid bot ID")
	}
	id := pgtype.UUID{Bytes: [16]byte(parsed), Valid: true}
	conversation, err := s.repository.EnsureConversation(ctx, id, sessionID)
	if err != nil {
		return fmt.Errorf("ensure conversation: %w", err)
	}

	requestBytes := sha256.Sum256([]byte(botID + "\x00" + sessionID + "\x00" + userMessage))
	requestID := hex.EncodeToString(requestBytes[:])
	requestPointer := &requestID
	err = s.repository.CreateIdempotentMessage(ctx, generated.CreateIdempotentMessageParams{
		ConversationID: conversation.ID,
		Role:           "user",
		Content:        userMessage,
		Sources:        []byte("[]"),
		RequestID:      requestPointer,
	})
	if err != nil {
		return fmt.Errorf("persist user message: %w", err)
	}

	sourcesJSON, err := SourcesJSON(sources)
	if err != nil {
		return fmt.Errorf("encode response sources")
	}
	err = s.repository.CreateIdempotentMessage(ctx, generated.CreateIdempotentMessageParams{
		ConversationID: conversation.ID,
		Role:           "assistant",
		Content:        assistantMessage,
		ReplyType:      &replyType,
		TopScore:       topScore,
		Sources:        sourcesJSON,
		ConfigVersion:  &configVersion,
		RequestID:      requestPointer,
	})
	if err != nil {
		return fmt.Errorf("persist assistant message: %w", err)
	}
	return nil
}

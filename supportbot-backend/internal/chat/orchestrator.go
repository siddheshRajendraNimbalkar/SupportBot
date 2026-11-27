package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nimbalkar/supportbot/internal/llm"
	"github.com/nimbalkar/supportbot/internal/retrieval"
)

type ChatProvider interface {
	Chat(ctx context.Context, messages []llm.Message) (string, error)
}

type StreamingChatProvider interface {
	ChatStream(ctx context.Context, messages []llm.Message) (<-chan llm.StreamChunk, error)
}

type BotStore interface {
	LoadBot(ctx context.Context, botID string) (BotDetails, error)
}

type Retriever interface {
	Retrieve(ctx context.Context, botID, query string) (retrieval.RetrievalResult, error)
}

type HistoryStore interface {
	Load(ctx context.Context, botID, sessionID string) ([]Message, error)
	Save(ctx context.Context, botID, sessionID string, messages []Message) error
}

type ConversationPersistence interface {
	Persist(ctx context.Context, botID, sessionID, userMessage, assistantMessage, replyType string, topScore *float64, sources []Source, configVersion int32) error
}

type NoopHistoryStore struct{}

func (NoopHistoryStore) Load(context.Context, string, string) ([]Message, error) {
	return []Message{}, nil
}

func (NoopHistoryStore) Save(context.Context, string, string, []Message) error {
	return nil
}

type Service struct {
	bots        BotStore
	retrieval   Retriever
	model       ChatProvider
	history     HistoryStore
	persistence ConversationPersistence
	prompt      PromptBuilder
}

func NewService(bots BotStore, retriever Retriever, model ChatProvider, history HistoryStore, persistence ConversationPersistence) *Service {
	if history == nil {
		history = NoopHistoryStore{}
	}
	return &Service{
		bots: bots, retrieval: retriever, model: model, history: history,
		persistence: persistence, prompt: PromptBuilder{},
	}
}

func (s *Service) Handle(ctx context.Context, botID, sessionID, userMessage string) (Reply, error) {
	if strings.TrimSpace(botID) == "" {
		return Reply{}, fmt.Errorf("bot ID is required")
	}
	if strings.TrimSpace(sessionID) == "" {
		return Reply{}, fmt.Errorf("session ID is required")
	}
	if strings.TrimSpace(userMessage) == "" {
		return Reply{}, fmt.Errorf("user message cannot be empty")
	}

	bot, err := s.bots.LoadBot(ctx, botID)
	if err != nil {
		return Reply{}, fmt.Errorf("load bot configuration: %w", err)
	}
	if bot.Name == "" {
		return Reply{}, fmt.Errorf("bot name is missing")
	}
	if strings.TrimSpace(bot.OutOfScopeReply) == "" {
		return Reply{}, fmt.Errorf("bot out-of-scope reply is missing")
	}

	intent := ClassifyIntent(userMessage)
	switch intent {
	case IntentGreeting:
		reply := Reply{Reply: bot.Greeting, Type: "greeting", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return Reply{}, err
		}
		return reply, nil
	case IntentSmalltalk:
		reply := Reply{Reply: "You're welcome.", Type: "smalltalk", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return Reply{}, err
		}
		return reply, nil
	}

	if s.retrieval == nil {
		return Reply{}, fmt.Errorf("retrieval service is not configured")
	}
	history, err := s.history.Load(ctx, botID, sessionID)
	if err != nil {
		return Reply{}, fmt.Errorf("load conversation history: %w", err)
	}
	retrieved, err := s.retrieval.Retrieve(ctx, botID, RetrievalQuery(history, userMessage))
	if err != nil {
		return Reply{}, fmt.Errorf("retrieve support context: %w", err)
	}
	if !retrieved.PassedThreshold {
		reply := Reply{Reply: bot.OutOfScopeReply, Type: "fallback", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return Reply{}, err
		}
		return reply, nil
	}

	messages := s.prompt.Build(bot, history, userMessage, retrieved.Chunks)
	if s.model == nil {
		return Reply{}, fmt.Errorf("chat model is not configured")
	}
	answer, err := s.model.Chat(ctx, messages)
	if err != nil {
		return Reply{}, fmt.Errorf("generate chat response: %w", err)
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return Reply{}, fmt.Errorf("chat model returned an empty response")
	}
	if strings.Contains(answer, "<<OUT_OF_SCOPE>>") {
		reply := Reply{Reply: bot.OutOfScopeReply, Type: "fallback", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return Reply{}, err
		}
		return reply, nil
	}

	sources := make([]Source, 0, len(retrieved.Chunks))
	for _, chunk := range retrieved.Chunks {
		sources = append(sources, Source{Filename: chunk.Filename, PageNo: chunk.PageNo})
	}
	top := retrieved.BestSimilarity
	reply := Reply{Reply: answer, Type: "answer", Sources: sources, SessionID: sessionID, TopScore: &top}
	if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, &top); err != nil {
		return Reply{}, err
	}
	return reply, nil
}

// HandleStream preserves the same bot, retrieval, threshold, prompt, and persistence
// decisions as Handle. Text is buffered until generation completes so an
// <<OUT_OF_SCOPE>> marker can never expose unsupported partial text.
func (s *Service) HandleStream(ctx context.Context, botID, sessionID, userMessage string) (<-chan StreamEvent, error) {
	if strings.TrimSpace(botID) == "" {
		return nil, fmt.Errorf("bot ID is required")
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil, fmt.Errorf("session ID is required")
	}
	if strings.TrimSpace(userMessage) == "" {
		return nil, fmt.Errorf("user message cannot be empty")
	}
	bot, err := s.bots.LoadBot(ctx, botID)
	if err != nil {
		return nil, fmt.Errorf("load bot configuration: %w", err)
	}
	if bot.Name == "" {
		return nil, fmt.Errorf("bot name is missing")
	}
	if strings.TrimSpace(bot.OutOfScopeReply) == "" {
		return nil, fmt.Errorf("bot out-of-scope reply is missing")
	}

	intent := ClassifyIntent(userMessage)
	if intent == IntentGreeting {
		reply := Reply{Reply: bot.Greeting, Type: "greeting", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return nil, err
		}
		return singleStream(bot.Greeting, "greeting", nil, sessionID, nil), nil
	}
	if intent == IntentSmalltalk {
		reply := Reply{Reply: "You're welcome.", Type: "smalltalk", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return nil, err
		}
		return singleStream("You're welcome.", "smalltalk", nil, sessionID, nil), nil
	}
	if s.retrieval == nil {
		return nil, fmt.Errorf("retrieval service is not configured")
	}
	history, err := s.history.Load(ctx, botID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load conversation history: %w", err)
	}
	retrieved, err := s.retrieval.Retrieve(ctx, botID, RetrievalQuery(history, userMessage))
	if err != nil {
		return nil, fmt.Errorf("retrieve support context: %w", err)
	}
	if !retrieved.PassedThreshold {
		reply := Reply{Reply: bot.OutOfScopeReply, Type: "fallback", Sources: []Source{}, SessionID: sessionID}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
			return nil, err
		}
		return singleStream(bot.OutOfScopeReply, "fallback", nil, sessionID, nil), nil
	}

	messages := s.prompt.Build(bot, history, userMessage, retrieved.Chunks)
	if s.model == nil {
		return nil, fmt.Errorf("chat model is not configured")
	}

	events := make(chan StreamEvent, 16)
	go func() {
		defer close(events)
		answer, providerErr := s.collectStreamAnswer(ctx, messages)
		if providerErr != nil {
			events <- StreamEvent{Type: "error", Err: providerErr}
			return
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			events <- StreamEvent{Type: "error", Err: fmt.Errorf("chat model returned an empty response")}
			return
		}
		if strings.Contains(answer, "<<OUT_OF_SCOPE>>") {
			reply := Reply{Reply: bot.OutOfScopeReply, Type: "fallback", Sources: []Source{}, SessionID: sessionID}
			if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, nil); err != nil {
				events <- StreamEvent{Type: "error", Err: err}
				return
			}
			events <- StreamEvent{Type: "token", Content: bot.OutOfScopeReply, ReplyType: "fallback", SessionID: sessionID}
			events <- StreamEvent{Type: "sources", Sources: []Source{}, ReplyType: "fallback", SessionID: sessionID}
			events <- StreamEvent{Type: "done", ReplyType: "fallback", SessionID: sessionID}
			return
		}

		sources := make([]Source, 0, len(retrieved.Chunks))
		for _, chunk := range retrieved.Chunks {
			sources = append(sources, Source{Filename: chunk.Filename, PageNo: chunk.PageNo})
		}
		top := retrieved.BestSimilarity
		reply := Reply{Reply: answer, Type: "answer", Sources: sources, SessionID: sessionID, TopScore: &top}
		if err := s.persist(ctx, bot, botID, sessionID, userMessage, reply, &top); err != nil {
			events <- StreamEvent{Type: "error", Err: err}
			return
		}
		for _, fragment := range splitAnswer(answer) {
			select {
			case events <- StreamEvent{Type: "token", Content: fragment, ReplyType: "answer", SessionID: sessionID}:
			case <-ctx.Done():
				events <- StreamEvent{Type: "error", Err: ctx.Err()}
				return
			}
		}
		events <- StreamEvent{Type: "sources", Sources: sources, ReplyType: "answer", SessionID: sessionID, TopScore: &top}
		events <- StreamEvent{Type: "done", ReplyType: "answer", SessionID: sessionID, TopScore: &top}
	}()
	return events, nil
}

func singleStream(content, replyType string, sources []Source, sessionID string, topScore *float64) <-chan StreamEvent {
	events := make(chan StreamEvent, 3)
	events <- StreamEvent{Type: "token", Content: content, ReplyType: replyType, SessionID: sessionID, TopScore: topScore}
	events <- StreamEvent{Type: "sources", Sources: sources, ReplyType: replyType, SessionID: sessionID, TopScore: topScore}
	events <- StreamEvent{Type: "done", ReplyType: replyType, SessionID: sessionID, TopScore: topScore}
	close(events)
	return events
}

func splitAnswer(answer string) []string {
	const max = 24
	runes := []rune(answer)
	fragments := make([]string, 0, (len(runes)/max)+1)
	for len(runes) > 0 {
		n := max
		if len(runes) < n {
			n = len(runes)
		}
		fragments = append(fragments, string(runes[:n]))
		runes = runes[n:]
	}
	return fragments
}

func (s *Service) collectStreamAnswer(ctx context.Context, messages []llm.Message) (string, error) {
	if streaming, ok := s.model.(StreamingChatProvider); ok {
		chunks, err := streaming.ChatStream(ctx, messages)
		if err != nil {
			return "", err
		}
		var answer strings.Builder
		for chunk := range chunks {
			if chunk.Err != nil {
				return "", chunk.Err
			}
			if chunk.Content != "" {
				answer.WriteString(chunk.Content)
			}
			if chunk.Done {
				break
			}
		}
		return answer.String(), nil
	}
	return s.model.Chat(ctx, messages)
}

func (s *Service) persist(ctx context.Context, bot BotDetails, botID, sessionID, userMessage string, reply Reply, topScore *float64) error {
	if s.persistence != nil {
		if err := s.persistence.Persist(ctx, botID, sessionID, userMessage, reply.Reply, reply.Type, topScore, reply.Sources, bot.ConfigVersion); err != nil {
			return fmt.Errorf("persist conversation: %w", err)
		}
	}
	if s.persistence == nil && s.history != nil {
		messages := []Message{{Role: "user", Content: userMessage}, {Role: "assistant", Content: reply.Reply}}
		if err := s.history.Save(ctx, botID, sessionID, messages); err != nil {
			return fmt.Errorf("save conversation history: %w", err)
		}
	}
	return nil
}

func SourcesJSON(sources []Source) ([]byte, error) {
	return json.Marshal(sources)
}

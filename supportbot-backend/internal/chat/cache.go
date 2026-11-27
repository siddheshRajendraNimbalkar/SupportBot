package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	pgvector "github.com/pgvector/pgvector-go"
)

const (
	// DefaultSemanticCacheThreshold is the minimum cosine similarity between a
	// new question and a cached one for the cached answer to be reused.
	DefaultSemanticCacheThreshold = 0.80

	// DefaultSemanticCacheTTL bounds how long a cached answer may be served.
	// Zero disables expiry; entries are invalidated by config changes or purges.
	DefaultSemanticCacheTTL = 0

	// cacheReplyType is the reply type reported (and persisted) for cache hits.
	cacheReplyType = "cached"

	// cacheWriteTimeout bounds the detached cache write that follows a
	// completed answer, so a client disconnect cannot lose the write and a slow
	// database cannot hang a goroutine.
	cacheWriteTimeout = 5 * time.Second
)

// Responder is the chat pipeline the cache wraps. *Service implements it.
type Responder interface {
	Handle(ctx context.Context, botID, sessionID, message string) (Reply, error)
	HandleStream(ctx context.Context, botID, sessionID, message string) (<-chan StreamEvent, error)
}

// QueryCacheStore is the persistence interface for the semantic query cache.
type QueryCacheStore interface {
	InsertQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, reply string, sources []byte, configVersion int32) error
	// SearchQueryCache returns the closest entry for the bot that was written
	// under configVersion and is no older than notBefore. It must return an
	// error wrapping pgx.ErrNoRows when there is no such entry.
	SearchQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, configVersion int32, notBefore time.Time) (reply string, sources []byte, similarity float64, err error)
	// PruneQueryCache deletes entries that can no longer be served: those from
	// another config version or older than notBefore.
	PruneQueryCache(ctx context.Context, botID pgtype.UUID, configVersion int32, notBefore time.Time) error
}

// EmbedProvider generates embeddings for a text input.
type EmbedProvider interface {
	Embed(ctx context.Context, input string) ([]float32, error)
}

// CacheOption customises a SemanticCache.
type CacheOption func(*SemanticCache)

// WithThreshold sets the minimum cosine similarity (0 < t <= 1) for a hit.
// Out-of-range values are ignored and the default is kept.
func WithThreshold(threshold float64) CacheOption {
	return func(c *SemanticCache) {
		if threshold > 0 && threshold <= 1 {
			c.threshold = threshold
		}
	}
}

// WithTTL sets how long a cached answer may be served. Zero or a negative
// value disables expiry (entries are then only invalidated by config version
// changes and explicit purges).
func WithTTL(ttl time.Duration) CacheOption {
	return func(c *SemanticCache) { c.ttl = ttl }
}

// WithHistory lets the cache detect context-dependent follow-up questions so
// they are never answered from (or written to) the cache. Without it every
// question is treated as standalone.
func WithHistory(history HistoryStore) CacheOption {
	return func(c *SemanticCache) { c.history = history }
}

// WithPersistence records cache hits in the conversation, as the inner
// service does for the answers it generates, so later turns see them as
// history. Without it cache hits are not stored.
func WithPersistence(persistence ConversationPersistence) CacheOption {
	return func(c *SemanticCache) { c.persistence = persistence }
}

// WithLogger sets the logger used for cache diagnostics.
func WithLogger(logger *slog.Logger) CacheOption {
	return func(c *SemanticCache) {
		if logger != nil {
			c.logger = logger
		}
	}
}

// SemanticCache wraps the chat pipeline and reuses LLM answers for questions
// that are semantically close to one already answered.
//
//  1. Embed the incoming question.
//  2. Find the closest cached question for the same bot, config version and
//     within the TTL, by cosine similarity.
//  3. Compare the similarity with the configured threshold.
//  4. At or above it, return the cached answer.
//  5. Otherwise run the inner pipeline and cache the new answer.
//
// The cache is deliberately bypassed for greetings and small talk, and when
// required conversation context or bot configuration cannot be loaded.
// Context-dependent follow-ups are embedded together with the prior question,
// allowing safe semantic matches. Only "answer" replies are cached, never
// fallbacks or errors.
type SemanticCache struct {
	inner       Responder
	embedder    EmbedProvider
	store       QueryCacheStore
	bots        BotStore
	history     HistoryStore
	persistence ConversationPersistence
	threshold   float64
	ttl         time.Duration
	logger      *slog.Logger
	now         func() time.Time
}

// NewSemanticCache builds a cache around inner. bots is required: it supplies
// the bot's config version, which scopes cache entries so a configuration
// change invalidates them. Threshold and TTL default to
// DefaultSemanticCacheThreshold and DefaultSemanticCacheTTL.
func NewSemanticCache(inner Responder, embedder EmbedProvider, store QueryCacheStore, bots BotStore, opts ...CacheOption) *SemanticCache {
	c := &SemanticCache{
		inner:     inner,
		embedder:  embedder,
		store:     store,
		bots:      bots,
		threshold: DefaultSemanticCacheThreshold,
		ttl:       DefaultSemanticCacheTTL,
		logger:    slog.Default(),
		now:       time.Now,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// cacheLookup carries everything computed once per request and shared by the
// lookup, the hit path and the later cache write.
type cacheLookup struct {
	botID   string
	session string
	message string
	botUUID pgtype.UUID
	bot     BotDetails
	vector  pgvector.Vector
}

type cachedAnswer struct {
	reply      string
	sources    []Source
	similarity float64
}

func (c *SemanticCache) Handle(ctx context.Context, botID, sessionID, message string) (Reply, error) {
	lookup, ok := c.prepare(ctx, botID, sessionID, message)
	if !ok {
		return c.inner.Handle(ctx, botID, sessionID, message)
	}

	if hit, found := c.find(ctx, lookup); found {
		c.recordHit(ctx, lookup, hit)
		return Reply{
			Reply:     hit.reply,
			Type:      cacheReplyType,
			Sources:   hit.sources,
			SessionID: sessionID,
		}, nil
	}

	reply, err := c.inner.Handle(ctx, botID, sessionID, message)
	if err != nil {
		return reply, err
	}
	if reply.Type == "answer" {
		c.write(ctx, lookup, reply.Reply, reply.Sources)
	}
	return reply, nil
}

func (c *SemanticCache) HandleStream(ctx context.Context, botID, sessionID, message string) (<-chan StreamEvent, error) {
	lookup, ok := c.prepare(ctx, botID, sessionID, message)
	if !ok {
		return c.inner.HandleStream(ctx, botID, sessionID, message)
	}

	if hit, found := c.find(ctx, lookup); found {
		c.recordHit(ctx, lookup, hit)
		return singleStream(hit.reply, cacheReplyType, hit.sources, sessionID, nil), nil
	}

	events, err := c.inner.HandleStream(ctx, botID, sessionID, message)
	if err != nil {
		return nil, err
	}

	out := make(chan StreamEvent, 32)
	go func() {
		defer close(out)
		var (
			answer     strings.Builder
			sources    []Source
			replyType  string
			failed     bool
			forwarding = true
		)
		// Always drain the inner stream to completion, even after the client has
		// gone away: stopping early would leave the inner goroutine blocked on
		// its next send. Once the client is gone events are simply dropped.
		for ev := range events {
			if forwarding {
				select {
				case out <- ev:
				case <-ctx.Done():
					forwarding = false
				}
			}
			switch ev.Type {
			case "token":
				answer.WriteString(ev.Content)
				replyType = ev.ReplyType
			case "sources":
				sources = ev.Sources
			case "error":
				failed = true
			case "done":
				if !failed && replyType == "answer" && answer.Len() > 0 {
					c.write(ctx, lookup, answer.String(), sources)
				}
			}
		}
	}()
	return out, nil
}

// prepare decides whether this request can use the cache and, if so, computes
// the lookup state. It returns false whenever the request should go straight
// to the inner service, which then owns validation and error reporting.
func (c *SemanticCache) prepare(ctx context.Context, botID, sessionID, message string) (cacheLookup, bool) {
	if strings.TrimSpace(botID) == "" || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(message) == "" {
		return cacheLookup{}, false
	}
	// Greetings and small talk are answered by the inner service without
	// retrieval; they are neither worth an embedding call nor safe to share.
	if ClassifyIntent(message) != IntentQuestion {
		return cacheLookup{}, false
	}
	parsed, err := uuid.Parse(botID)
	if err != nil {
		return cacheLookup{}, false
	}
	bot, err := c.bots.LoadBot(ctx, botID)
	if err != nil {
		return cacheLookup{}, false
	}
	if bot.Name == "" || strings.TrimSpace(bot.OutOfScopeReply) == "" {
		return cacheLookup{}, false
	}
	cacheQuery, ok := c.cacheQuery(ctx, botID, sessionID, message)
	if !ok {
		return cacheLookup{}, false
	}
	embedding, err := c.embedder.Embed(ctx, cacheQuery)
	if err != nil {
		c.logger.WarnContext(ctx, "semantic cache: embedding failed, bypassing cache",
			"bot_id", botID, "err", err)
		return cacheLookup{}, false
	}
	return cacheLookup{
		botID:   botID,
		session: sessionID,
		message: message,
		botUUID: pgtype.UUID{Bytes: [16]byte(parsed), Valid: true},
		bot:     bot,
		vector:  pgvector.NewVector(embedding),
	}, true
}

// cacheQuery returns the text to embed for cache matching. Standalone questions
// (including short, complete questions) are compared directly. Obvious short
// follow-ups are combined with the prior user question so they can still hit
// the cache without sharing an answer across unrelated conversation contexts.
// If that context cannot be loaded, caching is bypassed for safety.
func (c *SemanticCache) cacheQuery(ctx context.Context, botID, sessionID, message string) (string, bool) {
	if len(strings.Fields(message)) > shortFollowUpWords || !isContextualFollowUp(message) {
		return message, true
	}
	if c.history == nil {
		return "", false
	}
	history, err := c.history.Load(ctx, botID, sessionID)
	if err != nil {
		c.logger.WarnContext(ctx, "semantic cache: loading history failed, bypassing cache",
			"bot_id", botID, "err", err)
		return "", false
	}
	query := RetrievalQuery(history, message)
	if query == message {
		return "", false
	}
	return query, true
}

func isContextualFollowUp(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	for _, prefix := range []string{
		"and ", "also ", "what about ", "how about ", "what if ",
		"for ", "on ", "with ", "there ", "it ", "that ", "those ", "them ", "these ",
	} {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return false
}

// find looks up the closest cached answer and applies the threshold.
func (c *SemanticCache) find(ctx context.Context, k cacheLookup) (cachedAnswer, bool) {
	reply, rawSources, similarity, err := c.store.SearchQueryCache(
		ctx, k.botUUID, k.vector, k.bot.ConfigVersion, c.notBefore())
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			c.logger.WarnContext(ctx, "semantic cache: lookup failed", "bot_id", k.botID, "err", err)
		}
		return cachedAnswer{}, false
	}
	if similarity < c.threshold {
		c.logger.DebugContext(ctx, "semantic cache: miss",
			"bot_id", k.botID, "similarity", similarity, "threshold", c.threshold)
		return cachedAnswer{}, false
	}
	var sources []Source
	if err := json.Unmarshal(rawSources, &sources); err != nil {
		c.logger.WarnContext(ctx, "semantic cache: discarding entry with unreadable sources",
			"bot_id", k.botID, "err", err)
		return cachedAnswer{}, false
	}
	if sources == nil {
		sources = []Source{}
	}
	c.logger.DebugContext(ctx, "semantic cache: hit",
		"bot_id", k.botID, "similarity", similarity, "threshold", c.threshold)
	return cachedAnswer{reply: reply, sources: sources, similarity: similarity}, true
}

// recordHit stores the exchange in the conversation, which the inner service
// does for answers it generates but which a cache hit would otherwise skip,
// leaving a hole in the history that later turns are built from. A failure is
// logged but does not withhold an answer the user is already entitled to.
func (c *SemanticCache) recordHit(ctx context.Context, k cacheLookup, hit cachedAnswer) {
	if c.persistence == nil {
		return
	}
	if err := c.persistence.Persist(ctx, k.botID, k.session, k.message, hit.reply,
		cacheReplyType, nil, hit.sources, k.bot.ConfigVersion); err != nil {
		c.logger.WarnContext(ctx, "semantic cache: persisting cache hit failed",
			"bot_id", k.botID, "err", err)
	}
}

// write caches a completed answer and prunes entries that can no longer be
// served. It runs on a context detached from the request so that a client
// disconnect right after the answer completes does not discard the write.
func (c *SemanticCache) write(ctx context.Context, k cacheLookup, reply string, sources []Source) {
	if sources == nil {
		sources = []Source{}
	}
	payload, err := json.Marshal(sources)
	if err != nil {
		c.logger.WarnContext(ctx, "semantic cache: encoding sources failed", "bot_id", k.botID, "err", err)
		return
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheWriteTimeout)
	defer cancel()
	if err := c.store.InsertQueryCache(wctx, k.botUUID, k.vector, reply, payload, k.bot.ConfigVersion); err != nil {
		c.logger.WarnContext(ctx, "semantic cache: insert failed", "bot_id", k.botID, "err", err)
		return
	}
	if err := c.store.PruneQueryCache(wctx, k.botUUID, k.bot.ConfigVersion, c.notBefore()); err != nil {
		c.logger.WarnContext(ctx, "semantic cache: prune failed", "bot_id", k.botID, "err", err)
	}
}

// notBefore is the oldest creation time an entry may have and still be served.
func (c *SemanticCache) notBefore() time.Time {
	if c.ttl <= 0 {
		return time.Unix(0, 0).UTC()
	}
	return c.now().Add(-c.ttl)
}

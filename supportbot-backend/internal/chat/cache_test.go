package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	pgvector "github.com/pgvector/pgvector-go"
)

// Unit vectors chosen so their cosine similarity to vecQuery is known exactly.
var (
	vecQuery  = []float32{1, 0, 0}
	vecClose  = []float32{0.9, 0.43588989, 0} // cosine 0.90 with vecQuery
	vecFar    = []float32{0.7, 0.71414284, 0} // cosine 0.70 with vecQuery
	vecOrthog = []float32{0, 0, 1}            // cosine 0.00 with vecQuery
)

const (
	qOriginal  = "How do I reset my password?"
	qSimilar   = "How can I change my password?"
	qUnrelated = "Where can I download my invoice?"
)

func testBotUUID() pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(uuid.MustParse(testBot().ID)), Valid: true}
}

// ---- fakes -----------------------------------------------------------------

type fakeEmbedder struct {
	vectors map[string][]float32
	err     error
	calls   int
}

func (f *fakeEmbedder) Embed(_ context.Context, input string) ([]float32, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if v, ok := f.vectors[input]; ok {
		return v, nil
	}
	return vecOrthog, nil
}

type fakeCacheEntry struct {
	botID   pgtype.UUID
	vec     []float32
	reply   string
	sources []byte
	version int32
	created time.Time
}

type fakeCacheStore struct {
	entries   []fakeCacheEntry
	now       func() time.Time
	searchErr error
	insertErr error

	searches, inserts, prunes int
	lastInsertCtxErr          error
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func (f *fakeCacheStore) InsertQueryCache(ctx context.Context, botID pgtype.UUID, embedding pgvector.Vector, reply string, sources []byte, configVersion int32) error {
	f.inserts++
	f.lastInsertCtxErr = ctx.Err()
	if f.insertErr != nil {
		return f.insertErr
	}
	f.entries = append(f.entries, fakeCacheEntry{
		botID: botID, vec: embedding.Slice(), reply: reply, sources: sources,
		version: configVersion, created: f.now(),
	})
	return nil
}

func (f *fakeCacheStore) SearchQueryCache(_ context.Context, botID pgtype.UUID, embedding pgvector.Vector, configVersion int32, notBefore time.Time) (string, []byte, float64, error) {
	f.searches++
	if f.searchErr != nil {
		return "", nil, 0, f.searchErr
	}
	best, bestSim, found := fakeCacheEntry{}, -2.0, false
	for _, e := range f.entries {
		if e.botID != botID || e.version != configVersion || e.created.Before(notBefore) {
			continue
		}
		if sim := cosine(e.vec, embedding.Slice()); sim > bestSim {
			best, bestSim, found = e, sim, true
		}
	}
	if !found {
		return "", nil, 0, fmt.Errorf("search query cache: %w", pgx.ErrNoRows)
	}
	return best.reply, best.sources, bestSim, nil
}

func (f *fakeCacheStore) PruneQueryCache(_ context.Context, botID pgtype.UUID, configVersion int32, notBefore time.Time) error {
	f.prunes++
	kept := f.entries[:0]
	for _, e := range f.entries {
		if e.botID == botID && (e.version != configVersion || e.created.Before(notBefore)) {
			continue
		}
		kept = append(kept, e)
	}
	f.entries = kept
	return nil
}

func (f *fakeCacheStore) seed(vec []float32, reply string, version int32, age time.Duration) {
	f.entries = append(f.entries, fakeCacheEntry{
		botID: testBotUUID(), vec: vec, reply: reply, sources: []byte(`[]`),
		version: version, created: f.now().Add(-age),
	})
}

type fakeResponder struct {
	reply       Reply
	err         error
	handleCalls int

	streamEvents []StreamEvent
	streamErr    error
	streamCalls  int
	streamDone   chan struct{} // closed once the producer has sent every event
}

func (f *fakeResponder) Handle(context.Context, string, string, string) (Reply, error) {
	f.handleCalls++
	return f.reply, f.err
}

// HandleStream returns an unbuffered stream, like a slow real producer: if the
// consumer stops reading, the producer goroutine blocks and streamDone never
// closes. That is exactly the leak the cache must not cause.
func (f *fakeResponder) HandleStream(context.Context, string, string, string) (<-chan StreamEvent, error) {
	f.streamCalls++
	if f.streamErr != nil {
		return nil, f.streamErr
	}
	ch := make(chan StreamEvent)
	f.streamDone = make(chan struct{})
	done := f.streamDone
	events := f.streamEvents
	go func() {
		defer close(done)
		defer close(ch)
		for _, ev := range events {
			ch <- ev
		}
	}()
	return ch, nil
}

type persistedExchange struct {
	botID, sessionID, user, assistant, replyType string
	topScore                                     *float64
	sources                                      []Source
	version                                      int32
}

type recordingPersistence struct {
	calls []persistedExchange
	err   error
}

func (r *recordingPersistence) Persist(_ context.Context, botID, sessionID, userMessage, assistantMessage, replyType string, topScore *float64, sources []Source, configVersion int32) error {
	r.calls = append(r.calls, persistedExchange{botID, sessionID, userMessage, assistantMessage, replyType, topScore, sources, configVersion})
	return r.err
}

// ---- harness ---------------------------------------------------------------

type cacheHarness struct {
	cache    *SemanticCache
	embedder *fakeEmbedder
	store    *fakeCacheStore
	inner    *fakeResponder
	persist  *recordingPersistence
	history  *mockHistory
	clock    time.Time
}

func newHarness(opts ...CacheOption) *cacheHarness {
	h := &cacheHarness{
		clock: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC),
		embedder: &fakeEmbedder{vectors: map[string][]float32{
			qOriginal:  vecQuery,
			qSimilar:   vecClose,
			qUnrelated: vecOrthog,
		}},
		inner: &fakeResponder{reply: Reply{
			Reply:   "Reset it from Settings.",
			Type:    "answer",
			Sources: []Source{{Filename: "faq.pdf", PageNo: page(2)}},
		}},
		persist: &recordingPersistence{},
		history: &mockHistory{},
	}
	h.store = &fakeCacheStore{now: func() time.Time { return h.clock }}
	base := []CacheOption{
		WithHistory(h.history),
		WithPersistence(h.persist),
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
	}
	h.cache = NewSemanticCache(h.inner, h.embedder, h.store, mockBotStore{bot: testBot()}, append(base, opts...)...)
	h.cache.now = func() time.Time { return h.clock }
	return h
}

func (h *cacheHarness) ask(t *testing.T, message string) Reply {
	t.Helper()
	reply, err := h.cache.Handle(context.Background(), testBot().ID, "session-1", message)
	if err != nil {
		t.Fatalf("Handle(%q): %v", message, err)
	}
	return reply
}

func collect(t *testing.T, ch <-chan StreamEvent) []StreamEvent {
	t.Helper()
	var events []StreamEvent
	timeout := time.After(2 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-timeout:
			t.Fatal("stream did not close within 2s")
		}
	}
}

func waitClosed(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s did not finish within 2s", what)
	}
}

func answerStream() []StreamEvent {
	return []StreamEvent{
		{Type: "token", Content: "Reset it ", ReplyType: "answer"},
		{Type: "token", Content: "from Settings.", ReplyType: "answer"},
		{Type: "sources", Sources: []Source{{Filename: "faq.pdf", PageNo: page(2)}}, ReplyType: "answer"},
		{Type: "done", ReplyType: "answer"},
	}
}

// ---- Handle ----------------------------------------------------------------

func TestCacheMissThenSimilarQuestionHits(t *testing.T) {
	h := newHarness()

	first := h.ask(t, qOriginal)
	if first.Type != "answer" || h.inner.handleCalls != 1 {
		t.Fatalf("first call: type=%q inner calls=%d, want answer/1", first.Type, h.inner.handleCalls)
	}
	if len(h.store.entries) != 1 || h.store.entries[0].version != testBot().ConfigVersion {
		t.Fatalf("expected one entry at config version %d, got %+v", testBot().ConfigVersion, h.store.entries)
	}
	if h.store.prunes != 1 {
		t.Fatalf("prunes = %d, want 1 after an insert", h.store.prunes)
	}

	second := h.ask(t, qSimilar) // cosine 0.90 >= default 0.80
	if second.Type != "cached" {
		t.Fatalf("second call type = %q, want cached", second.Type)
	}
	if second.Reply != "Reset it from Settings." || len(second.Sources) != 1 || second.Sources[0].Filename != "faq.pdf" {
		t.Fatalf("cached reply = %+v", second)
	}
	if second.SessionID != "session-1" {
		t.Fatalf("session id = %q", second.SessionID)
	}
	if h.inner.handleCalls != 1 {
		t.Fatalf("inner called %d times, want 1 (second answered from cache)", h.inner.handleCalls)
	}
}

func TestCacheHitIsPersistedToConversation(t *testing.T) {
	h := newHarness()
	h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)

	reply := h.ask(t, qSimilar)
	if reply.Type != "cached" {
		t.Fatalf("type = %q, want cached", reply.Type)
	}
	if len(h.persist.calls) != 1 {
		t.Fatalf("persist calls = %d, want 1", len(h.persist.calls))
	}
	got := h.persist.calls[0]
	if got.user != qSimilar || got.assistant != "Cached answer." || got.replyType != "cached" ||
		got.sessionID != "session-1" || got.version != testBot().ConfigVersion || got.botID != testBot().ID {
		t.Fatalf("persisted = %+v", got)
	}
}

func TestCachePersistFailureDoesNotWithholdAnswer(t *testing.T) {
	h := newHarness()
	h.persist.err = errors.New("db down")
	h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)

	reply := h.ask(t, qSimilar)
	if reply.Type != "cached" || reply.Reply != "Cached answer." {
		t.Fatalf("reply = %+v", reply)
	}
}

func TestCacheThreshold(t *testing.T) {
	tests := []struct {
		name      string
		opts      []CacheOption
		query     string // qSimilar is 0.90 away, qUnrelated is 0.00
		wantType  string
		wantInner int
	}{
		{"default 0.80 accepts 0.90", nil, qSimilar, "cached", 0},
		{"default 0.80 rejects 0.00", nil, qUnrelated, "answer", 1},
		{"custom 0.85 accepts 0.90", []CacheOption{WithThreshold(0.85)}, qSimilar, "cached", 0},
		{"custom 0.95 rejects 0.90", []CacheOption{WithThreshold(0.95)}, qSimilar, "answer", 1},
		{"custom 0.50 still rejects 0.00", []CacheOption{WithThreshold(0.50)}, qUnrelated, "answer", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(tt.opts...)
			h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)
			reply := h.ask(t, tt.query)
			if reply.Type != tt.wantType || h.inner.handleCalls != tt.wantInner {
				t.Fatalf("type=%q inner=%d, want %q/%d", reply.Type, h.inner.handleCalls, tt.wantType, tt.wantInner)
			}
		})
	}
}

func TestCacheInvalidThresholdKeepsDefault(t *testing.T) {
	for _, bad := range []float64{0, -0.5, 1.5, math.NaN()} {
		c := NewSemanticCache(&fakeResponder{}, &fakeEmbedder{}, &fakeCacheStore{}, mockBotStore{}, WithThreshold(bad))
		if c.threshold != DefaultSemanticCacheThreshold {
			t.Fatalf("WithThreshold(%v): threshold = %v, want default %v", bad, c.threshold, DefaultSemanticCacheThreshold)
		}
	}
}

func TestCacheOnlyStoresAnswers(t *testing.T) {
	h := newHarness()
	h.inner.reply = Reply{Reply: "I cannot answer that.", Type: "fallback", Sources: []Source{}}
	h.ask(t, qOriginal)
	if h.store.inserts != 0 {
		t.Fatalf("a fallback reply was cached (%d inserts)", h.store.inserts)
	}
}

func TestCacheStoresEmptySourcesAsEmptyArray(t *testing.T) {
	h := newHarness()
	h.inner.reply = Reply{Reply: "Answer.", Type: "answer", Sources: nil}
	h.ask(t, qOriginal)
	if len(h.store.entries) != 1 || string(h.store.entries[0].sources) != "[]" {
		t.Fatalf("stored sources = %q, want []", h.store.entries[0].sources)
	}
}

func TestCacheInnerErrorIsReturnedAndNotCached(t *testing.T) {
	h := newHarness()
	boom := errors.New("model unavailable")
	h.inner.err = boom
	_, err := h.cache.Handle(context.Background(), testBot().ID, "session-1", qOriginal)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if h.store.inserts != 0 {
		t.Fatal("an errored reply was cached")
	}
}

func TestCacheBypassesGreetingAndSmalltalk(t *testing.T) {
	for _, msg := range []string{"hello", "Good morning", "thanks", "bye"} {
		t.Run(msg, func(t *testing.T) {
			h := newHarness()
			h.ask(t, msg)
			if h.inner.handleCalls != 1 {
				t.Fatalf("inner calls = %d, want 1", h.inner.handleCalls)
			}
			if h.embedder.calls != 0 || h.store.searches != 0 || h.store.inserts != 0 {
				t.Fatalf("cache touched for %q: embed=%d search=%d insert=%d",
					msg, h.embedder.calls, h.store.searches, h.store.inserts)
			}
		})
	}
}

func TestCacheMatchesContextDependentFollowUpUsingHistory(t *testing.T) {
	h := newHarness()
	h.history.history = []Message{
		{Role: "user", Content: "What are your opening hours?"},
		{Role: "assistant", Content: "We are open 9 to 5."},
	}
	// A raw match for "and on weekends?" is unsafe across conversations. The
	// cache should compare the combined prior question and follow-up instead.
	h.embedder.vectors["and on weekends?"] = vecQuery
	h.store.seed(vecQuery, "Cached answer for someone else's conversation.", testBot().ConfigVersion, time.Minute)

	reply := h.ask(t, "and on weekends?")
	if reply.Type == "cached" {
		t.Fatal("a follow-up question was answered from the cache")
	}
	if h.inner.handleCalls != 1 {
		t.Fatalf("inner calls = %d, want 1", h.inner.handleCalls)
	}
	if h.embedder.calls != 1 || h.store.searches != 1 || h.store.inserts != 1 {
		t.Fatalf("contextual cache flow: embed=%d search=%d insert=%d, want 1/1/1",
			h.embedder.calls, h.store.searches, h.store.inserts)
	}
}

func TestCacheShortQuestionWithEmptyHistoryIsStandalone(t *testing.T) {
	h := newHarness()
	h.embedder.vectors["pricing?"] = vecQuery
	h.store.seed(vecQuery, "Cached pricing answer.", testBot().ConfigVersion, time.Minute)
	if reply := h.ask(t, "pricing?"); reply.Type != "cached" {
		t.Fatalf("type = %q, want cached (no history, so not a follow-up)", reply.Type)
	}
}

func TestCacheLongQuestionIsStandaloneEvenWithHistory(t *testing.T) {
	h := newHarness()
	h.history.history = []Message{{Role: "user", Content: "Something earlier"}}
	// qOriginal has 6 words; use a clearly longer, self-contained question.
	long := "How do I reset my password if I no longer have access to my email?"
	h.embedder.vectors[long] = vecQuery
	h.store.seed(vecQuery, "Cached long answer.", testBot().ConfigVersion, time.Minute)

	if reply := h.ask(t, long); reply.Type != "cached" {
		t.Fatalf("type = %q, want cached (retrieval treats long messages as standalone too)", reply.Type)
	}
	if h.history.loads != 0 {
		t.Fatalf("history loaded %d times for a long message, want 0", h.history.loads)
	}
}

func TestCacheBypassesWhenHistoryCannotBeLoaded(t *testing.T) {
	h := newHarness()
	h.history.err = errors.New("history unavailable")
	message := "and what about password resets?"
	h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)

	if reply := h.ask(t, message); reply.Type == "cached" {
		t.Fatal("served from cache although follow-up status could not be determined")
	}
	if h.inner.handleCalls != 1 || h.embedder.calls != 0 {
		t.Fatalf("inner=%d embed=%d, want 1/0", h.inner.handleCalls, h.embedder.calls)
	}
}

func TestCacheWithoutHistoryStoreTreatsEverythingAsStandalone(t *testing.T) {
	h := newHarness()
	h.cache.history = nil
	h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)
	if reply := h.ask(t, qOriginal); reply.Type != "cached" {
		t.Fatalf("type = %q, want cached", reply.Type)
	}
}

func TestCacheConfigVersionChangeInvalidates(t *testing.T) {
	h := newHarness()
	stale := testBot().ConfigVersion - 1
	h.store.seed(vecQuery, "Answer from the old configuration.", stale, time.Minute)

	reply := h.ask(t, qOriginal)
	if reply.Type == "cached" {
		t.Fatal("answer from an older config version was served")
	}
	if h.inner.handleCalls != 1 {
		t.Fatalf("inner calls = %d, want 1", h.inner.handleCalls)
	}
	if len(h.store.entries) != 1 || h.store.entries[0].version != testBot().ConfigVersion {
		t.Fatalf("stale entry not pruned / new entry missing: %+v", h.store.entries)
	}
}

func TestCacheTTL(t *testing.T) {
	t.Run("expired entry is ignored and pruned", func(t *testing.T) {
		h := newHarness(WithTTL(24 * time.Hour))
		h.store.seed(vecQuery, "Old answer.", testBot().ConfigVersion, 48*time.Hour)
		if reply := h.ask(t, qOriginal); reply.Type == "cached" {
			t.Fatal("expired entry was served")
		}
		if len(h.store.entries) != 1 || h.store.entries[0].reply == "Old answer." {
			t.Fatalf("expired entry not pruned: %+v", h.store.entries)
		}
	})
	t.Run("entry inside the TTL is served", func(t *testing.T) {
		h := newHarness(WithTTL(time.Hour))
		h.store.seed(vecQuery, "Fresh answer.", testBot().ConfigVersion, 30*time.Minute)
		if reply := h.ask(t, qOriginal); reply.Type != "cached" {
			t.Fatalf("type = %q, want cached", reply.Type)
		}
	})
	t.Run("zero TTL disables expiry", func(t *testing.T) {
		h := newHarness(WithTTL(0))
		h.store.seed(vecQuery, "Ancient answer.", testBot().ConfigVersion, 10*365*24*time.Hour)
		if reply := h.ask(t, qOriginal); reply.Type != "cached" {
			t.Fatalf("type = %q, want cached", reply.Type)
		}
	})
}

func TestCacheIsScopedToBot(t *testing.T) {
	h := newHarness()
	other := pgtype.UUID{Bytes: [16]byte(uuid.MustParse("00000000-0000-0000-0000-0000000000ff")), Valid: true}
	h.store.entries = append(h.store.entries, fakeCacheEntry{
		botID: other, vec: vecQuery, reply: "Another tenant's answer.", sources: []byte(`[]`),
		version: testBot().ConfigVersion, created: h.clock,
	})
	if reply := h.ask(t, qOriginal); reply.Type == "cached" {
		t.Fatal("served another bot's cached answer")
	}
	if len(h.store.entries) != 2 {
		t.Fatalf("pruning must not touch other bots' entries, have %d entries", len(h.store.entries))
	}
}

func TestCacheFallsThroughOnInfrastructureFailures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*cacheHarness)
	}{
		{"embedding failure", func(h *cacheHarness) { h.embedder.err = errors.New("ollama down") }},
		{"lookup failure", func(h *cacheHarness) { h.store.searchErr = errors.New("db down") }},
		{"insert failure", func(h *cacheHarness) { h.store.insertErr = errors.New("db down") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			tt.setup(h)
			reply := h.ask(t, qOriginal)
			if reply.Type != "answer" || reply.Reply != "Reset it from Settings." {
				t.Fatalf("reply = %+v, want the inner answer", reply)
			}
			if h.inner.handleCalls != 1 {
				t.Fatalf("inner calls = %d, want 1", h.inner.handleCalls)
			}
		})
	}
}

func TestCacheDelegatesWhenBotCannotBeLoaded(t *testing.T) {
	h := newHarness()
	h.cache.bots = mockBotStore{err: ErrBotNotFound}
	// The inner service owns error reporting; the cache must not mask or
	// replace it, so it simply delegates.
	_, _ = h.cache.Handle(context.Background(), testBot().ID, "session-1", qOriginal)
	if h.inner.handleCalls != 1 || h.embedder.calls != 0 {
		t.Fatalf("inner=%d embed=%d, want 1/0", h.inner.handleCalls, h.embedder.calls)
	}
}

func TestCacheDelegatesInvalidRequests(t *testing.T) {
	tests := []struct{ name, bot, session, message string }{
		{"empty bot", "", "s", qOriginal},
		{"empty session", testBot().ID, "  ", qOriginal},
		{"empty message", testBot().ID, "s", "   "},
		{"malformed bot id", "not-a-uuid", "s", qOriginal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			_, _ = h.cache.Handle(context.Background(), tt.bot, tt.session, tt.message)
			if h.inner.handleCalls != 1 || h.embedder.calls != 0 {
				t.Fatalf("inner=%d embed=%d, want 1/0", h.inner.handleCalls, h.embedder.calls)
			}
		})
	}
}

func TestCacheDelegatesMisconfiguredBot(t *testing.T) {
	h := newHarness()
	bot := testBot()
	bot.OutOfScopeReply = ""
	h.cache.bots = mockBotStore{bot: bot}
	h.store.seed(vecQuery, "Cached answer.", bot.ConfigVersion, time.Minute)
	if reply := h.ask(t, qOriginal); reply.Type == "cached" {
		t.Fatal("cache served a bot that the inner service would reject")
	}
}

func TestCacheDiscardsEntryWithUnreadableSources(t *testing.T) {
	h := newHarness()
	h.store.entries = append(h.store.entries, fakeCacheEntry{
		botID: testBotUUID(), vec: vecQuery, reply: "Corrupt.", sources: []byte(`{not json`),
		version: testBot().ConfigVersion, created: h.clock,
	})
	if reply := h.ask(t, qOriginal); reply.Type == "cached" {
		t.Fatal("served an entry whose sources could not be decoded")
	}
}

func TestCacheNullSourcesBecomeEmptySlice(t *testing.T) {
	h := newHarness()
	h.store.entries = append(h.store.entries, fakeCacheEntry{
		botID: testBotUUID(), vec: vecQuery, reply: "Answer.", sources: []byte(`null`),
		version: testBot().ConfigVersion, created: h.clock,
	})
	reply := h.ask(t, qOriginal)
	if reply.Type != "cached" || reply.Sources == nil || len(reply.Sources) != 0 {
		t.Fatalf("reply = %+v, want cached with non-nil empty sources", reply)
	}
}

// ---- HandleStream ----------------------------------------------------------

func (h *cacheHarness) stream(t *testing.T, ctx context.Context, message string) <-chan StreamEvent {
	t.Helper()
	ch, err := h.cache.HandleStream(ctx, testBot().ID, "session-1", message)
	if err != nil {
		t.Fatalf("HandleStream: %v", err)
	}
	return ch
}

func TestStreamHitIsServedFromCacheAndPersisted(t *testing.T) {
	h := newHarness()
	h.store.seed(vecQuery, "Cached answer.", testBot().ConfigVersion, time.Minute)

	events := collect(t, h.stream(t, context.Background(), qSimilar))
	if h.inner.streamCalls != 0 {
		t.Fatalf("inner stream calls = %d, want 0", h.inner.streamCalls)
	}
	if len(events) != 3 || events[0].Type != "token" || events[0].Content != "Cached answer." ||
		events[0].ReplyType != "cached" || events[2].Type != "done" || events[2].ReplyType != "cached" {
		t.Fatalf("events = %+v", events)
	}
	if len(h.persist.calls) != 1 || h.persist.calls[0].replyType != "cached" {
		t.Fatalf("persist calls = %+v", h.persist.calls)
	}
}

func TestStreamMissForwardsEventsAndCachesCompleteAnswer(t *testing.T) {
	h := newHarness()
	h.inner.streamEvents = answerStream()

	events := collect(t, h.stream(t, context.Background(), qOriginal))
	if len(events) != 4 {
		t.Fatalf("forwarded %d events, want 4: %+v", len(events), events)
	}
	if len(h.store.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(h.store.entries))
	}
	entry := h.store.entries[0]
	if entry.reply != "Reset it from Settings." || entry.version != testBot().ConfigVersion {
		t.Fatalf("entry = %+v", entry)
	}

	// The next similar question is now a hit.
	again := collect(t, h.stream(t, context.Background(), qSimilar))
	if again[0].ReplyType != "cached" || h.inner.streamCalls != 1 {
		t.Fatalf("second stream not served from cache: %+v (inner calls %d)", again, h.inner.streamCalls)
	}
}

func TestStreamDoesNotCacheErroredOrNonAnswerStreams(t *testing.T) {
	tests := []struct {
		name   string
		events []StreamEvent
	}{
		{"error after tokens", []StreamEvent{
			{Type: "token", Content: "partial", ReplyType: "answer"},
			{Type: "error", Err: errors.New("provider failed")},
		}},
		{"fallback reply", []StreamEvent{
			{Type: "token", Content: "I cannot answer that.", ReplyType: "fallback"},
			{Type: "sources", Sources: []Source{}, ReplyType: "fallback"},
			{Type: "done", ReplyType: "fallback"},
		}},
		{"done without any text", []StreamEvent{
			{Type: "done", ReplyType: "answer"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness()
			h.inner.streamEvents = tt.events
			collect(t, h.stream(t, context.Background(), qOriginal))
			if h.store.inserts != 0 {
				t.Fatalf("inserts = %d, want 0", h.store.inserts)
			}
		})
	}
}

func TestStreamInnerStartErrorIsReturned(t *testing.T) {
	h := newHarness()
	boom := errors.New("cannot start")
	h.inner.streamErr = boom
	if _, err := h.cache.HandleStream(context.Background(), testBot().ID, "session-1", qOriginal); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

func TestStreamBypassesGreetingAndUsesContextForFollowUp(t *testing.T) {
	h := newHarness()
	h.inner.streamEvents = answerStream()
	collect(t, h.stream(t, context.Background(), "hello"))
	if h.inner.streamCalls != 1 || h.embedder.calls != 0 {
		t.Fatalf("greeting: inner=%d embed=%d, want 1/0", h.inner.streamCalls, h.embedder.calls)
	}

	h.history.history = []Message{{Role: "user", Content: "What are your opening hours?"}}
	collect(t, h.stream(t, context.Background(), "and on weekends?"))
	if h.inner.streamCalls != 2 || h.embedder.calls != 1 || h.store.inserts != 1 {
		t.Fatalf("follow-up: inner=%d embed=%d inserts=%d, want 2/1/1",
			h.inner.streamCalls, h.embedder.calls, h.store.inserts)
	}
}

// If the client disconnects mid-stream the cache must still drain the inner
// producer (otherwise it blocks forever on its next send) and must still be
// able to write the finished answer, i.e. the write must not use the already
// cancelled request context.
func TestStreamClientDisconnectDoesNotLeakOrLoseTheWrite(t *testing.T) {
	h := newHarness()
	h.inner.streamEvents = answerStream()

	ctx, cancel := context.WithCancel(context.Background())
	out := h.stream(t, ctx, qOriginal)
	cancel() // client gone; nobody reads out yet

	waitClosed(t, h.inner.streamDone, "inner producer (it would block forever if the cache stopped draining)")
	for range out { // let the cache goroutine finish; the buffer means it never needed a reader
	}

	if h.store.inserts != 1 {
		t.Fatalf("inserts = %d, want 1 (the complete answer should still be cached)", h.store.inserts)
	}
	if h.store.lastInsertCtxErr != nil {
		t.Fatalf("cache write used a cancelled context: %v", h.store.lastInsertCtxErr)
	}
}

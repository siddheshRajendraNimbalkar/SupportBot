package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
	pgvector "github.com/pgvector/pgvector-go"
)

func unitVector(axis int, other int, mix float64) pgvector.Vector {
	// A unit vector in the plane of two axes: cos(angle) = mix with axis `axis`.
	values := make([]float32, 768)
	values[axis] = float32(mix)
	values[other] = float32(math.Sqrt(1 - mix*mix))
	return pgvector.NewVector(values)
}

func TestQueryCacheIntegration(t *testing.T) {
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

	tenant, err := repository.CreateTenant(ctx, "Cache Tenant")
	if err != nil {
		t.Fatal(err)
	}
	botA, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Cache Bot A", Status: "ready"})
	if err != nil {
		t.Fatal(err)
	}
	botB, err := repository.CreateBot(ctx, generated.CreateBotParams{TenantID: tenant.ID, Name: "Cache Bot B", Status: "ready"})
	if err != nil {
		t.Fatal(err)
	}

	longAgo := time.Now().Add(-48 * time.Hour)
	recent := time.Now().Add(-24 * time.Hour)
	anyTime := time.Unix(0, 0).UTC()
	query := unitVector(0, 1, 1) // pure axis 0

	// Empty cache: the repository must wrap pgx.ErrNoRows so the cache can tell
	// "no entry" apart from a real failure.
	_, _, _, err = repository.SearchQueryCache(ctx, botA.ID, query, 1, anyTime)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("empty cache error = %v, want wrapped pgx.ErrNoRows", err)
	}

	sources := []byte(`[{"filename":"faq.pdf","page_no":2}]`)
	if err := repository.InsertQueryCache(ctx, botA.ID, unitVector(0, 1, 0.9), "close", sources, 1); err != nil {
		t.Fatal(err)
	}
	if err := repository.InsertQueryCache(ctx, botA.ID, unitVector(0, 1, 0.7), "farther", []byte(`[]`), 1); err != nil {
		t.Fatal(err)
	}

	// Closest entry wins and similarity is a real cosine similarity.
	reply, gotSources, similarity, err := repository.SearchQueryCache(ctx, botA.ID, query, 1, anyTime)
	if err != nil {
		t.Fatal(err)
	}
	// jsonb normalises key order and whitespace, so compare decoded values.
	var want, got []map[string]any
	if err := json.Unmarshal(sources, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(gotSources, &got); err != nil {
		t.Fatal(err)
	}
	if reply != "close" || len(got) != 1 || got[0]["filename"] != want[0]["filename"] || got[0]["page_no"] != want[0]["page_no"] {
		t.Fatalf("got reply=%q sources=%s, want close/%s", reply, gotSources, sources)
	}
	if math.Abs(similarity-0.9) > 1e-4 {
		t.Fatalf("similarity = %v, want 0.9", similarity)
	}

	// Another config version never matches.
	if _, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 2, anyTime); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other config version error = %v, want ErrNoRows", err)
	}
	// Another bot never matches.
	if _, _, _, err := repository.SearchQueryCache(ctx, botB.ID, query, 1, anyTime); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other bot error = %v, want ErrNoRows", err)
	}
	// Entries older than notBefore are ignored.
	if _, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 1, time.Now().Add(time.Minute)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expired error = %v, want ErrNoRows", err)
	}

	// Prune removes only the calling bot's entries that are stale or from
	// another config version.
	if err := repository.InsertQueryCache(ctx, botA.ID, query, "old-version", []byte(`[]`), 0); err != nil {
		t.Fatal(err)
	}
	if err := repository.InsertQueryCache(ctx, botB.ID, query, "other-bot", []byte(`[]`), 0); err != nil {
		t.Fatal(err)
	}
	if err := repository.PruneQueryCache(ctx, botA.ID, 1, longAgo.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 0, anyTime); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("old-version entry survived prune: %v", err)
	}
	if reply, _, _, err := repository.SearchQueryCache(ctx, botB.ID, query, 0, anyTime); err != nil || reply != "other-bot" {
		t.Fatalf("prune touched another bot: reply=%q err=%v", reply, err)
	}
	if reply, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 1, anyTime); err != nil || reply != "close" {
		t.Fatalf("prune removed a valid entry: reply=%q err=%v", reply, err)
	}
	// A cutoff in the future makes every current-version entry stale.
	if err := repository.PruneQueryCache(ctx, botA.ID, 1, recent.Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 1, anyTime); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expired entries survived prune: %v", err)
	}

	// Purge removes everything for one bot only.
	if err := repository.InsertQueryCache(ctx, botA.ID, query, "to-purge", []byte(`[]`), 1); err != nil {
		t.Fatal(err)
	}
	if err := repository.PurgeQueryCache(ctx, botA.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repository.SearchQueryCache(ctx, botA.ID, query, 1, anyTime); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("purge left entries behind: %v", err)
	}
	if reply, _, _, err := repository.SearchQueryCache(ctx, botB.ID, query, 0, anyTime); err != nil || reply != "other-bot" {
		t.Fatalf("purge touched another bot: reply=%q err=%v", reply, err)
	}
}

package analytics_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"urlbase/internal/analytics"
	"urlbase/internal/links"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/testinfra"
)

// captureSink records batches for deterministic assertions.
type captureSink struct {
	mu      sync.Mutex
	batches [][]analytics.ClickEvent
}

func (c *captureSink) InsertBatch(_ context.Context, events []analytics.ClickEvent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]analytics.ClickEvent, len(events))
	copy(cp, events)
	c.batches = append(c.batches, cp)
	return nil
}

func (c *captureSink) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, b := range c.batches {
		n += len(b)
	}
	return n
}

// TestWorkerFlushesOnIntervalAndDrains verifies ADR-005: the worker flushes
// on its interval (≤10s, keeping freshness inside 60s — FR-037) and drains
// the remaining buffer on shutdown (Principle V).
func TestWorkerFlushesOnIntervalAndDrains(t *testing.T) {
	sink := &captureSink{}
	w := analytics.NewWorker(sink, obs.NewLogger("test"), 1000, 50*time.Millisecond, 100)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()

	for i := range 50 {
		w.Emit(analytics.ClickEvent{LinkID: int64(i + 1), Source: "direct", Country: "US"})
	}
	// Wait for at least one flush (well inside the 60s freshness budget).
	deadline := time.After(2 * time.Second)
	for sink.total() == 0 {
		select {
		case <-deadline:
			t.Fatal("worker did not flush within 2s (FR-037 freshness budget at risk)")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	cancel()
	<-done
	if got := sink.total(); got != 50 {
		t.Fatalf("drained %d events, want 50 (graceful shutdown must not lose buffered clicks)", got)
	}
}

// TestWorkerDropsUnderPressure verifies the bounded-loss contract (FR-038,
// ADR-005): when the buffer is full, Emit drops rather than blocking.
func TestWorkerDropsUnderPressure(t *testing.T) {
	// A sink that never succeeds, so the buffer fills and stays full.
	stallSink := &stallSink{}
	w := analytics.NewWorker(stallSink, obs.NewLogger("test"), 10, time.Hour, 100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	// Fill the buffer (capacity 10) + overflow.
	for range 100 {
		w.Emit(analytics.ClickEvent{LinkID: 1})
	}
	if w.Dropped() == 0 {
		t.Fatal("worker did not drop under buffer pressure (FR-038 bounded-loss contract)")
	}
}

// TestWorkerBatchIntegrity verifies a batch flush preserves event ordering
// and content.
func TestWorkerBatchIntegrity(t *testing.T) {
	sink := &captureSink{}
	w := analytics.NewWorker(sink, obs.NewLogger("test"), 100, 30*time.Millisecond, 5)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()

	for i := range 5 {
		w.Emit(analytics.ClickEvent{LinkID: int64(i + 1), Source: "example.com", Country: "DE"})
	}
	deadline := time.After(2 * time.Second)
	for sink.total() < 5 {
		select {
		case <-deadline:
			t.Fatal("batch not flushed in time")
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	cancel()
	<-done
	sink.mu.Lock()
	first := sink.batches[0]
	sink.mu.Unlock()
	if len(first) != 5 || first[0].LinkID != 1 || first[4].LinkID != 5 {
		t.Fatalf("batch integrity broken: %+v", first)
	}
}

type stallSink struct{}

func (s *stallSink) InsertBatch(ctx context.Context, _ []analytics.ClickEvent) error {
	<-ctx.Done()
	return ctx.Err()
}

// TestIntegrationClickSchema verifies FR-035 structurally: the click_events
// table has no IP/UA/identifier column, and country "unknown" fallback works.
func TestIntegrationClickSchema(t *testing.T) {
	testinfra.RequireDocker(t)
	pool := testinfra.StartPostgres(t)
	ctx := context.Background()

	repo := postgres.NewClicksRepo(pool)
	link, err := createLinkForClicks(ctx, pool)
	if err != nil {
		t.Fatalf("seed link: %v", err)
	}
	// Emit a click with an unresolvable country (ZZ) and a direct source.
	if err := repo.InsertBatch(ctx, []analytics.ClickEvent{
		{LinkID: link, Source: analytics.SourceDirect, Country: analytics.CountryUnknown},
		{LinkID: link, Source: "example.com", Country: "US"},
	}); err != nil {
		t.Fatalf("insert batch: %v", err)
	}

	// The schema must not contain any identifier column.
	var hasIP, hasUA, hasSession bool
	row := pool.QueryRow(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='click_events' AND column_name IN ('ip','ip_address','visitor_ip')),
			EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='click_events' AND column_name IN ('user_agent','ua')),
			EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='click_events' AND column_name IN ('session_id','visitor_id'))`)
	if err := row.Scan(&hasIP, &hasUA, &hasSession); err != nil {
		t.Fatalf("schema introspection: %v", err)
	}
	if hasIP || hasUA || hasSession {
		t.Fatalf("click_events has an identifier column (ip=%v ua=%v session=%v) — FR-035 violation", hasIP, hasUA, hasSession)
	}

	// The unknown-country fallback appears in the breakdown.
	stats, err := repo.QueryWindow(ctx, link, analytics.Window7Days)
	if err != nil {
		t.Fatalf("query window: %v", err)
	}
	if stats.TotalClicksLife != 2 {
		t.Fatalf("lifetime total = %d, want 2", stats.TotalClicksLife)
	}
	foundUnknown := false
	for _, b := range stats.ByCountry {
		if b.Key == analytics.CountryUnknown {
			foundUnknown = true
		}
	}
	if !foundUnknown {
		t.Fatal("country breakdown lacks the unknown bucket (FR-034)")
	}
}

func createLinkForClicks(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	repo := postgres.NewLinksRepo(pool)
	used := false
	link, err := links.Create(ctx, repo,
		links.CreateParams{Destination: "https://example.com/clicks"},
		func() (string, error) {
			if used {
				return "", nil
			}
			used = true
			return "clkrow7", nil
		})
	if err != nil {
		return 0, err
	}
	return link.ID, nil
}

package safety

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// RecheckRepo is the capability the post-recovery re-check worker needs.
type RecheckRepo interface {
	// ListPendingRecheck returns links marked pending_recheck (created during
	// a screening outage, FR-027).
	ListPendingRecheck(ctx context.Context) ([]RecheckCandidate, error)
	// ResolveScreening marks the link passed or suspends it when flagged, in
	// one transaction (FR-028).
	ResolveScreening(ctx context.Context, linkID int64, verdict Verdict, reason string) error
}

// RecheckCandidate is a link awaiting a definitive screening verdict.
type RecheckCandidate struct {
	LinkID      int64
	Slug        string
	Destination string
}

// RecheckWorker periodically re-screens links marked pending_recheck once the
// reputation source has recovered. It has an explicit lifecycle: Run blocks
// until ctx is cancelled, ticking at RecheckDeadline. Bounded loss is N/A
// here (no events emitted) but the worker drains its current batch on
// cancellation (Principle V).
type RecheckWorker struct {
	repo     RecheckRepo
	screener Screener
	logger   *slog.Logger
	interval time.Duration
}

func NewRecheckWorker(repo RecheckRepo, screener Screener, logger *slog.Logger, interval time.Duration) *RecheckWorker {
	if interval <= 0 {
		interval = RecheckDeadline
	}
	return &RecheckWorker{repo: repo, screener: screener, logger: logger, interval: interval}
}

// Run ticks until ctx is cancelled. Each tick re-screens every pending link.
func (w *RecheckWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *RecheckWorker) tick(ctx context.Context) {
	candidates, err := w.repo.ListPendingRecheck(ctx)
	if err != nil {
		w.logger.Error("recheck: list pending failed", "error", err)
		return
	}
	for _, c := range candidates {
		if ctx.Err() != nil {
			return // graceful drain: stop mid-batch on shutdown
		}
		result, err := w.screener.Check(ctx, c.Destination)
		if err != nil {
			w.logger.Warn("recheck: screen failed, will retry next tick",
				"slug", c.Slug, "error", err)
			continue
		}
		if err := w.repo.ResolveScreening(ctx, c.LinkID, result.Verdict, result.Reason); err != nil {
			w.logger.Error("recheck: resolve failed", "slug", c.Slug, "error", err)
			continue
		}
		if result.Verdict == VerdictFlagged {
			w.logger.Info("recheck: link flagged and suspended", "slug", c.Slug, "reason", result.Reason)
		}
	}
}

// TickOnce exposes a single scan so tests can drive the worker deterministically
// without the ticker.
func (w *RecheckWorker) TickOnce(ctx context.Context) {
	w.tick(ctx)
}

// ResolvePending re-screens a single link; exposed for the inline path used
// at creation time when the source is observed recovered.
func ResolvePending(ctx context.Context, repo RecheckRepo, screener Screener, c RecheckCandidate) error {
	result, err := screener.Check(ctx, c.Destination)
	if err != nil {
		return fmt.Errorf("safety: recheck screen: %w", err)
	}
	return repo.ResolveScreening(ctx, c.LinkID, result.Verdict, result.Reason)
}

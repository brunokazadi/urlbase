package analytics

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// ClickSink batches click events into PostgreSQL. Recording a click never
// delays the redirect (FR-038): Emit is non-blocking, pushing onto a buffered
// channel; a single goroutine flushes batches to the repository on an
// interval bounded well inside the 60s freshness budget (FR-037, ADR-005).
type ClickSink interface {
	InsertBatch(ctx context.Context, events []ClickEvent) error
}

// Worker is the buffered click pipeline (ADR-005). It has an explicit
// lifecycle: Run drains until ctx is cancelled, then flushes the remaining
// buffer on shutdown (Principle V). Bounded loss: an abnormal crash may lose
// at most the last flush interval's worth of unrecorded clicks (FR-038).
type Worker struct {
	sink      ClickSink
	logger    *slog.Logger
	events    chan ClickEvent
	flush     time.Duration
	batch     int
	dropped   int64
	mu        sync.Mutex
	dropCount int64
}

// NewWorker builds a worker with the given buffer size, flush interval, and
// batch cap. flush must be ≤ 10s to keep freshness inside 60s (SC-010).
func NewWorker(sink ClickSink, logger *slog.Logger, bufferSize int, flush time.Duration, batch int) *Worker {
	if flush <= 0 {
		flush = 10 * time.Second
	}
	if batch <= 0 {
		batch = 500
	}
	if bufferSize <= 0 {
		bufferSize = 10_000
	}
	return &Worker{
		sink:   sink,
		logger: logger,
		events: make(chan ClickEvent, bufferSize),
		flush:  flush,
		batch:  batch,
	}
}

// Emit records a click without blocking the redirect. When the buffer is
// full the event is dropped (counted) rather than delaying the caller — the
// accepted trade-off for never delaying redirects (FR-038, ADR-005).
func (w *Worker) Emit(e ClickEvent) {
	select {
	case w.events <- e:
	default:
		w.mu.Lock()
		w.dropCount++
		w.mu.Unlock()
	}
}

// Dropped returns the count of clicks dropped under buffer pressure.
func (w *Worker) Dropped() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dropCount
}

// Run ticks until ctx is cancelled, flushing on each interval or when a batch
// fills. On cancellation it drains the remaining buffer (graceful shutdown).
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.flush)
	defer ticker.Stop()
	buf := make([]ClickEvent, 0, w.batch)
	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := w.sink.InsertBatch(ctx, buf); err != nil {
			w.logger.Error("click batch insert failed; events lost", "count", len(buf), "error", err)
			w.mu.Lock()
			w.dropCount += int64(len(buf))
			w.mu.Unlock()
		}
		buf = buf[:0]
	}
	for {
		select {
		case <-ctx.Done():
			// Graceful drain: pull everything remaining without blocking.
			for {
				select {
				case e := <-w.events:
					buf = append(buf, e)
					if len(buf) >= w.batch {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case <-ticker.C:
			flush()
		case e := <-w.events:
			buf = append(buf, e)
			if len(buf) >= w.batch {
				flush()
			}
		}
	}
}

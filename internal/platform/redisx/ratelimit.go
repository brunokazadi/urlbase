package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// SlidingWindow is a per-key sliding-window rate limiter (R5). Keys carry a
// TTL sized to the window so visitor addresses are transient operational
// data (FR-010): once quiet for a window, the key is gone.
type SlidingWindow struct {
	rdb    *redis.Client
	prefix string
	limit  int
	window time.Duration
}

func NewSlidingWindow(rdb *redis.Client, prefix string, limit int, window time.Duration) *SlidingWindow {
	return &SlidingWindow{rdb: rdb, prefix: prefix, limit: limit, window: window}
}

// Allow records an event for key if under the limit. When denied it returns
// the exact wait until the oldest in-window event ages out — the honest
// "retry after X" the spec demands (FR-010).
func (l *SlidingWindow) Allow(ctx context.Context, key string, now time.Time) (bool, time.Duration, error) {
	rkey := l.prefix + ":" + key
	windowStart := now.Add(-l.window)

	pipe := l.rdb.TxPipeline()
	pipe.ZRemRangeByScore(ctx, rkey, "-inf", formatScore(windowStart))
	countCmd := pipe.ZCard(ctx, rkey)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, 0, fmt.Errorf("redisx: rate limit count: %w", err)
	}

	if countCmd.Val() < int64(l.limit) {
		var nonce [4]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return false, 0, fmt.Errorf("redisx: rate limit nonce: %w", err)
		}
		member := strconv.FormatInt(now.UnixNano(), 10) + "-" + hex.EncodeToString(nonce[:])
		pipe = l.rdb.TxPipeline()
		pipe.ZAdd(ctx, rkey, redis.Z{Score: score(now), Member: member})
		pipe.Expire(ctx, rkey, l.window)
		if _, err := pipe.Exec(ctx); err != nil {
			return false, 0, fmt.Errorf("redisx: rate limit record: %w", err)
		}
		return true, 0, nil
	}

	oldest, err := l.rdb.ZRangeWithScores(ctx, rkey, 0, 0).Result()
	if err != nil {
		return false, 0, fmt.Errorf("redisx: rate limit oldest: %w", err)
	}
	retryAfter := l.window
	if len(oldest) == 1 {
		oldestAt := time.Unix(0, int64(oldest[0].Score))
		retryAfter = oldestAt.Add(l.window).Sub(now)
		if retryAfter < 0 {
			retryAfter = 0
		}
	}
	// Keep the TTL fresh so the key still ages out after the last activity.
	_ = l.rdb.Expire(ctx, rkey, l.window).Err()
	return false, retryAfter, nil
}

func score(t time.Time) float64 {
	return float64(t.UnixNano())
}

func formatScore(t time.Time) string {
	return strconv.FormatFloat(score(t), 'f', -1, 64)
}

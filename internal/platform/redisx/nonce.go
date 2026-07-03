package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// NonceStore issues single-use, short-lived nonces (OAuth state, R13).
type NonceStore struct {
	rdb    *redis.Client
	prefix string
	ttl    time.Duration
}

func NewNonceStore(rdb *redis.Client, prefix string, ttl time.Duration) *NonceStore {
	return &NonceStore{rdb: rdb, prefix: prefix, ttl: ttl}
}

// Issue mints a nonce bound to a value (e.g. the provider name).
func (n *NonceStore) Issue(ctx context.Context, value string) (string, error) {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("redisx: nonce entropy: %w", err)
	}
	nonce := hex.EncodeToString(buf[:])
	if err := n.rdb.Set(ctx, n.prefix+":"+nonce, value, n.ttl).Err(); err != nil {
		return "", fmt.Errorf("redisx: store nonce: %w", err)
	}
	return nonce, nil
}

// Consume atomically retrieves and deletes a nonce; ok is false for unknown,
// expired, or replayed nonces.
func (n *NonceStore) Consume(ctx context.Context, nonce string) (string, bool, error) {
	val, err := n.rdb.GetDel(ctx, n.prefix+":"+nonce).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("redisx: consume nonce: %w", err)
	}
	return val, true, nil
}

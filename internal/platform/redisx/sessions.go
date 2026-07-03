package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// SessionStore holds opaque server-side sessions in Redis (ADR-006): account
// deletion and operator bans require immediate revocation, which stateless
// tokens cannot provide. A per-account index enables revoke-all.
type SessionStore struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewSessionStore(rdb *redis.Client, ttl time.Duration) *SessionStore {
	return &SessionStore{rdb: rdb, ttl: ttl}
}

func sessionKey(token string) string { return "session:" + token }
func accountSetKey(accountID int64) string {
	return "account_sessions:" + strconv.FormatInt(accountID, 10)
}

// Create mints an unguessable opaque token for the account.
func (s *SessionStore) Create(ctx context.Context, accountID int64) (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("redisx: session entropy: %w", err)
	}
	token := hex.EncodeToString(buf[:])

	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, sessionKey(token), accountID, s.ttl)
	pipe.SAdd(ctx, accountSetKey(accountID), token)
	pipe.Expire(ctx, accountSetKey(accountID), s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", fmt.Errorf("redisx: create session: %w", err)
	}
	return token, nil
}

// Get resolves a token and refreshes its TTL (rolling 30-day inactivity
// expiry, FR-042).
func (s *SessionStore) Get(ctx context.Context, token string) (int64, bool, error) {
	val, err := s.rdb.Get(ctx, sessionKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("redisx: get session: %w", err)
	}
	accountID, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("redisx: corrupt session value: %w", err)
	}
	pipe := s.rdb.TxPipeline()
	pipe.Expire(ctx, sessionKey(token), s.ttl)
	pipe.Expire(ctx, accountSetKey(accountID), s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, false, fmt.Errorf("redisx: refresh session: %w", err)
	}
	return accountID, true, nil
}

// Revoke ends a single session (sign-out, FR-042).
func (s *SessionStore) Revoke(ctx context.Context, token string) error {
	val, err := s.rdb.Get(ctx, sessionKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("redisx: revoke lookup: %w", err)
	}
	pipe := s.rdb.TxPipeline()
	if accountID, parseErr := strconv.ParseInt(val, 10, 64); parseErr == nil {
		pipe.SRem(ctx, accountSetKey(accountID), token)
	}
	pipe.Del(ctx, sessionKey(token))
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redisx: revoke session: %w", err)
	}
	return nil
}

// RevokeAll ends every session of an account — the teeth behind account
// deletion (FR-020) and operator disabling (FR-032).
func (s *SessionStore) RevokeAll(ctx context.Context, accountID int64) error {
	tokens, err := s.rdb.SMembers(ctx, accountSetKey(accountID)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("redisx: list sessions: %w", err)
	}
	pipe := s.rdb.TxPipeline()
	for _, token := range tokens {
		pipe.Del(ctx, sessionKey(token))
	}
	pipe.Del(ctx, accountSetKey(accountID))
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redisx: revoke all sessions: %w", err)
	}
	return nil
}

/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/newcoze/newcoze/backend/infra/cache"
)

func sessionKey(hash string) string {
	return cache.FormatKey("session", hash)
}

func userSessionSetKey(userID int64) string {
	return cache.FormatKey("user_sessions", strconv.FormatInt(userID, 10))
}

type storedSession struct {
	UserID      int64 `json:"user_id"`
	CreatedAtMs int64 `json:"created_at_ms"`
	ExpiresAtMs int64 `json:"expires_at_ms"`
}

// SessionStore manages multi-device opaque sessions in Redis backed by SHA-256 token hashes.
// Disabling, deleting, or resetting a user's password immediately revokes all active tokens.
type SessionStore struct {
	rdb *redis.Client
}

func NewSessionStore(rdb *redis.Client) *SessionStore {
	return &SessionStore{rdb: rdb}
}

func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *SessionStore) Create(ctx context.Context, userID int64, ttl time.Duration) (token string, expiresAt time.Time, err error) {
	if s == nil || s.rdb == nil {
		return "", time.Time{}, errors.New("redis session store not initialized")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	hash := HashSessionToken(token)
	now := time.Now()
	expiresAt = now.Add(ttl)

	payload, err := json.Marshal(storedSession{
		UserID:      userID,
		CreatedAtMs: now.UnixMilli(),
		ExpiresAtMs: expiresAt.UnixMilli(),
	})
	if err != nil {
		return "", time.Time{}, err
	}

	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, sessionKey(hash), payload, ttl)
	setKey := userSessionSetKey(userID)
	pipe.SAdd(ctx, setKey, hash)
	pipe.Expire(ctx, setKey, ttl+time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func (s *SessionStore) Lookup(ctx context.Context, token string) (userID int64, tokenHash string, createdAt, expiresAt time.Time, ok bool, err error) {
	if s == nil || s.rdb == nil || token == "" {
		return 0, "", time.Time{}, time.Time{}, false, nil
	}
	hash := HashSessionToken(token)
	raw, err := s.rdb.Get(ctx, sessionKey(hash)).Bytes()
	if errors.Is(err, redis.Nil) {
		return 0, hash, time.Time{}, time.Time{}, false, nil
	}
	if err != nil {
		return 0, hash, time.Time{}, time.Time{}, false, err
	}
	var st storedSession
	if err := json.Unmarshal(raw, &st); err != nil {
		return 0, hash, time.Time{}, time.Time{}, false, nil
	}
	if st.ExpiresAtMs > 0 && time.Now().UnixMilli() > st.ExpiresAtMs {
		_ = s.RevokeByHash(ctx, st.UserID, hash)
		return 0, hash, time.Time{}, time.Time{}, false, nil
	}
	return st.UserID, hash, time.UnixMilli(st.CreatedAtMs), time.UnixMilli(st.ExpiresAtMs), true, nil
}

func (s *SessionStore) RevokeToken(ctx context.Context, token string) error {
	if s == nil || s.rdb == nil || token == "" {
		return nil
	}
	uid, hash, _, _, ok, err := s.Lookup(ctx, token)
	if err != nil || !ok {
		return err
	}
	return s.RevokeByHash(ctx, uid, hash)
}

func (s *SessionStore) RevokeByHash(ctx context.Context, userID int64, tokenHash string) error {
	if s == nil || s.rdb == nil || tokenHash == "" {
		return nil
	}
	pipe := s.rdb.Pipeline()
	pipe.Del(ctx, sessionKey(tokenHash))
	if userID > 0 {
		pipe.SRem(ctx, userSessionSetKey(userID), tokenHash)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (s *SessionStore) RevokeAllForUser(ctx context.Context, userID int64) error {
	if s == nil || s.rdb == nil || userID <= 0 {
		return nil
	}
	setKey := userSessionSetKey(userID)
	hashes, err := s.rdb.SMembers(ctx, setKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	keys := make([]string, 0, len(hashes)+1)
	for _, h := range hashes {
		keys = append(keys, sessionKey(h))
	}
	keys = append(keys, setKey)
	return s.rdb.Del(ctx, keys...).Err()
}

// HasActiveSession reports whether the user currently has at least one live session in Redis.
func (s *SessionStore) HasActiveSession(ctx context.Context, userID int64) (bool, error) {
	if s == nil || s.rdb == nil || userID <= 0 {
		return false, nil
	}
	n, err := s.rdb.SCard(ctx, userSessionSetKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

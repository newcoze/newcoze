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

package entity

import "strings"

const (
	ApiKeyStatusDisabled int16 = 0
	ApiKeyStatusActive   int16 = 1
	ApiKeyStatusRevoked  int16 = 2

	DefaultAPIKeyScope = "*"
)

// ApiKey is strictly bound to a single Space (never to a User).
type ApiKey struct {
	ID           int64    `json:"id,string"`
	SpaceID      int64    `json:"space_id,string"`
	Name         string   `json:"name"`
	KeyPrefix    string   `json:"key_prefix"`
	PlainKey     string   `json:"api_key,omitempty"` // populated strictly once on creation
	Scopes       []string `json:"scopes"`
	Status       int16    `json:"status"`
	ExpiredAtMs  int64    `json:"expired_at_ms"`
	LastUsedAtMs int64    `json:"last_used_at_ms"`
	CreatedBy    int64    `json:"created_by,string"`
	CreatedAtMs  int64    `json:"created_at_ms"`
	UpdatedAtMs  int64    `json:"updated_at_ms"`
}

// HasScope reports whether this API key grants the requested scope.
// Supports exact matches, "*" wildcard, and "<domain>:*" prefix wildcards.
func (k *ApiKey) HasScope(scope string) bool {
	if k == nil {
		return false
	}
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return true
	}
	for _, s := range k.Scopes {
		s = strings.TrimSpace(s)
		if s == DefaultAPIKeyScope || s == scope {
			return true
		}
		if strings.HasSuffix(s, ":*") {
			prefix := strings.TrimSuffix(s, "*")
			if strings.HasPrefix(scope, prefix) {
				return true
			}
		}
	}
	return false
}

type CreateApiKey struct {
	SpaceID     int64
	Name        string
	Scopes      []string // empty defaults to ["*"]
	ExpiredAtMs int64    // 0 = never expires
	CreatedBy   int64
}

type ListApiKey struct {
	SpaceID  int64 // 0 = all spaces (admin listing)
	Page     int
	PageSize int
}

type ListApiKeyResp struct {
	ApiKeys []*ApiKey
	Total   int64
}

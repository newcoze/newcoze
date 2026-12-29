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

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	ApiKeyStatusDisabled int16 = 0
	ApiKeyStatusActive   int16 = 1
	ApiKeyStatusRevoked  int16 = 2

	DefaultAPIKeyScope = "*"
)

// Int64StringSlice marshals []int64 as JSON string array so JavaScript clients
// never lose precision on 64-bit Snowflake IDs.
type Int64StringSlice []int64

func (s Int64StringSlice) MarshalJSON() ([]byte, error) {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = strconv.FormatInt(v, 10)
	}
	return json.Marshal(out)
}

func (s *Int64StringSlice) UnmarshalJSON(data []byte) error {
	var strList []string
	if err := json.Unmarshal(data, &strList); err == nil {
		out := make([]int64, 0, len(strList))
		for _, raw := range strList {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		*s = out
		return nil
	}
	var numList []int64
	if err := json.Unmarshal(data, &numList); err != nil {
		return err
	}
	*s = numList
	return nil
}

// ApiKey can be bound to one or more Spaces, or to AllSpaces (including newly created spaces).
type ApiKey struct {
	ID           int64            `json:"id,string"`
	SpaceID      int64            `json:"space_id,string"`
	AllSpaces    bool             `json:"all_spaces"`
	SpaceIDs     Int64StringSlice `json:"space_ids"`
	Name         string           `json:"name"`
	KeyPrefix    string           `json:"key_prefix"`
	PlainKey     string           `json:"api_key,omitempty"` // populated strictly once on creation
	Scopes       []string         `json:"scopes"`
	Status       int16            `json:"status"`
	ExpiredAtMs  int64            `json:"expired_at_ms"`
	LastUsedAtMs int64            `json:"last_used_at_ms"`
	CreatedBy    int64            `json:"created_by,string"`
	CreatedAtMs  int64            `json:"created_at_ms"`
	UpdatedAtMs  int64            `json:"updated_at_ms"`
}

// EffectiveSpaceIDs returns the deduplicated list of positive space IDs bound to this key.
// When AllSpaces is true, it returns nil (caller should check AllSpaces first).
func (k *ApiKey) EffectiveSpaceIDs() []int64 {
	if k == nil || k.AllSpaces {
		return nil
	}
	seen := make(map[int64]struct{}, len(k.SpaceIDs)+1)
	out := make([]int64, 0, len(k.SpaceIDs)+1)
	for _, sid := range k.SpaceIDs {
		if sid <= 0 {
			continue
		}
		if _, dup := seen[sid]; dup {
			continue
		}
		seen[sid] = struct{}{}
		out = append(out, sid)
	}
	if len(out) == 0 && k.SpaceID > 0 {
		out = append(out, k.SpaceID)
	}
	return out
}

// HasValidSpaceBinding reports whether this API key is bound to AllSpaces or at least one valid space.
func (k *ApiKey) HasValidSpaceBinding() bool {
	if k == nil {
		return false
	}
	if k.AllSpaces {
		return true
	}
	return len(k.EffectiveSpaceIDs()) > 0
}

// HasSpaceAccess reports whether this API key is authorized to access targetSpaceID.
func (k *ApiKey) HasSpaceAccess(targetSpaceID int64) bool {
	if k == nil || targetSpaceID <= 0 {
		return false
	}
	if k.AllSpaces {
		return true
	}
	for _, sid := range k.EffectiveSpaceIDs() {
		if sid == targetSpaceID {
			return true
		}
	}
	return false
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
	AllSpaces   bool
	SpaceIDs    []int64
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

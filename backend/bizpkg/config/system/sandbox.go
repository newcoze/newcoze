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

package system

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

const (
	sandboxSettingsKey     = "sandbox_settings"
	defaultSandboxEndpoint = "http://newcoze-sandbox:9000"
	defaultCallbackBaseURL = "http://newcoze-server:8888"
)

// SandboxSettings configures the standalone newcoze-sandbox execution cluster.
// Local/in-process execution is intentionally no longer supported.
type SandboxSettings struct {
	Endpoints       string  `json:"endpoints"`         // comma-separated sandbox URLs
	AuthToken       string  `json:"auth_token"`        // AES-GCM encrypted in DB
	CallbackBaseURL string  `json:"callback_base_url"` // internal URL sandbox uses to fetch signed read-only blobs
	TimeoutSeconds  float64 `json:"timeout_seconds"`
	MemoryLimitMB   int64   `json:"memory_limit_mb"`
	MaxOutputKB     int     `json:"max_output_kb"`
	AllowNet        bool    `json:"allow_net"`
}

var (
	sandboxCacheMu sync.RWMutex
	sandboxCached  *SandboxSettings
)

func DefaultSandboxSettings() *SandboxSettings {
	ep := strings.TrimSpace(os.Getenv("SANDBOX_ENDPOINTS"))
	if ep == "" {
		ep = defaultSandboxEndpoint
	}
	cb := strings.TrimSpace(os.Getenv("SANDBOX_CALLBACK_BASE_URL"))
	if cb == "" {
		cb = defaultCallbackBaseURL
	}
	return &SandboxSettings{
		Endpoints:       ep,
		AuthToken:       strings.TrimSpace(os.Getenv("SANDBOX_AUTH_TOKEN")),
		CallbackBaseURL: cb,
		TimeoutSeconds:  sandboxproto.DefaultTimeoutSeconds,
		MemoryLimitMB:   sandboxproto.DefaultMemoryLimitMB,
		MaxOutputKB:     sandboxproto.DefaultMaxOutputBytes / 1024,
		AllowNet:        false,
	}
}

func NormalizeSandboxSettings(in *SandboxSettings) (*SandboxSettings, error) {
	out := DefaultSandboxSettings()
	if in != nil {
		if ep := strings.TrimSpace(in.Endpoints); ep != "" {
			out.Endpoints = ep
		}
		if tok := strings.TrimSpace(in.AuthToken); tok != "" {
			out.AuthToken = tok
		}
		if cb := strings.TrimSpace(in.CallbackBaseURL); cb != "" {
			out.CallbackBaseURL = cb
		}
		if in.TimeoutSeconds > 0 {
			out.TimeoutSeconds = in.TimeoutSeconds
		}
		if in.MemoryLimitMB > 0 {
			out.MemoryLimitMB = in.MemoryLimitMB
		}
		if in.MaxOutputKB > 0 {
			out.MaxOutputKB = in.MaxOutputKB
		}
		out.AllowNet = in.AllowNet
	}

	eps := ParseSandboxEndpoints(out.Endpoints)
	if len(eps) == 0 {
		return nil, fmt.Errorf("至少需要配置一个有效的沙箱节点地址")
	}
	for _, e := range eps {
		u, err := url.Parse(e)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("无效的沙箱节点地址 %q（需为 http:// 或 https:// URL）", e)
		}
	}
	out.Endpoints = strings.Join(eps, ",")

	if cb := strings.TrimRight(strings.TrimSpace(out.CallbackBaseURL), "/"); cb != "" {
		u, err := url.Parse(cb)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("无效的内部回调地址 %q（需为 http:// 或 https:// URL）", cb)
		}
		out.CallbackBaseURL = cb
	}
	if out.TimeoutSeconds < 1 || out.TimeoutSeconds > sandboxproto.MaxTimeoutSeconds {
		return nil, fmt.Errorf("执行超时须在 1-%d 秒之间", sandboxproto.MaxTimeoutSeconds)
	}
	if out.MemoryLimitMB < 64 || out.MemoryLimitMB > sandboxproto.MaxMemoryLimitMB {
		return nil, fmt.Errorf("内存上限须在 64-%d MB 之间", sandboxproto.MaxMemoryLimitMB)
	}
	if out.MaxOutputKB < 16 || out.MaxOutputKB > 4096 {
		return nil, fmt.Errorf("输出截断上限须在 16-4096 KB 之间")
	}
	return out, nil
}

func ParseSandboxEndpoints(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == ';'
	}) {
		e := strings.TrimRight(strings.TrimSpace(part), "/")
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

func (s *Store) GetSandboxSettings(ctx context.Context) (*SandboxSettings, error) {
	store := kvstore.New[SandboxSettings](s.db)
	rec, err := store.Get(ctx, Namespace, sandboxSettingsKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			def := DefaultSandboxSettings()
			setCachedSandboxSettings(def)
			return def, nil
		}
		return nil, err
	}
	if rec.AuthToken != "" {
		dec, dErr := secretbox.Decrypt(rec.AuthToken)
		if dErr != nil {
			return nil, fmt.Errorf("decrypt sandbox auth token: %w", dErr)
		}
		rec.AuthToken = dec
	}
	norm, err := NormalizeSandboxSettings(rec)
	if err != nil {
		norm = DefaultSandboxSettings()
	}
	setCachedSandboxSettings(norm)
	return norm, nil
}

func (s *Store) GetCachedSandboxSettings() *SandboxSettings {
	sandboxCacheMu.RLock()
	c := sandboxCached
	sandboxCacheMu.RUnlock()
	if c == nil {
		return DefaultSandboxSettings()
	}
	cp := *c
	return &cp
}

func (s *Store) SaveSandboxSettings(ctx context.Context, in *SandboxSettings, newAuthToken *string) (*SandboxSettings, error) {
	existing, err := s.GetSandboxSettings(ctx)
	if err != nil {
		existing = DefaultSandboxSettings()
	}
	merged := *in
	merged.AuthToken = existing.AuthToken
	if newAuthToken != nil {
		tok := strings.TrimSpace(*newAuthToken)
		if !secretbox.IsMaskedOrEmpty(tok) {
			merged.AuthToken = tok
		} else if tok == "" {
			// Explicit empty string clears token only if caller explicitly sends "" when previously set?
			// Keep existing token when masked or empty (matches storage secret UX).
			merged.AuthToken = existing.AuthToken
		}
	}

	norm, err := NormalizeSandboxSettings(&merged)
	if err != nil {
		return nil, err
	}

	toStore := *norm
	if toStore.AuthToken != "" {
		enc, encErr := secretbox.Encrypt(toStore.AuthToken)
		if encErr != nil {
			return nil, encErr
		}
		toStore.AuthToken = enc
	}

	store := kvstore.New[SandboxSettings](s.db)
	if err := store.Save(ctx, Namespace, sandboxSettingsKey, &toStore); err != nil {
		return nil, err
	}
	setCachedSandboxSettings(norm)
	_, _ = s.BumpVersion(ctx)
	return norm, nil
}

func setCachedSandboxSettings(v *SandboxSettings) {
	if v == nil {
		return
	}
	cp := *v
	sandboxCacheMu.Lock()
	sandboxCached = &cp
	sandboxCacheMu.Unlock()
}

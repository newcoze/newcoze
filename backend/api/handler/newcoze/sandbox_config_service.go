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

package newcoze

import (
	"context"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	coderunnerimpl "github.com/newcoze/newcoze/backend/infra/coderunner/impl"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

type sandboxConfigReqDTO struct {
	Endpoints       string  `json:"endpoints"`
	AuthToken       *string `json:"auth_token,omitempty"`
	CallbackBaseURL string  `json:"callback_base_url"`
	TimeoutSeconds  float64 `json:"timeout_seconds"`
	MemoryLimitMB   int64   `json:"memory_limit_mb"`
	MaxOutputKB     int     `json:"max_output_kb"`
	AllowNet        bool    `json:"allow_net"`
}

// AdminGetSandboxConfig returns the standalone sandbox cluster configuration (masking auth_token).
// @router /api/admin/config/sandbox [GET]
func AdminGetSandboxConfig(ctx context.Context, c *app.RequestContext) {
	cfg, err := config.System().GetSandboxSettings(ctx)
	if err != nil {
		errJSON(c, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(c, map[string]any{
		"endpoints":         cfg.Endpoints,
		"has_auth_token":    cfg.AuthToken != "",
		"auth_token_masked": secretbox.MaskSecret(cfg.AuthToken),
		"callback_base_url": cfg.CallbackBaseURL,
		"timeout_seconds":   cfg.TimeoutSeconds,
		"memory_limit_mb":   cfg.MemoryLimitMB,
		"max_output_kb":     cfg.MaxOutputKB,
		"allow_net":         cfg.AllowNet,
	})
}

func mergeSandboxReq(ctx context.Context, req sandboxConfigReqDTO) (*system.SandboxSettings, error) {
	existing, err := config.System().GetSandboxSettings(ctx)
	if err != nil {
		existing = system.DefaultSandboxSettings()
	}
	merged := &system.SandboxSettings{
		Endpoints:       req.Endpoints,
		AuthToken:       existing.AuthToken,
		CallbackBaseURL: req.CallbackBaseURL,
		TimeoutSeconds:  req.TimeoutSeconds,
		MemoryLimitMB:   req.MemoryLimitMB,
		MaxOutputKB:     req.MaxOutputKB,
		AllowNet:        req.AllowNet,
	}
	if req.AuthToken != nil && !secretbox.IsMaskedOrEmpty(*req.AuthToken) {
		merged.AuthToken = *req.AuthToken
	}
	return system.NormalizeSandboxSettings(merged)
}

// AdminTestSandboxConfig probes /healthz on every configured sandbox endpoint.
// @router /api/admin/config/sandbox/test [POST]
func AdminTestSandboxConfig(ctx context.Context, c *app.RequestContext) {
	var req sandboxConfigReqDTO
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := mergeSandboxReq(ctx, req)
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	cli := coderunnerimpl.New(cfg)
	results := cli.HealthCheck(ctx)
	healthyCount := 0
	for _, r := range results {
		if r.Healthy {
			healthyCount++
		}
	}
	okJSON(c, map[string]any{
		"healthy_count": healthyCount,
		"total_count":   len(results),
		"endpoints":     results,
	})
}

// AdminSaveSandboxConfig persists and hot-reloads the remote sandbox configuration across the cluster.
// @router /api/admin/config/sandbox [POST]
func AdminSaveSandboxConfig(ctx context.Context, c *app.RequestContext) {
	var req sandboxConfigReqDTO
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := config.System().SaveSandboxSettings(ctx, &system.SandboxSettings{
		Endpoints:       req.Endpoints,
		CallbackBaseURL: req.CallbackBaseURL,
		TimeoutSeconds:  req.TimeoutSeconds,
		MemoryLimitMB:   req.MemoryLimitMB,
		MaxOutputKB:     req.MaxOutputKB,
		AllowNet:        req.AllowNet,
	}, req.AuthToken)
	if err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	appinfra.NotifyConfigReload(ctx)
	okJSON(c, map[string]any{
		"reloaded":          true,
		"endpoints":         saved.Endpoints,
		"has_auth_token":    saved.AuthToken != "",
		"callback_base_url": saved.CallbackBaseURL,
		"timeout_seconds":   saved.TimeoutSeconds,
		"memory_limit_mb":   saved.MemoryLimitMB,
		"max_output_kb":     saved.MaxOutputKB,
		"allow_net":         saved.AllowNet,
	})
}

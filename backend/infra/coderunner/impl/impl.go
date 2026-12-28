/*
 * Copyright 2025 coze-dev Authors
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
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */

package impl

import (
	"context"
	"sync/atomic"

	"github.com/newcoze/newcoze/backend/bizpkg/config/system"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/infra/coderunner/impl/sandbox"
	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

type Runner = coderunner.Runner
type SandboxClient = coderunner.SandboxClient

// New builds a remote SandboxClient from SandboxSettings.
// Local/in-process execution has been permanently removed for security isolation.
func New(settings *system.SandboxSettings) SandboxClient {
	if settings == nil {
		settings = system.DefaultSandboxSettings()
	}
	return sandbox.NewRunner(&sandbox.Config{
		Endpoints:       system.ParseSandboxEndpoints(settings.Endpoints),
		AuthToken:       settings.AuthToken,
		CallbackBaseURL: settings.CallbackBaseURL,
		TimeoutSeconds:  settings.TimeoutSeconds,
		MemoryLimitMB:   settings.MemoryLimitMB,
		MaxOutputBytes:  settings.MaxOutputKB * 1024,
		AllowNet:        settings.AllowNet,
	})
}

// DynamicRunner delegates execution to the latest hot-reloaded remote SandboxClient.
type DynamicRunner struct {
	current atomic.Pointer[SandboxClient]
}

func NewDynamic(settings *system.SandboxSettings) *DynamicRunner {
	d := &DynamicRunner{}
	d.Swap(New(settings))
	return d
}

func (d *DynamicRunner) Swap(r SandboxClient) {
	if r == nil {
		return
	}
	d.current.Store(&r)
}

func (d *DynamicRunner) active() SandboxClient {
	if rp := d.current.Load(); rp != nil && *rp != nil {
		return *rp
	}
	return New(nil)
}

func (d *DynamicRunner) Run(ctx context.Context, req *coderunner.RunRequest) (*coderunner.RunResponse, error) {
	return d.active().Run(ctx, req)
}

func (d *DynamicRunner) Exec(ctx context.Context, req *sandboxproto.ExecRequest) (*sandboxproto.ExecResponse, error) {
	return d.active().Exec(ctx, req)
}

func (d *DynamicRunner) HealthCheck(ctx context.Context) []coderunner.EndpointHealth {
	return d.active().HealthCheck(ctx)
}

func (d *DynamicRunner) CallbackBaseURL() string {
	return d.active().CallbackBaseURL()
}

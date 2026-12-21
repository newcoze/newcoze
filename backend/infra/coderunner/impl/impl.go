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
	"strings"
	"sync/atomic"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/infra/coderunner/impl/direct"
	"github.com/newcoze/newcoze/backend/infra/coderunner/impl/sandbox"
)

type Runner = coderunner.Runner

// New builds a code runner directly from BasicConfiguration values.
// Note: previous versions mistakenly passed SandboxConfig field values into os.Getenv().
func New(conf *config.BasicConfiguration) Runner {
	if conf == nil {
		return direct.NewRunner()
	}
	switch conf.CodeRunnerType {
	case config.CodeRunnerType_Sandbox:
		sc := conf.SandboxConfig
		if sc == nil {
			sc = &config.SandboxConfig{}
		}
		return sandbox.NewRunner(&sandbox.Config{
			AllowEnv:       splitCSV(sc.AllowEnv),
			AllowRead:      splitCSV(sc.AllowRead),
			AllowWrite:     splitCSV(sc.AllowWrite),
			AllowNet:       splitCSV(sc.AllowNet),
			AllowRun:       splitCSV(sc.AllowRun),
			AllowFFI:       splitCSV(sc.AllowFfi),
			NodeModulesDir: strings.TrimSpace(sc.NodeModulesDir),
			TimeoutSeconds: sc.TimeoutSeconds,
			MemoryLimitMB:  sc.MemoryLimitMb,
		})
	default:
		return direct.NewRunner()
	}
}

func splitCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// DynamicRunner delegates execution to the latest hot-reloaded Runner.
type DynamicRunner struct {
	current atomic.Pointer[Runner]
}

func NewDynamic(conf *config.BasicConfiguration) *DynamicRunner {
	d := &DynamicRunner{}
	d.Swap(New(conf))
	return d
}

func (d *DynamicRunner) Swap(r Runner) {
	if r == nil {
		return
	}
	d.current.Store(&r)
}

func (d *DynamicRunner) Run(ctx context.Context, req *coderunner.RunRequest) (*coderunner.RunResponse, error) {
	rp := d.current.Load()
	if rp == nil || *rp == nil {
		return direct.NewRunner().Run(ctx, req)
	}
	return (*rp).Run(ctx, req)
}

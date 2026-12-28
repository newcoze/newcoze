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

package coderunner

import (
	"context"

	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

type Language string

const (
	Python     Language = "Python"
	JavaScript Language = "JavaScript"
)

type RunRequest struct {
	Code       string
	Params     map[string]any
	Language   Language
	RoutingKey string // optional space_id for consistent sandbox node routing
}

type RunResponse struct {
	Result map[string]any
}

// EndpointHealth reports health and capacity for one newcoze-sandbox node.
type EndpointHealth struct {
	Endpoint string                       `json:"endpoint"`
	Healthy  bool                         `json:"healthy"`
	Error    string                       `json:"error,omitempty"`
	Info     *sandboxproto.HealthResponse `json:"info,omitempty"`
}

//go:generate mockgen -destination  ../../internal/mock/domain/workflow/crossdomain/code/code_mock.go  --package code  -source code.go
type Runner interface {
	Run(ctx context.Context, request *RunRequest) (*RunResponse, error)
}

// SandboxClient extends Runner with Skill script execution and cluster health checks.
type SandboxClient interface {
	Runner
	Exec(ctx context.Context, req *sandboxproto.ExecRequest) (*sandboxproto.ExecResponse, error)
	HealthCheck(ctx context.Context) []EndpointHealth
	CallbackBaseURL() string
}

func GetCodeRunner() Runner {
	return runnerImpl
}

func SetCodeRunner(runner Runner) {
	runnerImpl = runner
	if sc, ok := runner.(SandboxClient); ok {
		sandboxClientImpl = sc
	}
}

func GetSandboxClient() SandboxClient {
	return sandboxClientImpl
}

func SetSandboxClient(client SandboxClient) {
	sandboxClientImpl = client
	if client != nil {
		runnerImpl = client
	}
}

var (
	runnerImpl        Runner
	sandboxClientImpl SandboxClient
)

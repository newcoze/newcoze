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

package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

// Config configures the remote multi-endpoint newcoze-sandbox HTTP client.
type Config struct {
	Endpoints       []string
	AuthToken       string
	CallbackBaseURL string
	TimeoutSeconds  float64
	MemoryLimitMB   int64
	MaxOutputBytes  int
	AllowNet        bool
}

type client struct {
	cfg        Config
	httpClient *http.Client
	rrCounter  atomic.Uint64
}

// NewRunner returns a remote SandboxClient talking to one or more stateless newcoze-sandbox nodes.
func NewRunner(cfg *Config) coderunner.SandboxClient {
	c := Config{
		Endpoints:       []string{"http://newcoze-sandbox:9000"},
		CallbackBaseURL: "http://newcoze-server:8888",
		TimeoutSeconds:  sandboxproto.DefaultTimeoutSeconds,
		MemoryLimitMB:   sandboxproto.DefaultMemoryLimitMB,
		MaxOutputBytes:  sandboxproto.DefaultMaxOutputBytes,
	}
	if cfg != nil {
		if len(cfg.Endpoints) > 0 {
			c.Endpoints = append([]string(nil), cfg.Endpoints...)
		}
		c.AuthToken = strings.TrimSpace(cfg.AuthToken)
		if strings.TrimSpace(cfg.CallbackBaseURL) != "" {
			c.CallbackBaseURL = strings.TrimRight(strings.TrimSpace(cfg.CallbackBaseURL), "/")
		}
		if cfg.TimeoutSeconds > 0 {
			c.TimeoutSeconds = cfg.TimeoutSeconds
		}
		if cfg.MemoryLimitMB > 0 {
			c.MemoryLimitMB = cfg.MemoryLimitMB
		}
		if cfg.MaxOutputBytes > 0 {
			c.MaxOutputBytes = cfg.MaxOutputBytes
		}
		c.AllowNet = cfg.AllowNet
	}
	httpTimeout := time.Duration(c.TimeoutSeconds*float64(time.Second)) + 15*time.Second
	if httpTimeout < 30*time.Second {
		httpTimeout = 30 * time.Second
	}
	return &client{
		cfg: c,
		httpClient: &http.Client{
			Timeout: httpTimeout,
		},
	}
}

func (c *client) CallbackBaseURL() string {
	return c.cfg.CallbackBaseURL
}

// Run executes a stateless workflow code node function (Python or JavaScript) on the sandbox cluster.
func (c *client) Run(ctx context.Context, request *coderunner.RunRequest) (*coderunner.RunResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("code run request is nil")
	}
	var lang string
	switch request.Language {
	case coderunner.Python:
		lang = sandboxproto.LangPython
	case coderunner.JavaScript:
		lang = sandboxproto.LangJavaScript
	default:
		return nil, fmt.Errorf("unsupported language: %s", request.Language)
	}

	evalReq := &sandboxproto.EvalRequest{
		Language:       lang,
		Code:           request.Code,
		Params:         request.Params,
		TimeoutSeconds: c.cfg.TimeoutSeconds,
		MemoryLimitMB:  c.cfg.MemoryLimitMB,
		MaxOutputBytes: c.cfg.MaxOutputBytes,
		AllowNet:       c.cfg.AllowNet,
		RoutingKey:     request.RoutingKey,
	}

	var evalResp sandboxproto.EvalResponse
	if err := c.postWithFailover(ctx, "/v1/eval", request.RoutingKey, evalReq, &evalResp); err != nil {
		return nil, err
	}
	if evalResp.Error != "" {
		return nil, fmt.Errorf("sandbox execution failed: %s", evalResp.Error)
	}
	return &coderunner.RunResponse{Result: evalResp.Result}, nil
}

// Exec runs an Agent Skill script with read-only /skills and /workspace mounts on the sandbox cluster.
func (c *client) Exec(ctx context.Context, req *sandboxproto.ExecRequest) (*sandboxproto.ExecResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("sandbox exec request is nil")
	}
	cp := *req
	if cp.TimeoutSeconds <= 0 {
		cp.TimeoutSeconds = c.cfg.TimeoutSeconds
	}
	if cp.MemoryLimitMB <= 0 {
		cp.MemoryLimitMB = c.cfg.MemoryLimitMB
	}
	if cp.MaxOutputBytes <= 0 {
		cp.MaxOutputBytes = c.cfg.MaxOutputBytes
	}
	if !cp.AllowNet {
		cp.AllowNet = c.cfg.AllowNet
	}

	var execResp sandboxproto.ExecResponse
	if err := c.postWithFailover(ctx, "/v1/exec", cp.RoutingKey, &cp, &execResp); err != nil {
		return nil, err
	}
	return &execResp, nil
}

// HealthCheck probes /healthz on every configured sandbox endpoint concurrently.
func (c *client) HealthCheck(ctx context.Context) []coderunner.EndpointHealth {
	out := make([]coderunner.EndpointHealth, len(c.cfg.Endpoints))
	hcClient := &http.Client{Timeout: 5 * time.Second}
	for i, ep := range c.cfg.Endpoints {
		ep = strings.TrimRight(ep, "/")
		res := coderunner.EndpointHealth{Endpoint: ep}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/healthz", nil)
		if err != nil {
			res.Error = err.Error()
			out[i] = res
			continue
		}
		resp, err := hcClient.Do(req)
		if err != nil {
			res.Error = err.Error()
			out[i] = res
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			res.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
			out[i] = res
			continue
		}
		var info sandboxproto.HealthResponse
		if err := json.Unmarshal(body, &info); err != nil {
			res.Error = "invalid health response: " + err.Error()
			out[i] = res
			continue
		}
		res.Healthy = info.Status == "ok"
		res.Info = &info
		out[i] = res
	}
	return out
}

// orderedEndpoints picks a deterministic starting node via consistent FNV-1a hashing
// on routingKey (maximizing read-only sha256 blob cache locality per space), falling back
// through all remaining endpoints on connection errors or 503 Busy.
func (c *client) orderedEndpoints(routingKey string) []string {
	n := len(c.cfg.Endpoints)
	if n <= 1 {
		return c.cfg.Endpoints
	}
	var start int
	if routingKey != "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(routingKey))
		start = int(h.Sum32() % uint32(n))
	} else {
		start = int((c.rrCounter.Add(1) - 1) % uint64(n))
	}
	ordered := make([]string, 0, n)
	for i := 0; i < n; i++ {
		ordered = append(ordered, c.cfg.Endpoints[(start+i)%n])
	}
	return ordered
}

var errRetryableSandbox = errors.New("retryable sandbox failure")

func (c *client) postWithFailover(ctx context.Context, path, routingKey string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal sandbox request: %w", err)
	}
	endpoints := c.orderedEndpoints(routingKey)
	if len(endpoints) == 0 {
		return fmt.Errorf("no sandbox endpoints configured")
	}

	var lastErr error
	for _, ep := range endpoints {
		url := strings.TrimRight(ep, "/") + path
		err := c.doPost(ctx, url, payload, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !errors.Is(err, errRetryableSandbox) {
			return err
		}
	}
	return fmt.Errorf("all sandbox endpoints failed (last error: %w)", lastErr)
}

func (c *client) doPost(ctx context.Context, url string, payload []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.AuthToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: connect %s: %v", errRetryableSandbox, url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: %s returned HTTP %d: %s", errRetryableSandbox, url, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("sandbox authentication failed (%s): check sandbox auth_token", url)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("sandbox error (%s HTTP %d): %s", url, resp.StatusCode, strings.TrimSpace(string(b)))
	}

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("decode sandbox response: %w", err)
	}
	return nil
}

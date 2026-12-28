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
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/sandboxd"
)

func TestRemoteSandboxMultiEndpointFailover(t *testing.T) {
	// Node 1 returns 503 Busy (simulating full concurrency slot).
	busySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"busy"}`))
	}))
	defer busySrv.Close()

	// Node 2 is a healthy real sandboxd node.
	runner, err := sandboxd.NewRunner(sandboxd.Config{
		WorkRoot:               t.TempDir(),
		CacheDir:               t.TempDir(),
		MaxConcurrency:         4,
		AllowUnisolatedForTest: true,
	})
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	healthySrv := httptest.NewServer(sandboxd.NewServer(runner, "tok-1"))
	defer healthySrv.Close()

	cli := NewRunner(&Config{
		Endpoints:      []string{busySrv.URL, healthySrv.URL},
		AuthToken:      "tok-1",
		TimeoutSeconds: 15,
		MemoryLimitMB:  256,
	})

	// Python run must fail over from busySrv to healthySrv seamlessly.
	pyRes, err := cli.Run(context.Background(), &coderunner.RunRequest{
		Language:   coderunner.Python,
		Code:       "async def main(args):\n    return {'v': args.params['n'] + 1}\n",
		Params:     map[string]any{"n": 41},
		RoutingKey: "space:1",
	})
	if err != nil {
		t.Fatalf("python run with failover failed: %v", err)
	}
	if pyRes.Result["v"] == nil {
		t.Fatalf("expected result v, got %#v", pyRes.Result)
	}

	// JavaScript run must also succeed through failover.
	jsRes, err := cli.Run(context.Background(), &coderunner.RunRequest{
		Language:   coderunner.JavaScript,
		Code:       "export async function main({ params }) { return { msg: 'ok:' + params.k }; }",
		Params:     map[string]any{"k": "js"},
		RoutingKey: "space:1",
	})
	if err != nil {
		t.Fatalf("js run with failover failed: %v", err)
	}
	if jsRes.Result["msg"] != "ok:js" {
		t.Fatalf("unexpected js result: %#v", jsRes.Result)
	}

	// HealthCheck must report 1 unhealthy and 1 healthy endpoint.
	hc := cli.HealthCheck(context.Background())
	if len(hc) != 2 || hc[0].Healthy || !hc[1].Healthy {
		t.Fatalf("unexpected healthcheck: %#v", hc)
	}
}

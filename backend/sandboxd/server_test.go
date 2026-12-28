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

package sandboxd

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

func newTestServer(t *testing.T, token string) (*httptest.Server, *Runner) {
	t.Helper()
	runner, err := NewRunner(Config{
		WorkRoot:               t.TempDir(),
		CacheDir:               t.TempDir(),
		MaxCacheBytes:          64 << 20,
		MaxConcurrency:         4,
		AllowUnisolatedForTest: true,
	})
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	srv := httptest.NewServer(NewServer(runner, token))
	t.Cleanup(srv.Close)
	return srv, runner
}

func TestEvalPythonAndJavaScript(t *testing.T) {
	srv, _ := newTestServer(t, "secret-token")

	// Unauthorized request must be rejected.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/eval", bytes.NewBufferString(`{"language":"python"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do unauth: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// 1. Python eval with print() stdout should NOT corrupt structured JSON result.
	pyReq := sandboxproto.EvalRequest{
		Language: sandboxproto.LangPython,
		Code: `
async def main(args: Args) -> Output:
    print("debug log line")
    x = args.params.get("a", 0)
    y = args.params.get("b", 0)
    return {"sum": x + y, "greeting": f"hi {args.params.get('name', '')}"}
`,
		Params: map[string]any{"a": 19, "b": 23, "name": "newcoze"},
	}
	pyResp := postJSON[sandboxproto.EvalResponse](t, srv.URL+"/v1/eval", "secret-token", pyReq)
	if pyResp.Error != "" {
		t.Fatalf("python eval error: %s (stderr=%s)", pyResp.Error, pyResp.Stderr)
	}
	if pyResp.Result["greeting"] != "hi newcoze" {
		t.Fatalf("unexpected python greeting: %#v", pyResp.Result)
	}
	if pyResp.Stdout == "" {
		t.Fatalf("expected captured stdout")
	}

	// 2. JavaScript eval with console.log() stdout and ES export syntax.
	jsReq := sandboxproto.EvalRequest{
		Language: sandboxproto.LangJavaScript,
		Code: `
export async function main({ params }) {
  console.log("js debug");
  return { doubled: Number(params.n) * 2, ok: true };
}
`,
		Params: map[string]any{"n": 21},
	}
	jsResp := postJSON[sandboxproto.EvalResponse](t, srv.URL+"/v1/eval", "secret-token", jsReq)
	if jsResp.Error != "" {
		t.Fatalf("js eval error: %s (stderr=%s)", jsResp.Error, jsResp.Stderr)
	}
	if jsResp.Result["ok"] != true {
		t.Fatalf("unexpected js result: %#v", jsResp.Result)
	}
}

func TestExecSkillWithReadOnlyWorkspaceAndCache(t *testing.T) {
	srv, runner := newTestServer(t, "")

	csvData := []byte("item,price\napple,10\nbanana,25\n")
	sum := sha256.Sum256(csvData)
	csvSHA := hex.EncodeToString(sum[:])

	var fetchCount atomic.Int32
	blobSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetchCount.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(csvData)
	}))
	defer blobSrv.Close()

	pyScript := `import csv, json, os, sys
ws = os.environ["WORKSPACE_DIR"]
out_dir = os.environ["OUT_DIR"]
path = os.path.join(ws, "sales-data", "q1", "orders.csv")
total = 0
with open(path, "r", encoding="utf-8") as f:
    for row in csv.DictReader(f):
        total += int(row["price"])
with open(os.path.join(out_dir, "summary.json"), "w", encoding="utf-8") as of:
    json.dump({"total": total}, of)
print(json.dumps({"total": total}))
`
	execReq := sandboxproto.ExecRequest{
		SkillSlug:  "analyzer",
		ScriptPath: "scripts/sum.py",
		SkillFiles: []sandboxproto.InlineFile{
			{
				Path:          "scripts/sum.py",
				ContentBase64: base64.StdEncoding.EncodeToString([]byte(pyScript)),
				Executable:    true,
			},
		},
		Mounts: []sandboxproto.ReadOnlyMount{
			{
				Slug: "sales-data",
				Files: []sandboxproto.RemoteBlobFile{
					{
						Path:        "q1/orders.csv",
						SHA256:      csvSHA,
						SizeBytes:   int64(len(csvData)),
						DownloadURL: blobSrv.URL + "/" + csvSHA,
					},
				},
			},
		},
	}

	// First run downloads blob once and produces /out/summary.json artifact.
	resp1 := postJSON[sandboxproto.ExecResponse](t, srv.URL+"/v1/exec", "", execReq)
	if resp1.ExitCode != 0 || resp1.Error != "" {
		t.Fatalf("exec 1 failed: exit=%d err=%s stderr=%s", resp1.ExitCode, resp1.Error, resp1.Stderr)
	}
	if fetchCount.Load() != 1 {
		t.Fatalf("expected 1 blob download, got %d", fetchCount.Load())
	}
	if len(resp1.Artifacts) != 1 || resp1.Artifacts[0].Name != "summary.json" {
		t.Fatalf("expected summary.json artifact, got %#v", resp1.Artifacts)
	}

	// Second run MUST hit the sha256 read-only blob cache (0 additional downloads!).
	resp2 := postJSON[sandboxproto.ExecResponse](t, srv.URL+"/v1/exec", "", execReq)
	if resp2.ExitCode != 0 || resp2.Error != "" {
		t.Fatalf("exec 2 failed: exit=%d err=%s", resp2.ExitCode, resp2.Error)
	}
	if fetchCount.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 download), got %d", fetchCount.Load())
	}
	h := runner.Health()
	if h.CacheBlobs != 1 || h.CacheBytes != int64(len(csvData)) {
		t.Fatalf("unexpected cache stats: %#v", h)
	}
}

func postJSON[T any](t *testing.T, url, token string, body any) T {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("http do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	return out
}

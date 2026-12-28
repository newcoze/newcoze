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

// Package sandboxproto defines the wire protocol shared between newcoze-server
// and the standalone newcoze-sandbox execution daemon.
package sandboxproto

const (
	LangPython     = "python"
	LangJavaScript = "javascript"

	DefaultTimeoutSeconds = 30
	MaxTimeoutSeconds     = 300
	DefaultMemoryLimitMB  = 256
	MaxMemoryLimitMB      = 4096
	DefaultMaxOutputBytes = 64 * 1024
	MaxArtifactsTotalSize = 16 * 1024 * 1024
	MaxArtifactCount      = 20
)

// EvalRequest executes a stateless workflow code node function (Python or JavaScript).
type EvalRequest struct {
	Language       string         `json:"language"` // python | javascript
	Code           string         `json:"code"`
	Params         map[string]any `json:"params,omitempty"`
	TimeoutSeconds float64        `json:"timeout_seconds,omitempty"`
	MemoryLimitMB  int64          `json:"memory_limit_mb,omitempty"`
	MaxOutputBytes int            `json:"max_output_bytes,omitempty"`
	AllowNet       bool           `json:"allow_net,omitempty"`
	RoutingKey     string         `json:"routing_key,omitempty"`
}

// EvalResponse returns the structured result of a code node evaluation.
type EvalResponse struct {
	Result     map[string]any `json:"result,omitempty"`
	Stdout     string         `json:"stdout,omitempty"`
	Stderr     string         `json:"stderr,omitempty"`
	DurationMs int64          `json:"duration_ms"`
	Error      string         `json:"error,omitempty"`
}

// InlineFile represents a small file staged directly into the sandbox (e.g. Skill files).
type InlineFile struct {
	Path          string `json:"path"`
	ContentBase64 string `json:"content_base64"`
	Executable    bool   `json:"executable,omitempty"`
}

// RemoteBlobFile references an immutable content-addressed blob for read-only workspace mounting.
type RemoteBlobFile struct {
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	DownloadURL string `json:"download_url"`
}

// ReadOnlyMount mounts a workspace filebox read-only at /workspace/<Slug>.
type ReadOnlyMount struct {
	Slug  string           `json:"slug"`
	Files []RemoteBlobFile `json:"files"`
}

// ExecRequest executes a Skill script inside an isolated workspace with optional read-only filebox mounts.
type ExecRequest struct {
	SkillSlug      string          `json:"skill_slug"`
	ScriptPath     string          `json:"script_path"`
	Args           []string        `json:"args,omitempty"`
	Input          any             `json:"input,omitempty"`
	SkillFiles     []InlineFile    `json:"skill_files"`
	Mounts         []ReadOnlyMount `json:"mounts,omitempty"`
	TimeoutSeconds float64         `json:"timeout_seconds,omitempty"`
	MemoryLimitMB  int64           `json:"memory_limit_mb,omitempty"`
	MaxOutputBytes int             `json:"max_output_bytes,omitempty"`
	AllowNet       bool            `json:"allow_net,omitempty"`
	RoutingKey     string          `json:"routing_key,omitempty"`
}

// ArtifactFile represents a file written by a script to /out and extracted by the sandbox daemon.
type ArtifactFile struct {
	Name          string `json:"name"`
	ContentType   string `json:"content_type"`
	SizeBytes     int64  `json:"size_bytes"`
	ContentBase64 string `json:"content_base64"`
}

// ExecResponse returns the execution output and any extracted /out artifacts.
type ExecResponse struct {
	ExitCode   int            `json:"exit_code"`
	Stdout     string         `json:"stdout"`
	Stderr     string         `json:"stderr"`
	DurationMs int64          `json:"duration_ms"`
	Artifacts  []ArtifactFile `json:"artifacts,omitempty"`
	Error      string         `json:"error,omitempty"`
}

// HealthResponse reports live sandbox readiness and capacity metrics.
type HealthResponse struct {
	Status          string `json:"status"`
	IsolationMode   string `json:"isolation_mode"`
	BwrapAvailable  bool   `json:"bwrap_available"`
	PythonAvailable bool   `json:"python_available"`
	NodeAvailable   bool   `json:"node_available"`
	ActiveRuns      int64  `json:"active_runs"`
	MaxConcurrency  int    `json:"max_concurrency"`
	CacheBlobs      int    `json:"cache_blobs"`
	CacheBytes      int64  `json:"cache_bytes"`
}

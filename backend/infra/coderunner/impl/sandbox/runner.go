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
 */

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/newcoze/newcoze/backend/bizpkg/fileutil"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

func NewRunner(config *Config) coderunner.Runner {
	return &runner{
		pyPath:     fileutil.GetPython3Path(),
		scriptPath: fileutil.GetPythonFilePath("sandbox.py"),
		config:     config,
	}
}

type Config struct {
	AllowEnv       []string `json:"allow_env,omitempty"`
	AllowRead      []string `json:"allow_read,omitempty"`
	AllowWrite     []string `json:"allow_write,omitempty"`
	AllowNet       []string `json:"allow_net,omitempty"`
	AllowRun       []string `json:"allow_run,omitempty"`
	AllowFFI       []string `json:"allow_ffi,omitempty"`
	NodeModulesDir string   `json:"node_modules_dir,omitempty"`
	TimeoutSeconds float64  `json:"timeout_seconds,omitempty"`
	MemoryLimitMB  int64    `json:"memory_limit_mb,omitempty"`
}

type runner struct {
	pyPath, scriptPath string
	config             *Config
}

func (runner *runner) Run(ctx context.Context, request *coderunner.RunRequest) (*coderunner.RunResponse, error) {
	if request.Language == coderunner.JavaScript {
		return nil, fmt.Errorf("js not supported yet")
	}
	b, err := json.Marshal(req{
		Config: runner.config,
		Code:   request.Code,
		Params: request.Params,
	})
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	defer func() { _ = r.Close() }()

	cmd := exec.CommandContext(ctx, runner.pyPath, runner.scriptPath)
	cmd.Env = coderunner.SafeSubprocessEnv()
	cmd.ExtraFiles = []*os.File{w, pr}
	if err = cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		_ = w.Close()
		return nil, err
	}
	// Close child-side ends in parent so EOF propagates cleanly.
	_ = pr.Close()
	_ = w.Close()

	writeErrCh := make(chan error, 1)
	go func() {
		defer func() { _ = pw.Close() }()
		_, writeErr := pw.Write(b)
		writeErrCh <- writeErr
	}()

	result := &resp{}
	d := json.NewDecoder(r)
	d.UseNumber()
	decodeErr := d.Decode(result)
	waitErr := cmd.Wait()
	writeErr := <-writeErrCh
	if writeErr != nil {
		return nil, writeErr
	}
	if decodeErr != nil {
		if waitErr != nil {
			return nil, fmt.Errorf("sandbox failed: %w (decode error: %v)", waitErr, decodeErr)
		}
		return nil, decodeErr
	}
	if waitErr != nil {
		return nil, waitErr
	}
	logs.CtxDebugf(ctx, "resp=%v\n", result)
	if result.Status != "success" {
		return nil, fmt.Errorf("exec failed, stdout=%s, stderr=%s, sandbox_err=%s", result.Stdout, result.Stderr, result.SandboxError)
	}
	return &coderunner.RunResponse{Result: result.Result}, nil
}

type req struct {
	Config *Config        `json:"config"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

type resp struct {
	Result        map[string]any `json:"result"`
	Stdout        string         `json:"stdout"`
	Stderr        string         `json:"stderr"`
	Status        string         `json:"status"`
	ExecutionTime float64        `json:"execution_time"`
	SandboxError  string         `json:"sandbox_error"`
}

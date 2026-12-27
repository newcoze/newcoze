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

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/bizpkg/fileutil"
	crossskill "github.com/newcoze/newcoze/backend/crossdomain/skill"
	skillsvc "github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
)

const (
	defaultSkillScriptTimeout = 30 * time.Second
	maxScriptOutputBytes      = 64 * 1024
)

type SkillScriptResult struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMs int64  `json:"duration_ms"`
}

// RunSkillScript stages a Skill's files into a disposable temp workspace and executes a script under scripts/.
// Host secrets are stripped via coderunner.SafeSubprocessEnv(), execution is bounded by timeout, and output is capped.
func RunSkillScript(ctx context.Context, resolved *skillsvc.ResolvedSkill, scriptPath string, cliArgs []string, jsonInput any) (*SkillScriptResult, error) {
	if resolved == nil {
		return nil, fmt.Errorf("skill is not resolved")
	}
	normPath, err := skillsvc.NormalizeFilePath(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("invalid script path: %w", err)
	}
	if !strings.HasPrefix(normPath, "scripts/") {
		return nil, fmt.Errorf("only files inside scripts/ may be executed (got %q)", normPath)
	}

	var targetExists bool
	for _, f := range resolved.Files {
		if f.Path == normPath {
			targetExists = true
			break
		}
	}
	if !targetExists {
		return nil, fmt.Errorf("script %q not found in skill %q", normPath, resolved.Slug)
	}

	tmpDir, err := os.MkdirTemp("", "newcoze-skill-run-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create isolated workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Stage all skill files inside tmpDir so scripts can read sibling references/assets.
	skillSvc := crossskill.DefaultSVC()
	for _, f := range resolved.Files {
		cleanRel, nErr := skillsvc.NormalizeFilePath(f.Path)
		if nErr != nil {
			continue
		}
		destPath := filepath.Join(tmpDir, filepath.FromSlash(cleanRel))
		if !strings.HasPrefix(destPath, tmpDir+string(filepath.Separator)) {
			return nil, fmt.Errorf("staged path escapes workspace: %s", cleanRel)
		}
		if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
			return nil, err
		}
		var data []byte
		if !f.IsBinary {
			data = []byte(f.Content)
		} else if skillSvc != nil {
			data, err = skillSvc.ReadFileBytes(ctx, f)
			if err != nil {
				return nil, fmt.Errorf("failed to materialize binary file %s: %w", cleanRel, err)
			}
		}
		mode := os.FileMode(0o600)
		if strings.HasPrefix(cleanRel, "scripts/") {
			mode = 0o700
		}
		if err := os.WriteFile(destPath, data, mode); err != nil {
			return nil, err
		}
	}

	fullScript := filepath.Join(tmpDir, filepath.FromSlash(normPath))
	ext := strings.ToLower(filepath.Ext(normPath))

	var cmdName string
	var cmdArgs []string
	switch ext {
	case ".py":
		cmdName = fileutil.GetPython3Path()
		cmdArgs = append([]string{fullScript}, cliArgs...)
	case ".js", ".mjs":
		cmdName = "node"
		cmdArgs = append([]string{fullScript}, cliArgs...)
	case ".sh":
		cmdName = "sh"
		cmdArgs = append([]string{fullScript}, cliArgs...)
	default:
		return nil, fmt.Errorf("unsupported script extension %q (supported: .py, .js, .mjs, .sh)", ext)
	}

	runCtx, cancel := context.WithTimeout(ctx, defaultSkillScriptTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, cmdName, cmdArgs...)
	cmd.Dir = tmpDir
	env := append([]string{}, coderunner.SafeSubprocessEnv()...)
	env = append(env, "SKILL_DIR="+tmpDir, "SKILL_SLUG="+resolved.Slug)
	var stdinBytes []byte
	if jsonInput != nil {
		if b, mErr := json.Marshal(jsonInput); mErr == nil {
			stdinBytes = b
			env = append(env, "SKILL_ARGS="+string(b))
		}
	}
	cmd.Env = env
	if len(stdinBytes) > 0 {
		cmd.Stdin = bytes.NewReader(stdinBytes)
	}

	var stdoutBuf, stderrBuf limitedBuffer
	stdoutBuf.limit = maxScriptOutputBytes
	stderrBuf.limit = maxScriptOutputBytes
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	start := time.Now()
	runErr := cmd.Run()
	elapsed := time.Since(start).Milliseconds()

	exitCode := 0
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return &SkillScriptResult{
				ExitCode:   -1,
				Stdout:     stdoutBuf.String(),
				Stderr:     stderrBuf.String(),
				DurationMs: elapsed,
			}, fmt.Errorf("script execution failed: %w", runErr)
		}
	}

	return &SkillScriptResult{
		ExitCode:   exitCode,
		Stdout:     stdoutBuf.String(),
		Stderr:     stderrBuf.String(),
		DurationMs: elapsed,
	}, nil
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	if l.limit <= 0 {
		return l.buf.Write(p)
	}
	remain := l.limit - l.buf.Len()
	if remain > 0 {
		if len(p) > remain {
			_, _ = l.buf.Write(p[:remain])
			l.truncated = true
		} else {
			_, _ = l.buf.Write(p)
		}
	} else {
		l.truncated = true
	}
	return origLen, nil
}

func (l *limitedBuffer) String() string {
	if l.truncated {
		return l.buf.String() + "\n...[output truncated]"
	}
	return l.buf.String()
}

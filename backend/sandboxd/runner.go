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
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

var ErrSandboxBusy = errors.New("sandbox concurrency limit reached")

// Config controls the standalone sandbox daemon runner.
type Config struct {
	WorkRoot               string
	CacheDir               string
	MaxCacheBytes          int64
	MaxConcurrency         int
	PythonPath             string
	NodePath               string
	BwrapPath              string
	AllowUnisolatedForTest bool // Strictly for CI/unit tests where userns/bwrap is unavailable.
}

// Runner executes Python/JavaScript evaluations and Skill scripts inside isolated sandboxes.
type Runner struct {
	cfg             Config
	cache           *BlobCache
	sem             chan struct{}
	activeRuns      atomic.Int64
	bwrapAvailable  bool
	pythonAvailable bool
	nodeAvailable   bool
}

// NewRunner constructs a sandbox Runner and probes runtime/isolation availability.
func NewRunner(cfg Config) (*Runner, error) {
	if cfg.WorkRoot == "" {
		cfg.WorkRoot = filepath.Join(os.TempDir(), "newcoze-sandbox-runs")
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = filepath.Join(os.TempDir(), "newcoze-sandbox-cache")
	}
	if cfg.MaxConcurrency <= 0 {
		cfg.MaxConcurrency = 8
	}
	if cfg.PythonPath == "" {
		if p, err := exec.LookPath("python3"); err == nil {
			cfg.PythonPath = p
		} else {
			cfg.PythonPath = "python3"
		}
	}
	if cfg.NodePath == "" {
		if p, err := exec.LookPath("node"); err == nil {
			cfg.NodePath = p
		} else {
			cfg.NodePath = "node"
		}
	}
	if cfg.BwrapPath == "" {
		if p, err := exec.LookPath("bwrap"); err == nil {
			cfg.BwrapPath = p
		}
	}

	if err := os.MkdirAll(cfg.WorkRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create sandbox work root: %w", err)
	}
	cache, err := NewBlobCache(cfg.CacheDir, cfg.MaxCacheBytes)
	if err != nil {
		return nil, err
	}

	r := &Runner{
		cfg:   cfg,
		cache: cache,
		sem:   make(chan struct{}, cfg.MaxConcurrency),
	}
	r.bwrapAvailable = probeBwrap(cfg.BwrapPath)
	r.pythonAvailable = probeExec(cfg.PythonPath, "--version")
	r.nodeAvailable = probeExec(cfg.NodePath, "--version")

	if !r.bwrapAvailable && !cfg.AllowUnisolatedForTest {
		return nil, fmt.Errorf("bubblewrap (bwrap) isolation is unavailable; refusing to start unisolated sandbox")
	}
	return r, nil
}

func probeExec(bin string, args ...string) bool {
	if bin == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, bin, args...).Run() == nil
}

func probeBwrap(bwrapPath string) bool {
	if bwrapPath == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bwrapPath,
		"--ro-bind", "/", "/",
		"--unshare-pid",
		"--unshare-net",
		"--die-with-parent",
		"--", "true",
	)
	return cmd.Run() == nil
}

// Health reports runner status and capacity metrics.
func (r *Runner) Health() sandboxproto.HealthResponse {
	blobs, bytes := r.cache.Stats()
	mode := "bwrap"
	if !r.bwrapAvailable {
		mode = "unisolated_test"
	}
	return sandboxproto.HealthResponse{
		Status:          "ok",
		IsolationMode:   mode,
		BwrapAvailable:  r.bwrapAvailable,
		PythonAvailable: r.pythonAvailable,
		NodeAvailable:   r.nodeAvailable,
		ActiveRuns:      r.activeRuns.Load(),
		MaxConcurrency:  r.cfg.MaxConcurrency,
		CacheBlobs:      blobs,
		CacheBytes:      bytes,
	}
}

func (r *Runner) acquireSlot() (func(), error) {
	select {
	case r.sem <- struct{}{}:
		r.activeRuns.Add(1)
		return func() {
			r.activeRuns.Add(-1)
			<-r.sem
		}, nil
	default:
		return nil, ErrSandboxBusy
	}
}

func clampLimits(timeoutSec float64, memMB int64, maxOut int) (time.Duration, int64, int) {
	if timeoutSec <= 0 {
		timeoutSec = sandboxproto.DefaultTimeoutSeconds
	}
	if timeoutSec > sandboxproto.MaxTimeoutSeconds {
		timeoutSec = sandboxproto.MaxTimeoutSeconds
	}
	if memMB <= 0 {
		memMB = sandboxproto.DefaultMemoryLimitMB
	}
	if memMB > sandboxproto.MaxMemoryLimitMB {
		memMB = sandboxproto.MaxMemoryLimitMB
	}
	if maxOut <= 0 {
		maxOut = sandboxproto.DefaultMaxOutputBytes
	}
	if maxOut > 4*1024*1024 {
		maxOut = 4 * 1024 * 1024
	}
	return time.Duration(timeoutSec * float64(time.Second)), memMB, maxOut
}

const pythonEvalHarness = `import asyncio
import importlib.util
import json
import os
import resource
import sys

def _apply_limits():
    try:
        cpu_s = int(os.environ.get("SANDBOX_CPU_LIMIT", "30"))
        if cpu_s > 0:
            resource.setrlimit(resource.RLIMIT_CPU, (cpu_s, cpu_s + 2))
        fsize = int(os.environ.get("SANDBOX_FSIZE_BYTES", str(64 * 1024 * 1024)))
        resource.setrlimit(resource.RLIMIT_FSIZE, (fsize, fsize))
        resource.setrlimit(resource.RLIMIT_NOFILE, (256, 256))
    except Exception:
        pass

class Args:
    def __init__(self, params):
        self.params = params

class Output(dict):
    pass

def _run():
    _apply_limits()
    params_path = os.environ["SANDBOX_PARAMS_FILE"]
    user_path = os.environ["SANDBOX_USER_FILE"]
    result_path = os.environ["SANDBOX_RESULT_FILE"]
    with open(params_path, "r", encoding="utf-8") as pf:
        params = json.load(pf)
    ns = {"Args": Args, "Output": Output}
    with open(user_path, "r", encoding="utf-8") as uf:
        source = uf.read()
    exec(compile(source, "main.py", "exec"), ns)
    main_fn = ns.get("main")
    if main_fn is None or not callable(main_fn):
        raise RuntimeError("function main(args) is not defined")
    out = main_fn(Args(params))
    if asyncio.iscoroutine(out):
        out = asyncio.run(out)
    if not isinstance(out, dict):
        raise TypeError(f"main() must return a dict/object, got {type(out).__name__}")
    with open(result_path, "w", encoding="utf-8") as rf:
        json.dump(out, rf, ensure_ascii=False)

if __name__ == "__main__":
    try:
        _run()
    except Exception as exc:
        print(f"{type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(1)
`

const jsEvalHarness = `'use strict';
const fs = require('fs');
const vm = require('vm');
const path = require('path');

async function run() {
  const paramsPath = process.env.SANDBOX_PARAMS_FILE;
  const userPath = process.env.SANDBOX_USER_FILE;
  const resultPath = process.env.SANDBOX_RESULT_FILE;

  const params = JSON.parse(fs.readFileSync(paramsPath, 'utf8'));
  let source = fs.readFileSync(userPath, 'utf8');

  // Support both "export async function main(...)" and plain "async function main(...)"
  source = source
    .replace(/^\s*export\s+default\s+/gm, 'module.exports = ')
    .replace(/^\s*export\s+(async\s+)?function\s+main\b/gm, '$1function main')
    .replace(/^\s*export\s+const\s+main\b/gm, 'const main');

  const wrapped = source + '\n;module.exports = (typeof main === "function") ? main : (module.exports && typeof module.exports.main === "function" ? module.exports.main : module.exports);\n';
  const mod = { exports: {} };
  const fn = new Function('require', 'module', 'exports', '__filename', '__dirname', wrapped);
  fn(require, mod, mod.exports, userPath, path.dirname(userPath));

  const mainFn = typeof mod.exports === 'function' ? mod.exports : (mod.exports && mod.exports.main);
  if (typeof mainFn !== 'function') {
    throw new Error('function main({ params }) is not defined');
  }
  const out = await mainFn({ params });
  if (out === null || typeof out !== 'object' || Array.isArray(out)) {
    throw new TypeError('main() must return a plain object');
  }
  fs.writeFileSync(resultPath, JSON.stringify(out), 'utf8');
}

run().catch(err => {
  console.error(err && err.stack ? err.stack : String(err));
  process.exit(1);
});
`

// Eval runs a stateless workflow code node function (Python or JavaScript).
func (r *Runner) Eval(ctx context.Context, req *sandboxproto.EvalRequest) (*sandboxproto.EvalResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("eval request is nil")
	}
	lang := strings.ToLower(strings.TrimSpace(req.Language))
	if lang != sandboxproto.LangPython && lang != sandboxproto.LangJavaScript {
		return nil, fmt.Errorf("unsupported language: %q (supported: python, javascript)", req.Language)
	}
	release, err := r.acquireSlot()
	if err != nil {
		return nil, err
	}
	defer release()

	timeout, memMB, maxOut := clampLimits(req.TimeoutSeconds, req.MemoryLimitMB, req.MaxOutputBytes)

	runDir, err := os.MkdirTemp(r.cfg.WorkRoot, "eval-*")
	if err != nil {
		return nil, fmt.Errorf("create eval dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(runDir) }()

	codeDir := filepath.Join(runDir, "code")
	outDir := filepath.Join(runDir, "out")
	if err := os.MkdirAll(codeDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}

	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	paramsBytes, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal params: %w", err)
	}
	if err := os.WriteFile(filepath.Join(codeDir, "params.json"), paramsBytes, 0o444); err != nil {
		return nil, err
	}

	var (
		harnessName string
		userName    string
		execBin     string
		execArgs    []string
	)
	if lang == sandboxproto.LangPython {
		harnessName = "harness.py"
		userName = "main.py"
		if err := os.WriteFile(filepath.Join(codeDir, harnessName), []byte(pythonEvalHarness), 0o444); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(codeDir, userName), []byte(req.Code), 0o444); err != nil {
			return nil, err
		}
		execBin = r.cfg.PythonPath
		execArgs = []string{"-I", "/code/" + harnessName}
	} else {
		harnessName = "harness.js"
		userName = "main.js"
		if err := os.WriteFile(filepath.Join(codeDir, harnessName), []byte(jsEvalHarness), 0o444); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(codeDir, userName), []byte(req.Code), 0o444); err != nil {
			return nil, err
		}
		execBin = r.cfg.NodePath
		execArgs = []string{fmt.Sprintf("--max-old-space-size=%d", memMB), "/code/" + harnessName}
	}

	inSandboxCodeDir := "/code"
	inSandboxOutDir := "/out"
	if !r.bwrapAvailable {
		inSandboxCodeDir = codeDir
		inSandboxOutDir = outDir
		if lang == sandboxproto.LangPython {
			execArgs = []string{"-I", filepath.Join(codeDir, harnessName)}
		} else {
			execArgs = []string{fmt.Sprintf("--max-old-space-size=%d", memMB), filepath.Join(codeDir, harnessName)}
		}
	}

	env := r.baseSandboxEnv(timeout, memMB)
	env = append(env,
		"SANDBOX_PARAMS_FILE="+filepath.Join(inSandboxCodeDir, "params.json"),
		"SANDBOX_USER_FILE="+filepath.Join(inSandboxCodeDir, userName),
		"SANDBOX_RESULT_FILE="+filepath.Join(inSandboxOutDir, "__result__.json"),
	)

	spec := processSpec{
		bin:         execBin,
		args:        execArgs,
		workDir:     "/tmp",
		env:         env,
		timeout:     timeout,
		memoryMB:    memMB,
		maxOutput:   maxOut,
		allowNet:    req.AllowNet,
		roBinds:     []bindMount{{host: codeDir, guest: "/code"}},
		rwBinds:     []bindMount{{host: outDir, guest: "/out"}},
		unisolatedC: codeDir,
	}

	res := r.runIsolated(ctx, spec)
	resp := &sandboxproto.EvalResponse{
		Stdout:     res.stdout,
		Stderr:     res.stderr,
		DurationMs: res.durationMs,
	}
	if res.err != nil {
		resp.Error = res.err.Error()
		return resp, nil
	}

	resultBytes, readErr := os.ReadFile(filepath.Join(outDir, "__result__.json"))
	if readErr != nil {
		resp.Error = fmt.Sprintf("script exited without producing result JSON (stderr=%s)", res.stderr)
		return resp, nil
	}
	dec := json.NewDecoder(bytes.NewReader(resultBytes))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err != nil {
		resp.Error = fmt.Sprintf("invalid result JSON: %v", err)
		return resp, nil
	}
	resp.Result = parsed
	return resp, nil
}

// Exec runs an Agent Skill script with read-only /skills/<slug> and read-only /workspace/<slug> mounts.
func (r *Runner) Exec(ctx context.Context, req *sandboxproto.ExecRequest) (*sandboxproto.ExecResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("exec request is nil")
	}
	skillSlug, err := NormalizeSlug(req.SkillSlug)
	if err != nil {
		return nil, fmt.Errorf("invalid skill_slug: %w", err)
	}
	scriptRel, err := NormalizeSafeRelPath(req.ScriptPath)
	if err != nil {
		return nil, fmt.Errorf("invalid script_path: %w", err)
	}
	if !strings.HasPrefix(scriptRel, "scripts/") {
		return nil, fmt.Errorf("only scripts under scripts/ may be executed (got %q)", scriptRel)
	}

	release, err := r.acquireSlot()
	if err != nil {
		return nil, err
	}
	defer release()

	timeout, memMB, maxOut := clampLimits(req.TimeoutSeconds, req.MemoryLimitMB, req.MaxOutputBytes)

	runDir, err := os.MkdirTemp(r.cfg.WorkRoot, "exec-*")
	if err != nil {
		return nil, fmt.Errorf("create exec dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(runDir) }()

	skillHostDir := filepath.Join(runDir, "skills", skillSlug)
	workspaceHostRoot := filepath.Join(runDir, "workspace")
	outHostDir := filepath.Join(runDir, "out")
	if err := os.MkdirAll(skillHostDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(workspaceHostRoot, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outHostDir, 0o755); err != nil {
		return nil, err
	}

	// 1. Stage Skill files (read-only mount into /skills/<slug>).
	scriptFound := false
	for _, sf := range req.SkillFiles {
		rel, pErr := NormalizeSafeRelPath(sf.Path)
		if pErr != nil {
			return nil, fmt.Errorf("invalid skill file path %q: %w", sf.Path, pErr)
		}
		raw, dErr := base64.StdEncoding.DecodeString(sf.ContentBase64)
		if dErr != nil {
			return nil, fmt.Errorf("decode skill file %s: %w", rel, dErr)
		}
		dest := filepath.Join(skillHostDir, filepath.FromSlash(rel))
		if !strings.HasPrefix(dest, skillHostDir+string(filepath.Separator)) {
			return nil, fmt.Errorf("skill file escapes root: %s", rel)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		mode := os.FileMode(0o444)
		if sf.Executable || strings.HasPrefix(rel, "scripts/") {
			mode = 0o555
		}
		if err := os.WriteFile(dest, raw, mode); err != nil {
			return nil, err
		}
		if rel == scriptRel {
			scriptFound = true
		}
	}
	if !scriptFound {
		return nil, fmt.Errorf("script %q not found in skill %q", scriptRel, skillSlug)
	}

	// 2. Materialize read-only Workspace FileBox mounts into /workspace/<box_slug> (files 0444, noexec).
	seenMounts := make(map[string]bool, len(req.Mounts))
	for _, m := range req.Mounts {
		slug, sErr := NormalizeSlug(m.Slug)
		if sErr != nil {
			return nil, fmt.Errorf("invalid mount slug %q: %w", m.Slug, sErr)
		}
		if seenMounts[slug] {
			continue
		}
		seenMounts[slug] = true
		boxDir := filepath.Join(workspaceHostRoot, slug)
		if err := r.cache.MaterializeMount(ctx, boxDir, m.Files); err != nil {
			return nil, fmt.Errorf("mount workspace %q: %w", slug, err)
		}
	}

	guestSkillDir := filepath.Join("/skills", skillSlug)
	guestWorkspaceDir := "/workspace"
	guestOutDir := "/out"
	if !r.bwrapAvailable {
		guestSkillDir = skillHostDir
		guestWorkspaceDir = workspaceHostRoot
		guestOutDir = outHostDir
	}
	guestScriptPath := filepath.Join(guestSkillDir, filepath.FromSlash(scriptRel))

	ext := strings.ToLower(filepath.Ext(scriptRel))
	var execBin string
	var execArgs []string
	switch ext {
	case ".py":
		execBin = r.cfg.PythonPath
		execArgs = append([]string{guestScriptPath}, req.Args...)
	case ".js", ".mjs":
		execBin = r.cfg.NodePath
		execArgs = append([]string{fmt.Sprintf("--max-old-space-size=%d", memMB), guestScriptPath}, req.Args...)
	case ".sh":
		execBin = "/bin/sh"
		execArgs = append([]string{guestScriptPath}, req.Args...)
	default:
		return nil, fmt.Errorf("unsupported script extension %q (supported: .py, .js, .mjs, .sh)", ext)
	}

	env := r.baseSandboxEnv(timeout, memMB)
	env = append(env,
		"SKILL_DIR="+guestSkillDir,
		"SKILL_SLUG="+skillSlug,
		"WORKSPACE_DIR="+guestWorkspaceDir,
		"OUT_DIR="+guestOutDir,
	)

	var stdinBytes []byte
	if req.Input != nil {
		if b, mErr := json.Marshal(req.Input); mErr == nil {
			stdinBytes = b
			env = append(env, "SKILL_ARGS="+string(b))
		}
	}

	spec := processSpec{
		bin:       execBin,
		args:      execArgs,
		workDir:   guestSkillDir,
		env:       env,
		stdin:     stdinBytes,
		timeout:   timeout,
		memoryMB:  memMB,
		maxOutput: maxOut,
		allowNet:  req.AllowNet,
		roBinds: []bindMount{
			{host: skillHostDir, guest: filepath.Join("/skills", skillSlug)},
			{host: workspaceHostRoot, guest: "/workspace"},
		},
		rwBinds: []bindMount{
			{host: outHostDir, guest: "/out"},
		},
		unisolatedC: skillHostDir,
	}

	res := r.runIsolated(ctx, spec)
	artifacts, artErr := collectArtifacts(outHostDir)
	resp := &sandboxproto.ExecResponse{
		ExitCode:   res.exitCode,
		Stdout:     res.stdout,
		Stderr:     res.stderr,
		DurationMs: res.durationMs,
		Artifacts:  artifacts,
	}
	if res.err != nil {
		resp.Error = res.err.Error()
	} else if artErr != nil {
		resp.Error = artErr.Error()
	}
	return resp, nil
}

type bindMount struct {
	host  string
	guest string
}

type processSpec struct {
	bin         string
	args        []string
	workDir     string
	env         []string
	stdin       []byte
	timeout     time.Duration
	memoryMB    int64
	maxOutput   int
	allowNet    bool
	roBinds     []bindMount
	rwBinds     []bindMount
	unisolatedC string
}

type processResult struct {
	exitCode   int
	stdout     string
	stderr     string
	durationMs int64
	err        error
}

func (r *Runner) baseSandboxEnv(timeout time.Duration, memMB int64) []string {
	pathVal := os.Getenv("PATH")
	if pathVal == "" {
		pathVal = "/app/.venv/bin:/usr/local/bin:/usr/bin:/bin"
	}
	env := []string{
		"PATH=" + pathVal,
		"HOME=/tmp",
		"TMPDIR=/tmp",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
		"PYTHONDONTWRITEBYTECODE=1",
		"SANDBOX_CPU_LIMIT=" + strconv.Itoa(int(timeout.Seconds())+1),
		"SANDBOX_MEM_MB=" + strconv.FormatInt(memMB, 10),
	}
	if ssl := os.Getenv("SSL_CERT_FILE"); ssl != "" {
		env = append(env, "SSL_CERT_FILE="+ssl)
	}
	return env
}

func (r *Runner) runIsolated(ctx context.Context, spec processSpec) processResult {
	runCtx, cancel := context.WithTimeout(ctx, spec.timeout)
	defer cancel()

	var cmd *exec.Cmd
	if r.bwrapAvailable {
		bwrapArgs := r.buildBwrapArgs(spec)
		cmd = exec.CommandContext(runCtx, r.cfg.BwrapPath, bwrapArgs...)
	} else {
		cmd = exec.CommandContext(runCtx, spec.bin, spec.args...)
		cmd.Dir = spec.unisolatedC
	}
	cmd.Env = spec.env
	if len(spec.stdin) > 0 {
		cmd.Stdin = bytes.NewReader(spec.stdin)
	}

	// Put child in its own process group so timeout/OOM kills all descendants cleanly.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdoutBuf := &limitedBuffer{limit: spec.maxOutput}
	stderrBuf := &limitedBuffer{limit: spec.maxOutput}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return processResult{
			exitCode:   -1,
			durationMs: time.Since(start).Milliseconds(),
			err:        fmt.Errorf("start sandbox process: %w", err),
		}
	}

	pgid := cmd.Process.Pid
	var oomKilled atomic.Bool
	doneCh := make(chan struct{})

	// Watchdog: enforce memory RSS ceiling across the process group and clean PGID kill on cancel.
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		memLimitKB := spec.memoryMB * 1024
		for {
			select {
			case <-doneCh:
				return
			case <-runCtx.Done():
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
				return
			case <-ticker.C:
				if memLimitKB > 0 && readProcGroupRSSKB(pgid) > memLimitKB {
					oomKilled.Store(true)
					_ = syscall.Kill(-pgid, syscall.SIGKILL)
					return
				}
			}
		}
	}()

	waitErr := cmd.Wait()
	close(doneCh)
	// Ensure no stray children survive in the process group.
	_ = syscall.Kill(-pgid, syscall.SIGKILL)

	elapsed := time.Since(start).Milliseconds()

	if oomKilled.Load() {
		return processResult{
			exitCode:   137,
			stdout:     stdoutBuf.String(),
			stderr:     stderrBuf.String(),
			durationMs: elapsed,
			err:        fmt.Errorf("execution exceeded memory limit (%d MB)", spec.memoryMB),
		}
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return processResult{
			exitCode:   124,
			stdout:     stdoutBuf.String(),
			stderr:     stderrBuf.String(),
			durationMs: elapsed,
			err:        fmt.Errorf("execution timed out after %v", spec.timeout),
		}
	}

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
			return processResult{
				exitCode:   exitCode,
				stdout:     stdoutBuf.String(),
				stderr:     stderrBuf.String(),
				durationMs: elapsed,
				err:        fmt.Errorf("process exited with code %d: %s", exitCode, strings.TrimSpace(stderrBuf.String())),
			}
		}
		return processResult{
			exitCode:   -1,
			stdout:     stdoutBuf.String(),
			stderr:     stderrBuf.String(),
			durationMs: elapsed,
			err:        waitErr,
		}
	}

	return processResult{
		exitCode:   exitCode,
		stdout:     stdoutBuf.String(),
		stderr:     stderrBuf.String(),
		durationMs: elapsed,
	}
}

func (r *Runner) buildBwrapArgs(spec processSpec) []string {
	args := []string{
		"--unshare-all",
		"--die-with-parent",
		"--new-session",
		"--cap-drop", "ALL",
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
	}
	if spec.allowNet {
		args = append(args, "--share-net")
	}

	// Minimal read-only system paths needed for python3, node, sh, and TLS certs.
	roSystemPaths := []string{
		"/usr", "/lib", "/lib64", "/bin", "/sbin",
		"/app/.venv",
		"/etc/ssl", "/etc/ca-certificates", "/etc/ld.so.cache", "/etc/ld.so.conf", "/etc/alternatives",
	}
	if spec.allowNet {
		roSystemPaths = append(roSystemPaths, "/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf")
	}
	for _, p := range roSystemPaths {
		if _, err := os.Stat(p); err == nil {
			args = append(args, "--ro-bind", p, p)
		}
	}

	for _, b := range spec.roBinds {
		args = append(args, "--ro-bind", b.host, b.guest)
	}
	for _, b := range spec.rwBinds {
		args = append(args, "--bind", b.host, b.guest)
	}

	if spec.workDir != "" {
		args = append(args, "--chdir", spec.workDir)
	}
	args = append(args, "--", spec.bin)
	args = append(args, spec.args...)
	return args
}

// readProcGroupRSSKB sums VmRSS (in KiB) for all processes in the given Linux process group.
func readProcGroupRSSKB(pgid int) int64 {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	var totalKB int64
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 0 {
			continue
		}
		p, err := syscall.Getpgid(pid)
		if err != nil || p != pgid {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", ent.Name(), "status"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if kb, pErr := strconv.ParseInt(fields[1], 10, 64); pErr == nil {
						totalKB += kb
					}
				}
				break
			}
		}
	}
	return totalKB
}

func collectArtifacts(outDir string) ([]sandboxproto.ArtifactFile, error) {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, nil
	}
	var (
		artifacts  []sandboxproto.ArtifactFile
		totalBytes int64
	)
	for _, ent := range entries {
		if ent.IsDir() || ent.Name() == "__result__.json" {
			continue
		}
		if len(artifacts) >= sandboxproto.MaxArtifactCount {
			break
		}
		fullPath := filepath.Join(outDir, ent.Name())
		info, err := os.Lstat(fullPath)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		if totalBytes+info.Size() > sandboxproto.MaxArtifactsTotalSize {
			return artifacts, fmt.Errorf("output artifacts exceed total size limit (%d bytes)", sandboxproto.MaxArtifactsTotalSize)
		}
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		totalBytes += int64(len(data))
		artifacts = append(artifacts, sandboxproto.ArtifactFile{
			Name:          ent.Name(),
			ContentType:   http.DetectContentType(data),
			SizeBytes:     int64(len(data)),
			ContentBase64: base64.StdEncoding.EncodeToString(data),
		})
	}
	return artifacts, nil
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

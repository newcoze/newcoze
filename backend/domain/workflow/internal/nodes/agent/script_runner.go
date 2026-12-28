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
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	crossskill "github.com/newcoze/newcoze/backend/crossdomain/skill"
	fileboxentity "github.com/newcoze/newcoze/backend/domain/filebox/entity"
	fileboxsvc "github.com/newcoze/newcoze/backend/domain/filebox/service"
	skillsvc "github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

type SkillScriptArtifact struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	TextPreview string `json:"text_preview,omitempty"`
}

type SkillScriptResult struct {
	ExitCode   int                   `json:"exit_code"`
	Stdout     string                `json:"stdout"`
	Stderr     string                `json:"stderr"`
	DurationMs int64                 `json:"duration_ms"`
	Artifacts  []SkillScriptArtifact `json:"artifacts,omitempty"`
}

// RunSkillScript executes a Skill script inside the standalone remote newcoze-sandbox cluster.
// Skill files are mounted read-only at /skills/<slug> and bound FileBoxes are mounted strictly
// read-only (noexec) at /workspace/<box_slug> via SHA-256 cached HMAC-signed blob URLs.
// Local/in-process script execution is intentionally never used.
func RunSkillScript(
	ctx context.Context,
	spaceID int64,
	resolved *skillsvc.ResolvedSkill,
	fileBoxes []*fileboxentity.ResolvedFileBox,
	scriptPath string,
	cliArgs []string,
	jsonInput any,
) (*SkillScriptResult, error) {
	if resolved == nil {
		return nil, fmt.Errorf("skill is not resolved")
	}
	client := coderunner.GetSandboxClient()
	if client == nil {
		return nil, fmt.Errorf("remote sandbox client is not initialized")
	}

	normPath, err := skillsvc.NormalizeFilePath(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("invalid script path: %w", err)
	}
	if !strings.HasPrefix(normPath, "scripts/") {
		return nil, fmt.Errorf("only files inside scripts/ may be executed (got %q)", normPath)
	}

	ext := strings.ToLower(filepath.Ext(normPath))
	switch ext {
	case ".py", ".js", ".mjs", ".sh":
	default:
		return nil, fmt.Errorf("unsupported script extension %q (supported: .py, .js, .mjs, .sh)", ext)
	}

	skillSvc := crossskill.DefaultSVC()
	inlineFiles := make([]sandboxproto.InlineFile, 0, len(resolved.Files))
	targetExists := false
	for _, f := range resolved.Files {
		cleanRel, nErr := skillsvc.NormalizeFilePath(f.Path)
		if nErr != nil {
			continue
		}
		var data []byte
		if !f.IsBinary {
			data = []byte(f.Content)
		} else if skillSvc != nil {
			data, err = skillSvc.ReadFileBytes(ctx, f)
			if err != nil {
				return nil, fmt.Errorf("failed to read skill binary file %s: %w", cleanRel, err)
			}
		}
		if cleanRel == normPath {
			targetExists = true
		}
		inlineFiles = append(inlineFiles, sandboxproto.InlineFile{
			Path:          cleanRel,
			ContentBase64: base64.StdEncoding.EncodeToString(data),
			Executable:    strings.HasPrefix(cleanRel, "scripts/"),
		})
	}
	if !targetExists {
		return nil, fmt.Errorf("script %q not found in skill %q", normPath, resolved.Slug)
	}

	// Build strictly read-only workspace FileBox mounts with short-lived HMAC-signed blob URLs.
	callbackBase := client.CallbackBaseURL()
	mounts := make([]sandboxproto.ReadOnlyMount, 0, len(fileBoxes))
	for _, fb := range fileBoxes {
		if fb == nil {
			continue
		}
		mountFiles := make([]sandboxproto.RemoteBlobFile, 0, len(fb.Files))
		for _, entry := range fb.Files {
			if entry == nil || entry.SHA256 == "" {
				continue
			}
			signedURL, sErr := fileboxsvc.SignSandboxBlobURL(callbackBase, entry.SHA256, 15*time.Minute)
			if sErr != nil {
				return nil, fmt.Errorf("sign workspace blob %s: %w", entry.Path, sErr)
			}
			mountFiles = append(mountFiles, sandboxproto.RemoteBlobFile{
				Path:        entry.Path,
				SHA256:      entry.SHA256,
				SizeBytes:   entry.SizeBytes,
				DownloadURL: signedURL,
			})
		}
		mounts = append(mounts, sandboxproto.ReadOnlyMount{
			Slug:  fb.Slug,
			Files: mountFiles,
		})
	}

	var routingKey string
	if spaceID > 0 {
		routingKey = fmt.Sprintf("space:%d", spaceID)
	}

	resp, err := client.Exec(ctx, &sandboxproto.ExecRequest{
		SkillSlug:  resolved.Slug,
		ScriptPath: normPath,
		Args:       cliArgs,
		Input:      jsonInput,
		SkillFiles: inlineFiles,
		Mounts:     mounts,
		RoutingKey: routingKey,
	})
	if err != nil {
		return nil, fmt.Errorf("sandbox script execution failed: %w", err)
	}

	out := &SkillScriptResult{
		ExitCode:   resp.ExitCode,
		Stdout:     resp.Stdout,
		Stderr:     resp.Stderr,
		DurationMs: resp.DurationMs,
	}
	for _, a := range resp.Artifacts {
		art := SkillScriptArtifact{
			Name:        a.Name,
			ContentType: a.ContentType,
			SizeBytes:   a.SizeBytes,
		}
		if strings.HasPrefix(a.ContentType, "text/") || strings.Contains(a.ContentType, "json") {
			if raw, decErr := base64.StdEncoding.DecodeString(a.ContentBase64); decErr == nil {
				preview := string(raw)
				if len(preview) > 4096 {
					preview = preview[:4096] + "\n...[truncated]"
				}
				art.TextPreview = preview
			}
		}
		out.Artifacts = append(out.Artifacts, art)
	}
	if resp.Error != "" && out.ExitCode == 0 {
		return out, fmt.Errorf("sandbox execution error: %s", resp.Error)
	}
	return out, nil
}

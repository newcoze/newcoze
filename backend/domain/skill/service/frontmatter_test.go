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

package service

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/skill/entity"
)

func TestParseAndUpdateSkillMD(t *testing.T) {
	raw := `---
name: go-code-review
description: Perform thorough Go code reviews focusing on correctness and concurrency.
license: Apache-2.0
allowed-tools: Bash(go test:*) Read
metadata:
  author: newcoze
---

# Go Code Review

Check error handling and race conditions.
`
	fm, body, err := ParseSkillMD(raw)
	require.NoError(t, err)
	assert.Equal(t, "go-code-review", fm.Name)
	assert.Equal(t, "Perform thorough Go code reviews focusing on correctness and concurrency.", fm.Description)
	assert.Equal(t, "Apache-2.0", fm.License)
	assert.Equal(t, "Bash(go test:*) Read", fm.AllowedTools)
	assert.Equal(t, "newcoze", fm.Metadata["author"])
	assert.Contains(t, body, "# Go Code Review")

	updated, newFM, err := UpdateSkillMDFrontmatter(raw, "Go Code Review Pro", "Updated description")
	require.NoError(t, err)
	assert.Equal(t, "Go Code Review Pro", newFM.Name)
	assert.Equal(t, "Updated description", newFM.Description)
	assert.Equal(t, "Apache-2.0", newFM.License)
	assert.Contains(t, updated, "# Go Code Review")

	fm2, body2, err := ParseSkillMD(updated)
	require.NoError(t, err)
	assert.Equal(t, "Go Code Review Pro", fm2.Name)
	assert.Equal(t, "Updated description", fm2.Description)
	assert.Contains(t, body2, "Check error handling")
}

func TestParseSkillMDErrors(t *testing.T) {
	_, _, err := ParseSkillMD("# No frontmatter")
	assert.Error(t, err)

	_, _, err = ParseSkillMD("---\nname: only-name\n---\nbody")
	assert.Error(t, err)

	_, _, err = ParseSkillMD("---\ndescription: only-desc\n---\nbody")
	assert.Error(t, err)
}

func TestNormalizeFilePathAndSecurity(t *testing.T) {
	okCases := map[string]string{
		"SKILL.md":                "SKILL.md",
		"./references/guide.md":   "references/guide.md",
		"scripts\\check.py":       "scripts/check.py",
		"assets/templates/a.tmpl": "assets/templates/a.tmpl",
	}
	for in, want := range okCases {
		got, err := NormalizeFilePath(in)
		require.NoError(t, err, "input=%s", in)
		assert.Equal(t, want, got)
	}

	badCases := []string{
		"",
		"/etc/passwd",
		"../secret.txt",
		"scripts/../../escape.py",
		"scripts//double.py",
		"bad\x00name.md",
	}
	for _, bad := range badCases {
		_, err := NormalizeFilePath(bad)
		assert.Error(t, err, "expected error for %q", bad)
	}
}

func TestValidateSlugAndVersion(t *testing.T) {
	assert.NoError(t, ValidateSlug("go-code-review"))
	assert.NoError(t, ValidateSlug("skill1"))
	assert.Error(t, ValidateSlug("Bad_Slug"))
	assert.Error(t, ValidateSlug("bad--slug"))
	assert.Error(t, ValidateSlug("-leading"))
	assert.Error(t, ValidateSlug("trailing-"))

	assert.NoError(t, ValidateVersion("v0.0.1"))
	assert.NoError(t, ValidateVersion("v1.0.0"))
	assert.NoError(t, ValidateVersion("v2.3.4"))
	assert.Error(t, ValidateVersion("1.0.0"))
	assert.Error(t, ValidateVersion("v2.3.4-beta.1"))
	assert.Error(t, ValidateVersion("latest"))
	assert.Error(t, ValidateVersion("v1.0"))
}

func TestIsBinaryDataUTF8Boundary(t *testing.T) {
	// Create valid UTF-8 Chinese text > 8192 bytes where byte 8192 falls inside a 3-byte rune.
	payload := append([]byte("a"), bytes.Repeat([]byte("中"), 3000)...)
	assert.False(t, IsBinaryData(payload))
	assert.True(t, IsBinaryData([]byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x01}))
}

func TestParseSkillMDComplexFrontmatter(t *testing.T) {
	raw := `---
name: complex-skill
description: Skill with sequence and nested map frontmatter
allowed-tools:
  - Read
  - Bash
metadata:
  author: team
  nested:
    env: prod
  tags:
    - a
    - b
---

# Body
`
	fm, body, err := ParseSkillMD(raw)
	require.NoError(t, err)
	assert.Equal(t, "complex-skill", fm.Name)
	assert.Equal(t, "Read, Bash", fm.AllowedTools)
	assert.Equal(t, "team", fm.Metadata["author"])
	assert.Contains(t, fm.Metadata["nested"], `"env":"prod"`)
	assert.Equal(t, "a, b", fm.Metadata["tags"])
	assert.Contains(t, body, "# Body")
}

func TestZipRoundTripAndZipSlipGuard(t *testing.T) {
	skillMD := GenerateDefaultSkillMD("Go Code Review", "Review Go code carefully.")
	input := []*RawImportFile{
		{Path: entity.SkillMDPath, Data: []byte(skillMD)},
		{Path: "references/checklist.md", Data: []byte("- Check err\n")},
		{Path: "scripts/lint.py", Data: []byte("print('ok')\n")},
		{Path: "assets/report.md", Data: []byte("# Report\n")},
	}
	zipBytes, err := BuildZipArchive("go-code-review", input)
	require.NoError(t, err)

	rootSlug, parsed, err := ParseZipArchive(zipBytes)
	require.NoError(t, err)
	assert.Equal(t, "go-code-review", rootSlug)
	require.Len(t, parsed, 4)
	assert.Equal(t, entity.SkillMDPath, parsed[0].Path)
	assert.Equal(t, entity.CategoryAssets, parsed[1].Category)
	assert.Equal(t, entity.CategoryReferences, parsed[2].Category)
	assert.Equal(t, entity.CategoryScripts, parsed[3].Category)

	// Zip-slip attack archive must fail.
	var badBuf bytes.Buffer
	zw := zip.NewWriter(&badBuf)
	w, _ := zw.Create("go-code-review/SKILL.md")
	_, _ = w.Write([]byte(skillMD))
	w2, _ := zw.Create("go-code-review/../../evil.txt")
	_, _ = w2.Write([]byte("pwn"))
	_ = zw.Close()

	_, _, err = ParseZipArchive(badBuf.Bytes())
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "invalid path segment") || strings.Contains(err.Error(), "escapes"))
}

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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/newcoze/newcoze/backend/domain/skill/entity"
)

const (
	MaxSkillFiles      = 200
	MaxTextFileBytes   = 2 * 1024 * 1024  // 2 MB
	MaxBinaryFileBytes = 10 * 1024 * 1024 // 10 MB
	MaxArchiveBytes    = 20 * 1024 * 1024 // 20 MB
)

var (
	slugRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	versionRe = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

// ValidateSlug enforces the open Agent Skills naming rule (lowercase alphanumeric & hyphens, max 64 chars).
func ValidateSlug(slug string) error {
	s := strings.TrimSpace(slug)
	if !slugRe.MatchString(s) {
		return fmt.Errorf("skill slug must match ^[a-z0-9][a-z0-9-]{0,63}$ (got %q)", slug)
	}
	if strings.Contains(s, "--") || strings.HasSuffix(s, "-") {
		return fmt.Errorf("skill slug must not contain consecutive or trailing hyphens (got %q)", slug)
	}
	return nil
}

// Slugify derives a valid Agent Skills slug from a display name or fallback string.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "skill"
	}
	return out
}

// ValidateVersion checks strict semver format (e.g. v0.0.1 or v1.0.0).
func ValidateVersion(v string) error {
	v = strings.TrimSpace(v)
	if !versionRe.MatchString(v) {
		return fmt.Errorf("version must follow semantic versioning format such as v0.0.1 (got %q)", v)
	}
	return nil
}

// NormalizeFilePath validates and normalizes a relative path within a Skill directory.
// Rejects absolute paths, path traversal (".."), control chars, and backslashes.
func NormalizeFilePath(raw string) (string, error) {
	if strings.ContainsAny(raw, "\x00\r\n") {
		return "", fmt.Errorf("file path contains invalid control characters")
	}
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	p = strings.TrimPrefix(p, "./")
	if p == "" {
		return "", fmt.Errorf("file path is required")
	}
	if strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("file path must be relative: %q", raw)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid path segment %q in %q", seg, raw)
		}
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("path escapes skill root: %q", raw)
	}
	if len(cleaned) > 500 {
		return "", fmt.Errorf("file path exceeds maximum length")
	}
	return cleaned, nil
}

// ClassifyFilePath categorizes a normalized skill file path according to the Agent Skills layout.
func ClassifyFilePath(p string) string {
	if p == entity.SkillMDPath {
		return entity.CategorySkillMD
	}
	switch {
	case strings.HasPrefix(p, "scripts/"):
		return entity.CategoryScripts
	case strings.HasPrefix(p, "references/"):
		return entity.CategoryReferences
	case strings.HasPrefix(p, "assets/"):
		return entity.CategoryAssets
	default:
		return entity.CategoryOther
	}
}

// DetectContentType guesses MIME type from path extension and binary flag.
func DetectContentType(filePath string, isBinary bool) string {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".py":
		return "text/x-python"
	case ".sh", ".bash":
		return "text/x-shellscript"
	case ".js", ".mjs":
		return "text/javascript"
	case ".ts":
		return "text/typescript"
	case ".json":
		return "application/json"
	case ".yaml", ".yml":
		return "application/yaml"
	case ".txt":
		return "text/plain"
	}
	if ext != "" {
		if ct := mime.TypeByExtension(ext); ct != "" {
			return ct
		}
	}
	if isBinary {
		return "application/octet-stream"
	}
	return "text/plain"
}

// IsBinaryData returns true when raw bytes appear to be binary rather than UTF-8 text.
func IsBinaryData(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
		// Trim up to 3 trailing bytes so we never split a multi-byte UTF-8 rune at the 8 KB boundary.
		for i := 0; i < 4 && len(sample) > 0; i++ {
			if utf8.Valid(sample) {
				break
			}
			sample = sample[:len(sample)-1]
		}
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample)
}

func stringifyYAMLValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []any:
		parts := make([]string, 0, len(val))
		allScalar := true
		for _, item := range val {
			switch item.(type) {
			case map[string]any, []any:
				allScalar = false
			default:
				s := strings.TrimSpace(fmt.Sprint(item))
				if s != "" {
					parts = append(parts, s)
				}
			}
		}
		if allScalar {
			return strings.Join(parts, ", ")
		}
		if b, err := json.Marshal(val); err == nil {
			return string(b)
		}
		return fmt.Sprint(val)
	case map[string]any:
		if b, err := json.Marshal(val); err == nil {
			return string(b)
		}
		return fmt.Sprint(val)
	default:
		return strings.TrimSpace(fmt.Sprint(val))
	}
}

func extractFrontmatterMetadata(v any) map[string]string {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		if s := stringifyYAMLValue(val); s != "" {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ParseSkillMD parses SKILL.md YAML frontmatter and Markdown body according to the Agent Skills spec.
func ParseSkillMD(raw string) (*entity.Frontmatter, string, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	trimmed := strings.TrimPrefix(normalized, "\uFEFF") // strip optional UTF-8 BOM
	lines := strings.Split(trimmed, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, "", fmt.Errorf("SKILL.md must start with YAML frontmatter delimited by '---'")
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return nil, "", fmt.Errorf("SKILL.md YAML frontmatter is missing closing '---'")
	}
	yamlBlock := strings.Join(lines[1:closeIdx], "\n")
	body := strings.TrimLeft(strings.Join(lines[closeIdx+1:], "\n"), "\n")

	var rawMap map[string]any
	if err := yaml.Unmarshal([]byte(yamlBlock), &rawMap); err != nil {
		return nil, "", fmt.Errorf("invalid SKILL.md YAML frontmatter: %w", err)
	}
	fm := entity.Frontmatter{
		Name:          stringifyYAMLValue(rawMap["name"]),
		Description:   stringifyYAMLValue(rawMap["description"]),
		License:       stringifyYAMLValue(rawMap["license"]),
		Compatibility: stringifyYAMLValue(rawMap["compatibility"]),
		AllowedTools:  stringifyYAMLValue(rawMap["allowed-tools"]),
		Metadata:      extractFrontmatterMetadata(rawMap["metadata"]),
	}
	if fm.Name == "" {
		return nil, "", fmt.Errorf("SKILL.md frontmatter requires non-empty 'name'")
	}
	if fm.Description == "" {
		return nil, "", fmt.Errorf("SKILL.md frontmatter requires non-empty 'description'")
	}

	known := map[string]bool{
		"name": true, "description": true, "license": true,
		"compatibility": true, "allowed-tools": true, "metadata": true,
	}
	extra := make(map[string]any)
	for k, v := range rawMap {
		if !known[k] {
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		fm.Extra = extra
	}
	return &fm, body, nil
}

// GenerateDefaultSkillMD creates a standards-compliant SKILL.md template.
func GenerateDefaultSkillMD(name, description string) string {
	fm := map[string]any{
		"name":        strings.TrimSpace(name),
		"description": strings.TrimSpace(description),
	}
	yml, _ := yaml.Marshal(fm)
	return fmt.Sprintf("---\n%s---\n\n# %s\n\n## 何时使用\n\n%s\n\n## 执行步骤\n\n1. 分析任务目标与上下文。\n2. 按需查阅 `references/` 中的参考文档。\n3. 遵循本规范产出高质量结果。\n",
		string(yml), strings.TrimSpace(name), strings.TrimSpace(description))
}

// UpdateSkillMDFrontmatter updates name/description inside existing SKILL.md frontmatter while preserving body & other fields.
func UpdateSkillMDFrontmatter(raw, name, description string) (string, *entity.Frontmatter, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	trimmed := strings.TrimPrefix(normalized, "\uFEFF")
	fm, body, err := ParseSkillMD(trimmed)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(name) != "" {
		fm.Name = strings.TrimSpace(name)
	}
	if strings.TrimSpace(description) != "" {
		fm.Description = strings.TrimSpace(description)
	}

	outMap := make(map[string]any)
	for k, v := range fm.Extra {
		outMap[k] = v
	}
	outMap["name"] = fm.Name
	outMap["description"] = fm.Description
	if fm.License != "" {
		outMap["license"] = fm.License
	}
	if fm.Compatibility != "" {
		outMap["compatibility"] = fm.Compatibility
	}
	if fm.AllowedTools != "" {
		outMap["allowed-tools"] = fm.AllowedTools
	}
	if len(fm.Metadata) > 0 {
		outMap["metadata"] = fm.Metadata
	}

	yml, err := yaml.Marshal(outMap)
	if err != nil {
		return "", nil, err
	}
	rebuilt := fmt.Sprintf("---\n%s---\n\n%s", string(yml), body)
	return rebuilt, fm, nil
}

// RawImportFile represents an extracted file ready to be validated & persisted.
type RawImportFile struct {
	Path        string
	Category    string
	ContentType string
	Data        []byte
	IsBinary    bool
	SHA256      string
}

// ParseZipArchive unpacks a standard Agent Skills zip archive with full zip-slip, symlink, and size protection.
// Supports either root-level SKILL.md or a single top-level skill directory wrapper (<slug>/SKILL.md).
func ParseZipArchive(zipBytes []byte) (rootSlug string, files []*RawImportFile, err error) {
	if len(zipBytes) == 0 {
		return "", nil, fmt.Errorf("zip archive is empty")
	}
	if len(zipBytes) > MaxArchiveBytes {
		return "", nil, fmt.Errorf("zip archive exceeds maximum size (%d bytes)", MaxArchiveBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return "", nil, fmt.Errorf("invalid zip archive: %w", err)
	}

	type rawEntry struct {
		rawPath string
		data    []byte
	}
	var entries []rawEntry
	var totalBytes int64
	topDirs := make(map[string]struct{})
	hasRootFile := false

	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		// Skip macOS metadata artifacts and directory entries.
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, "/.DS_Store") || name == ".DS_Store" {
			continue
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if f.Mode()&0o170000 == 0o120000 { // symlink
			return "", nil, fmt.Errorf("symlinks are not allowed in skill archive: %s", name)
		}
		if len(entries) >= MaxSkillFiles {
			return "", nil, fmt.Errorf("skill archive exceeds maximum file count (%d)", MaxSkillFiles)
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return "", nil, fmt.Errorf("failed to read %s from archive: %w", name, openErr)
		}
		limited := io.LimitReader(rc, MaxBinaryFileBytes+1)
		data, readErr := io.ReadAll(limited)
		_ = rc.Close()
		if readErr != nil {
			return "", nil, fmt.Errorf("failed to read %s: %w", name, readErr)
		}
		if int64(len(data)) > MaxBinaryFileBytes {
			return "", nil, fmt.Errorf("file %s exceeds maximum allowed size", name)
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxArchiveBytes {
			return "", nil, fmt.Errorf("uncompressed archive content exceeds maximum size (%d bytes)", MaxArchiveBytes)
		}

		trimmed := strings.TrimPrefix(name, "./")
		parts := strings.Split(trimmed, "/")
		if len(parts) == 1 {
			hasRootFile = true
		} else {
			topDirs[parts[0]] = struct{}{}
		}
		entries = append(entries, rawEntry{rawPath: trimmed, data: data})
	}

	if len(entries) == 0 {
		return "", nil, fmt.Errorf("skill archive contains no files")
	}

	// If every entry sits under a single top-level directory (e.g. go-code-review/SKILL.md), strip that wrapper dir.
	stripPrefix := ""
	if !hasRootFile && len(topDirs) == 1 {
		for dir := range topDirs {
			stripPrefix = dir + "/"
			rootSlug = dir
		}
	}

	seen := make(map[string]bool, len(entries))
	hasSkillMD := false
	for _, e := range entries {
		rel := strings.TrimPrefix(e.rawPath, stripPrefix)
		norm, normErr := NormalizeFilePath(rel)
		if normErr != nil {
			return "", nil, normErr
		}
		if seen[norm] {
			return "", nil, fmt.Errorf("duplicate file path in archive: %s", norm)
		}
		seen[norm] = true
		if norm == entity.SkillMDPath {
			hasSkillMD = true
		}
		isBin := IsBinaryData(e.data)
		if norm == entity.SkillMDPath {
			isBin = bytes.IndexByte(e.data, 0) >= 0 || !utf8.Valid(e.data)
		}
		if !isBin && int64(len(e.data)) > MaxTextFileBytes {
			return "", nil, fmt.Errorf("text file %s exceeds maximum size (%d bytes)", norm, MaxTextFileBytes)
		}
		files = append(files, &RawImportFile{
			Path:        norm,
			Category:    ClassifyFilePath(norm),
			ContentType: DetectContentType(norm, isBin),
			Data:        e.data,
			IsBinary:    isBin,
			SHA256:      SHA256Hex(e.data),
		})
	}
	if !hasSkillMD {
		return "", nil, fmt.Errorf("skill archive is missing required %s", entity.SkillMDPath)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return rootSlug, files, nil
}

// BuildZipArchive packages a Skill into a standards-compliant zip archive rooted at <slug>/.
func BuildZipArchive(slug string, files []*RawImportFile) ([]byte, error) {
	if err := ValidateSlug(slug); err != nil {
		slug = Slugify(slug)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	sorted := make([]*RawImportFile, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	for _, f := range sorted {
		entryName := path.Join(slug, f.Path)
		w, err := zw.Create(entryName)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

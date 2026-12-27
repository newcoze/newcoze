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

package entity

import (
	"fmt"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
)

const (
	StatusDraft     int16 = 1
	StatusPublished int16 = 2
	StatusOffline   int16 = 3

	VersionStatusActive  int16 = 1
	VersionStatusOffline int16 = 2

	CategorySkillMD    = "skill_md"
	CategoryScripts    = "scripts"
	CategoryReferences = "references"
	CategoryAssets     = "assets"
	CategoryOther      = "other"

	SkillMDPath    = "SKILL.md"
	DefaultIconURI = "default_icon/plugin_default_icon.png"

	VersionLatest = ""
	VersionDraft  = "draft"
)

// Frontmatter represents parsed YAML frontmatter from SKILL.md following the open Agent Skills spec.
type Frontmatter struct {
	Name          string            `json:"name" yaml:"name"`
	Description   string            `json:"description" yaml:"description"`
	License       string            `json:"license,omitempty" yaml:"license,omitempty"`
	Compatibility string            `json:"compatibility,omitempty" yaml:"compatibility,omitempty"`
	AllowedTools  string            `json:"allowed_tools,omitempty" yaml:"allowed-tools,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	Extra         map[string]any    `json:"extra,omitempty" yaml:"-"`
}

// Skill represents a reusable Agent Skill asset inside a workspace.
type Skill struct {
	ID            int64
	SpaceID       int64
	Slug          string
	Name          string
	Description   string
	IconURI       string
	Frontmatter   *Frontmatter
	Status        int16 // 1: draft, 2: published, 3: offline
	LatestVersion string
	PublishedAt   int64
	FileCount     int
	CreatorID     int64
	CreatedAt     int64
	UpdatedAt     int64

	// Optional populated fields on detail requests.
	Files    []*SkillFile
	Versions []*SkillVersion
}

func (s *Skill) IsPublished() bool {
	return s != nil && s.Status == StatusPublished && s.LatestVersion != ""
}

// SkillFile represents a single file inside a Skill directory (SKILL.md, scripts/*, references/*, assets/*).
type SkillFile struct {
	ID          int64  `json:"id,string"`
	SkillID     int64  `json:"skill_id,string"`
	SpaceID     int64  `json:"space_id,string"`
	Path        string `json:"path"`
	Category    string `json:"category"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	IsBinary    bool   `json:"is_binary"`
	Content     string `json:"content,omitempty"`
	ObjectKey   string `json:"object_key,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// SkillVersion represents an immutable published snapshot of a Skill.
type SkillVersion struct {
	ID            int64        `json:"id,string"`
	SkillID       int64        `json:"skill_id,string"`
	SpaceID       int64        `json:"space_id,string"`
	Version       string       `json:"version"`
	ReleaseNote   string       `json:"release_note"`
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	Frontmatter   *Frontmatter `json:"frontmatter,omitempty"`
	FilesSnapshot []*SkillFile `json:"files_snapshot,omitempty"`
	FileCount     int          `json:"file_count"`
	Status        int16        `json:"status"`
	PublisherID   int64        `json:"publisher_id,string"`
	CreatedAt     int64        `json:"created_at"`
}

// ResourceInUseError is returned when deleting a Skill still referenced by workflows.
type ResourceInUseError struct {
	ResourceName         string
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow
}

func (e *ResourceInUseError) Error() string {
	return fmt.Sprintf("Skill「%s」仍被 %d 个工作流引用，无法删除", e.ResourceName, len(e.ReferencingWorkflows))
}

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
	DefaultQuotaBytes int64 = 512 * 1024 * 1024       // 512 MiB
	MaxQuotaBytes     int64 = 10 * 1024 * 1024 * 1024 // 10 GiB
	MaxSingleFileSize int64 = 100 * 1024 * 1024       // 100 MiB
	MaxFilesPerBox    int   = 2000
)

// FileBox represents a workspace-scoped read-only file library bound to Agent nodes.
type FileBox struct {
	ID          int64           `json:"id,string"`
	SpaceID     int64           `json:"space_id,string"`
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	IconURI     string          `json:"icon_uri"`
	QuotaBytes  int64           `json:"quota_bytes"`
	UsedBytes   int64           `json:"used_bytes"`
	FileCount   int             `json:"file_count"`
	CreatorID   int64           `json:"creator_id,string"`
	CreatedAt   int64           `json:"created_at"`
	UpdatedAt   int64           `json:"updated_at"`
	Entries     []*FileBoxEntry `json:"entries,omitempty"`
}

// FileBoxEntry maps a normalized relative path inside a FileBox to an immutable SHA-256 object blob.
type FileBoxEntry struct {
	ID          int64  `json:"id,string"`
	BoxID       int64  `json:"box_id,string"`
	SpaceID     int64  `json:"space_id,string"`
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	ObjectKey   string `json:"object_key"`
	IsText      bool   `json:"is_text"`
	CreatorID   int64  `json:"creator_id,string"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// ResolvedFileBox is an immutable read-only snapshot locked at Agent execution start.
type ResolvedFileBox struct {
	BoxID       int64           `json:"box_id,string"`
	SpaceID     int64           `json:"space_id,string"`
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	SubPath     string          `json:"sub_path,omitempty"`
	Files       []*FileBoxEntry `json:"files"`
}

// ResourceInUseError is returned when deleting a FileBox still referenced by workflows.
type ResourceInUseError struct {
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow
}

func (e *ResourceInUseError) Error() string {
	return fmt.Sprintf("文件库仍被 %d 个工作流引用，无法删除", len(e.ReferencingWorkflows))
}

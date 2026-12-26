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
	"time"

	"gorm.io/gorm"
)

type KnowledgeVersionDependency struct {
	ID              int64          `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	WorkflowID      int64          `gorm:"column:workflow_id" json:"workflow_id"`
	Version         string         `gorm:"column:version" json:"version"`
	ResourceType    int16          `gorm:"column:resource_type" json:"resource_type"`
	ResourceID      int64          `gorm:"column:resource_id" json:"resource_id"`
	ResourceVersion string         `gorm:"column:resource_version" json:"resource_version"`
	ReleaseID       int64          `gorm:"column:release_id" json:"release_id"`
	ManifestHash    string         `gorm:"column:manifest_hash" json:"manifest_hash"`
	CreatedAt       time.Time      `gorm:"column:created_at" json:"created_at"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deleted_at;index" json:"deleted_at"`
}

func (KnowledgeVersionDependency) TableName() string { return "workflow_version_dependency" }

type KnowledgeReleaseLookup struct {
	KBFound         bool
	KBSpaceID       int64
	KBStatus        int32
	KBSourceType    int32 // 0: internal, 1: external
	LatestReleaseID int64
	ReleaseFound    bool
	ReleaseID       int64
	ReleaseVersion  string
	ReleaseStatus   int32
	ManifestHash    string
}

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

package model

const TableNameAPIKey = "api_key"

type APIKey struct {
	ID           int64    `gorm:"column:id;primaryKey" json:"id"`
	SpaceID      int64    `gorm:"column:space_id;not null;default:0" json:"space_id"`
	AllSpaces    bool     `gorm:"column:all_spaces;not null;default:false" json:"all_spaces"`
	SpaceIDs     []int64  `gorm:"column:space_ids;type:jsonb;not null;default:'[]';serializer:json" json:"space_ids"`
	Name         string   `gorm:"column:name;not null" json:"name"`
	KeyPrefix    string   `gorm:"column:key_prefix;not null" json:"key_prefix"`
	KeyHash      string   `gorm:"column:key_hash;not null;uniqueIndex" json:"-"`
	Scopes       []string `gorm:"column:scopes;type:jsonb;not null;default:'[\"*\"]';serializer:json" json:"scopes"`
	Status       int16    `gorm:"column:status;not null;default:1" json:"status"`
	ExpiredAtMs  int64    `gorm:"column:expired_at_ms;not null;default:0" json:"expired_at_ms"`
	LastUsedAtMs int64    `gorm:"column:last_used_at_ms;not null;default:0" json:"last_used_at_ms"`
	CreatedBy    int64    `gorm:"column:created_by;not null;default:0" json:"created_by"`
	CreatedAtMs  int64    `gorm:"column:created_at_ms;not null;default:0" json:"created_at_ms"`
	UpdatedAtMs  int64    `gorm:"column:updated_at_ms;not null;default:0" json:"updated_at_ms"`
}

func (*APIKey) TableName() string { return TableNameAPIKey }

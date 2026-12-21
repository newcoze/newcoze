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

const TableNameSpaceUser = "space_user"

const (
	SpaceRoleEditor int16 = 1
	SpaceRoleViewer int16 = 2
)

type SpaceUser struct {
	ID        int64 `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	SpaceID   int64 `gorm:"column:space_id;not null" json:"space_id"`
	UserID    int64 `gorm:"column:user_id;not null" json:"user_id"`
	RoleType  int16 `gorm:"column:role_type;not null" json:"role_type"` // 1: editor, 2: viewer
	CreatedAt int64 `gorm:"column:created_at;not null;autoCreateTime:milli" json:"created_at"`
	UpdatedAt int64 `gorm:"column:updated_at;not null;autoUpdateTime:milli" json:"updated_at"`
}

func (*SpaceUser) TableName() string { return TableNameSpaceUser }

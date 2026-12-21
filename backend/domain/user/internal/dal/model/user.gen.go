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

import "gorm.io/gorm"

const TableNameUser = "user"

const (
	UserStatusDisabled int16 = 0
	UserStatusActive   int16 = 1
)

type User struct {
	ID          int64          `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	Name        string         `gorm:"column:name;not null" json:"name"`
	UniqueName  string         `gorm:"column:unique_name;not null" json:"unique_name"`
	Email       string         `gorm:"column:email;not null" json:"email"`
	Password    string         `gorm:"column:password;not null" json:"-"`
	Description string         `gorm:"column:description;not null" json:"description"`
	IconURI     string         `gorm:"column:icon_uri;not null" json:"icon_uri"`
	Locale      string         `gorm:"column:locale;not null;default:'zh-CN'" json:"locale"`
	IsAdmin     bool           `gorm:"column:is_admin;not null;default:false" json:"is_admin"`
	Status      int16          `gorm:"column:status;not null;default:1" json:"status"`
	CreatedAt   int64          `gorm:"column:created_at;not null;autoCreateTime:milli" json:"created_at"`
	UpdatedAt   int64          `gorm:"column:updated_at;not null;autoUpdateTime:milli" json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at" json:"deleted_at"`
}

func (*User) TableName() string { return TableNameUser }

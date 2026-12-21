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

const (
	UserStatusDisabled int16 = 0
	UserStatusActive   int16 = 1
)

type User struct {
	UserID int64

	Name        string
	UniqueName  string
	Email       string
	Description string
	IconURI     string
	IconURL     string
	Locale      string
	IsAdmin     bool
	Status      int16
	SessionKey  string // populated transiently only on login response to set cookie

	CreatedAt int64
	UpdatedAt int64
}

type UserBenefit struct {
	UserID        int64
	UserLevel     UserLevel
	UsedCount     int32
	TotalCount    int32
	IsUnlimited   bool
	ResetDatetime int64
	CallQPS       int32
}

type SaasUserData struct {
	UserID    string `json:"user_id"`
	UserName  string `json:"user_name"`
	NickName  string `json:"nick_name"`
	AvatarURL string `json:"avatar_url"`
}

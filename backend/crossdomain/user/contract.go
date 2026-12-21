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

package user

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/user/entity"
)

type EntitySpace = entity.Space
type SpaceRole = entity.SpaceRole

const (
	SpaceRoleNone   = entity.SpaceRoleNone
	SpaceRoleEditor = entity.SpaceRoleEditor
	SpaceRoleViewer = entity.SpaceRoleViewer
)

type User interface {
	GetUserSpaceList(ctx context.Context, userID int64) (spaces []*EntitySpace, err error)
	GetUserSpaceBySpaceID(ctx context.Context, spaceID []int64) (spaces []*EntitySpace, err error)
	GetSpaceUserRole(ctx context.Context, spaceID, userID int64) (SpaceRole, bool, error)
}

var defaultSVC User

func DefaultSVC() User { return defaultSVC }
func SetDefaultSVC(u User) { defaultSVC = u }

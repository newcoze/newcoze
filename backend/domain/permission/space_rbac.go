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

// Package permission provides strict, fail-closed space-scoped RBAC checks.
// Rules:
// - Admins are NOT automatically members of any space.
// - ActionRead requires membership (editor=1 or viewer=2).
// - ActionWrite requires editor=1.
// - Invalid/zero spaceID or missing resource ALWAYS denies access.
package permission

import (
	"context"
	"errors"

	crossuser "github.com/newcoze/newcoze/backend/crossdomain/user"
)

var (
	ErrForbidden     = errors.New("forbidden: insufficient space permission")
	ErrSpaceMismatch = errors.New("forbidden: resource does not belong to target space")
)

// RequireSpaceRole verifies that userID belongs to spaceID and holds the required role for action.
func RequireSpaceRole(ctx context.Context, spaceID, userID int64, action Action) error {
	if spaceID <= 0 || userID <= 0 {
		return ErrForbidden
	}
	u := crossuser.DefaultSVC()
	if u == nil {
		return ErrForbidden
	}
	role, ok, err := u.GetSpaceUserRole(ctx, spaceID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return CheckRoleForAction(role, action)
}

// CheckRoleForAction checks whether a space role permits the given action.
func CheckRoleForAction(role crossuser.SpaceRole, action Action) error {
	switch action {
	case ActionRead:
		if role == crossuser.SpaceRoleEditor || role == crossuser.SpaceRoleViewer {
			return nil
		}
	case ActionWrite:
		if role == crossuser.SpaceRoleEditor {
			return nil
		}
	}
	return ErrForbidden
}

// AssertResourceInSpace enforces strict space ownership of an entity.
func AssertResourceInSpace(entitySpaceID, expectedSpaceID int64) error {
	if entitySpaceID <= 0 || expectedSpaceID <= 0 || entitySpaceID != expectedSpaceID {
		return ErrSpaceMismatch
	}
	return nil
}

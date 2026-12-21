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

package permission

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	crossuser "github.com/newcoze/newcoze/backend/crossdomain/user"
)

type fakeUserSVC struct {
	roles map[[2]int64]crossuser.SpaceRole
}

func (f *fakeUserSVC) GetUserSpaceList(context.Context, int64) ([]*crossuser.EntitySpace, error) {
	return nil, nil
}
func (f *fakeUserSVC) GetUserSpaceBySpaceID(context.Context, []int64) ([]*crossuser.EntitySpace, error) {
	return nil, nil
}
func (f *fakeUserSVC) GetSpaceUserRole(_ context.Context, spaceID, userID int64) (crossuser.SpaceRole, bool, error) {
	r, ok := f.roles[[2]int64{spaceID, userID}]
	return r, ok, nil
}

func TestSpaceRBACMatrix(t *testing.T) {
	orig := crossuser.DefaultSVC()
	defer crossuser.SetDefaultSVC(orig)

	crossuser.SetDefaultSVC(&fakeUserSVC{
		roles: map[[2]int64]crossuser.SpaceRole{
			{100, 1}: crossuser.SpaceRoleEditor,
			{100, 2}: crossuser.SpaceRoleViewer,
		},
	})

	ctx := context.Background()

	// Editor can read and write in space 100.
	require.NoError(t, RequireSpaceRole(ctx, 100, 1, ActionRead))
	require.NoError(t, RequireSpaceRole(ctx, 100, 1, ActionWrite))

	// Viewer can read (including TestRun/Debug) but cannot write.
	require.NoError(t, RequireSpaceRole(ctx, 100, 2, ActionRead))
	assert.ErrorIs(t, RequireSpaceRole(ctx, 100, 2, ActionWrite), ErrForbidden)

	// Non-member (including an admin who was not added) is denied everywhere.
	assert.ErrorIs(t, RequireSpaceRole(ctx, 100, 999, ActionRead), ErrForbidden)
	assert.ErrorIs(t, RequireSpaceRole(ctx, 100, 999, ActionWrite), ErrForbidden)

	// Zero/invalid IDs ALWAYS fail closed.
	assert.ErrorIs(t, RequireSpaceRole(ctx, 0, 1, ActionRead), ErrForbidden)
	assert.ErrorIs(t, RequireSpaceRole(ctx, 100, 0, ActionRead), ErrForbidden)

	// Cross-space entity ownership check fails closed.
	require.NoError(t, AssertResourceInSpace(100, 100))
	assert.ErrorIs(t, AssertResourceInSpace(200, 100), ErrSpaceMismatch)
	assert.ErrorIs(t, AssertResourceInSpace(0, 100), ErrSpaceMismatch)
}

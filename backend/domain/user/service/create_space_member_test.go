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

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/user/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/user/repository"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type csFakeSpaceRepo struct {
	repository.SpaceRepository
	created     *model.Space
	replacedFor int64
	members     []*model.SpaceUser
	replaceErr  error
}

func (f *csFakeSpaceRepo) CreateSpace(_ context.Context, s *model.Space) error {
	cp := *s
	f.created = &cp
	return nil
}

func (f *csFakeSpaceRepo) ReplaceSpaceMembers(_ context.Context, spaceID int64, members []*model.SpaceUser) error {
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replacedFor = spaceID
	f.members = members
	return nil
}

type csFakeIDGen struct {
	idgen.IDGenerator
	id int64
}

func (f csFakeIDGen) GenID(_ context.Context) (int64, error) { return f.id, nil }

type csFakeOSS struct {
	storage.Storage
}

func (csFakeOSS) GetObjectUrl(_ context.Context, _ string, _ ...storage.GetOptFn) (string, error) {
	return "https://example.invalid/icon.png", nil
}

func TestCreateSpaceAddsCreatorAsEditor(t *testing.T) {
	repo := &csFakeSpaceRepo{}
	u := &userImpl{Components: &Components{
		IconOSS:   csFakeOSS{},
		IDGen:     csFakeIDGen{id: 8801},
		SpaceRepo: repo,
	}}
	sp, err := u.CreateSpace(context.Background(), 42, "  新空间  ", "desc")
	require.NoError(t, err)
	require.NotNil(t, sp)
	require.NotNil(t, repo.created)
	require.EqualValues(t, 8801, repo.created.ID)
	require.EqualValues(t, 8801, repo.replacedFor)
	require.Len(t, repo.members, 1)
	require.EqualValues(t, 42, repo.members[0].UserID)
	require.EqualValues(t, model.SpaceRoleEditor, repo.members[0].RoleType)

	// 成员写入失败必须向上传递错误（不静默吞掉）
	repo2 := &csFakeSpaceRepo{replaceErr: errors.New("db write failed")}
	u2 := &userImpl{Components: &Components{IconOSS: csFakeOSS{}, IDGen: csFakeIDGen{id: 8802}, SpaceRepo: repo2}}
	_, err = u2.CreateSpace(context.Background(), 42, "fail space", "")
	require.Error(t, err)
}

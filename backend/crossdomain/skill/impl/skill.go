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

package impl

import (
	"context"

	crossskill "github.com/newcoze/newcoze/backend/crossdomain/skill"
	"github.com/newcoze/newcoze/backend/domain/skill/entity"
	"github.com/newcoze/newcoze/backend/domain/skill/service"
)

type impl struct {
	svc service.Service
}

func InitDomainService(svc service.Service) crossskill.Skill {
	return &impl{svc: svc}
}

func (i *impl) GetSkill(ctx context.Context, id int64) (*entity.Skill, error) {
	return i.svc.GetSkill(ctx, id)
}

func (i *impl) MGetSkills(ctx context.Context, ids []int64) ([]*entity.Skill, error) {
	return i.svc.MGetSkills(ctx, ids)
}

func (i *impl) ResolveSkillForAgent(ctx context.Context, spaceID, skillID int64, version string, allowDraftFallback bool) (*service.ResolvedSkill, error) {
	return i.svc.ResolveSkillForAgent(ctx, spaceID, skillID, version, allowDraftFallback)
}

func (i *impl) ReadFileBytes(ctx context.Context, f *entity.SkillFile) ([]byte, error) {
	return i.svc.ReadFileBytes(ctx, f)
}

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

package skill

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/skill/entity"
	"github.com/newcoze/newcoze/backend/domain/skill/service"
)

type Skill interface {
	GetSkill(ctx context.Context, id int64) (*entity.Skill, error)
	MGetSkills(ctx context.Context, ids []int64) ([]*entity.Skill, error)
	ResolveSkillForAgent(ctx context.Context, spaceID, skillID int64, version string, allowDraftFallback bool) (*service.ResolvedSkill, error)
	ReadFileBytes(ctx context.Context, f *entity.SkillFile) ([]byte, error)
}

var defaultSVC Skill

func DefaultSVC() Skill {
	return defaultSVC
}

func SetDefaultSVC(s Skill) {
	defaultSVC = s
}

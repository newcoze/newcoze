/*
 * Copyright 2025 coze-dev Authors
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

package agentrun

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
	"github.com/newcoze/newcoze/backend/domain/conversation/agentrun/repository"
	"github.com/newcoze/newcoze/backend/infra/imagex"
)

type runImpl struct {
	Components
}

type Components struct {
	RunRecordRepo repository.RunRecordRepo
	ImagexSVC     imagex.ImageX
}

func NewService(c *Components) Run {
	return &runImpl{
		Components: *c,
	}
}

func (c *runImpl) Delete(ctx context.Context, runID []int64) error {
	return c.RunRecordRepo.Delete(ctx, runID)
}

func (c *runImpl) List(ctx context.Context, meta *entity.ListRunRecordMeta) ([]*entity.RunRecordMeta, error) {
	return c.RunRecordRepo.List(ctx, meta)
}

func (c *runImpl) Create(ctx context.Context, runRecord *entity.AgentRunMeta) (*entity.RunRecordMeta, error) {
	return c.RunRecordRepo.Create(ctx, runRecord)
}

func (c *runImpl) Cancel(ctx context.Context, req *entity.CancelRunMeta) (*entity.RunRecordMeta, error) {
	return c.RunRecordRepo.Cancel(ctx, req)
}

func (c *runImpl) GetByID(ctx context.Context, runID int64) (*entity.RunRecordMeta, error) {
	return c.RunRecordRepo.GetByID(ctx, runID)
}

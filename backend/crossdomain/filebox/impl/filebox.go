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

	crossfilebox "github.com/newcoze/newcoze/backend/crossdomain/filebox"
	"github.com/newcoze/newcoze/backend/domain/filebox/entity"
	"github.com/newcoze/newcoze/backend/domain/filebox/service"
)

type impl struct {
	svc service.Service
}

func InitDomainService(svc service.Service) crossfilebox.FileBox {
	return &impl{svc: svc}
}

func (i *impl) MGetFileBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error) {
	return i.svc.MGetFileBoxes(ctx, ids)
}

func (i *impl) ResolveFileBoxForAgent(ctx context.Context, spaceID, boxID int64, subPath string) (*entity.ResolvedFileBox, error) {
	return i.svc.ResolveFileBoxForAgent(ctx, spaceID, boxID, subPath)
}

func (i *impl) ReadEntryBytes(ctx context.Context, entry *entity.FileBoxEntry) ([]byte, error) {
	return i.svc.ReadEntryBytes(ctx, entry)
}

func (i *impl) ReadBlobBySHA256(ctx context.Context, sha256Hex string) ([]byte, error) {
	return i.svc.ReadBlobBySHA256(ctx, sha256Hex)
}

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

package filebox

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/filebox/entity"
)

type FileBox interface {
	MGetFileBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error)
	ResolveFileBoxForAgent(ctx context.Context, spaceID, boxID int64, subPath string) (*entity.ResolvedFileBox, error)
	ReadEntryBytes(ctx context.Context, entry *entity.FileBoxEntry) ([]byte, error)
	ReadBlobBySHA256(ctx context.Context, sha256Hex string) ([]byte, error)
}

var defaultSVC FileBox

func DefaultSVC() FileBox {
	return defaultSVC
}

func SetDefaultSVC(svc FileBox) {
	defaultSVC = svc
}

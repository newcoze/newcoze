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
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */

package impl

import (
	"context"

	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type Storage = storage.Storage

func New(ctx context.Context) (Storage, error) {
	return NewDynamic(ctx, DefaultBackendConfig())
}

func NewImagex(ctx context.Context) (imagex.ImageX, error) {
	if d := DefaultDynamic(); d != nil {
		return d, nil
	}
	return NewDynamic(ctx, DefaultBackendConfig())
}

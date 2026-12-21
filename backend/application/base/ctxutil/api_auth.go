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

package ctxutil

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/types/consts"
)

func GetApiAuthFromCtx(ctx context.Context) *entity.ApiKey {
	data, ok := ctxcache.Get[*entity.ApiKey](ctx, consts.OpenapiAuthKeyInCtx)
	if !ok {
		return nil
	}
	return data
}

func MustGetApiKeyIDFromCtx(ctx context.Context) int64 {
	info := GetApiAuthFromCtx(ctx)
	if info == nil {
		return 0
	}
	return info.ID
}

func MustGetSpaceIDFromApiAuthCtx(ctx context.Context) int64 {
	info := GetApiAuthFromCtx(ctx)
	if info == nil {
		panic("MustGetSpaceIDFromApiAuthCtx: apiKeyInfo is nil")
	}
	return info.SpaceID
}

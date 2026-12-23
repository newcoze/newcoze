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

package plugin

import (
	"context"

	pluginAPI "github.com/newcoze/newcoze/backend/api/model/plugin_develop"
	common "github.com/newcoze/newcoze/backend/api/model/plugin_develop/common"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/plugin/entity"
	"github.com/newcoze/newcoze/backend/domain/plugin/repository"
	"github.com/newcoze/newcoze/backend/domain/plugin/service"
	user "github.com/newcoze/newcoze/backend/domain/user/service"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

var PluginApplicationSVC = &PluginApplicationService{}

type PluginApplicationService struct {
	DomainSVC service.PluginService
	oss       storage.Storage
	userSVC   user.User

	toolRepo   repository.ToolRepository
	pluginRepo repository.PluginRepository
}

func (p *PluginApplicationService) CheckAndLockPluginEdit(ctx context.Context, req *pluginAPI.CheckAndLockPluginEditRequest) (resp *pluginAPI.CheckAndLockPluginEditResponse, err error) {
	if _, err = p.validateDraftPluginAccess(ctx, req.PluginID, permission.ActionWrite, 0); err != nil {
		return nil, err
	}
	resp = &pluginAPI.CheckAndLockPluginEditResponse{
		Data: &common.CheckAndLockPluginEditData{
			Seized: true,
		},
	}

	return resp, nil
}

func (p *PluginApplicationService) UnlockPluginEdit(ctx context.Context, req *pluginAPI.UnlockPluginEditRequest) (resp *pluginAPI.UnlockPluginEditResponse, err error) {
	if req.PluginID > 0 {
		if _, err = p.validateDraftPluginAccess(ctx, req.PluginID, permission.ActionWrite, 0); err != nil {
			return nil, err
		}
	}
	resp = &pluginAPI.UnlockPluginEditResponse{
		Released: true,
	}
	return resp, nil
}

func (p *PluginApplicationService) validateDraftPluginAccess(ctx context.Context, pluginID int64, action permission.Action, expectedSpaceID int64) (plugin *entity.PluginInfo, err error) {
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil {
		return nil, errorx.New(errno.ErrPluginPermissionCode, errorx.KV(errno.PluginMsgKey, "session is required"))
	}

	plugin, err = p.DomainSVC.GetDraftPlugin(ctx, pluginID)
	if err != nil {
		return nil, errorx.Wrapf(err, "GetDraftPlugin failed, pluginID=%d", pluginID)
	}

	if expectedSpaceID > 0 {
		if err = permission.AssertResourceInSpace(plugin.SpaceID, expectedSpaceID); err != nil {
			return nil, errorx.New(errno.ErrPluginPermissionCode, errorx.KV(errno.PluginMsgKey, err.Error()))
		}
	}

	if err = permission.RequireSpaceRole(ctx, plugin.SpaceID, *uid, action); err != nil {
		return nil, errorx.New(errno.ErrPluginPermissionCode, errorx.KV(errno.PluginMsgKey, err.Error()))
	}

	return plugin, nil
}


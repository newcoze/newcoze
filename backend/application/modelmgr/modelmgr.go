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

package modelmgr

import (
	"context"
	"strconv"
	"time"

	"github.com/newcoze/newcoze/backend/api/model/app/developer_api"
	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/i18n"
	"github.com/newcoze/newcoze/backend/pkg/lang/conv"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/pkg/lang/ternary"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

type ModelmgrApplicationService struct {
	TosClient storage.Storage
}

var ModelmgrApplicationSVC = &ModelmgrApplicationService{}

const (
	deprecatedModelTimeAfterDelete = 7 * 24 * time.Hour
)

func (m *ModelmgrApplicationService) GetModelList(ctx context.Context, req *developer_api.GetTypeListRequest) (
	resp *developer_api.GetTypeListResponse, err error,
) {
	groups, err := config.ModelConf().GetModelGroupList(ctx, true)
	if err != nil {
		return nil, err
	}

	filteredModels := make([]*modelmgr.Model, 0, len(groups))
	presentIDs := make(map[int64]struct{}, len(groups))
	for _, g := range groups {
		if g.Status == config.ModelStatus_StatusDeleted {
			deleteAt := time.Unix(g.DeleteAtMs/1000, 0)
			if time.Since(deleteAt) > deprecatedModelTimeAfterDelete {
				logs.CtxDebugf(ctx, "ignore deprecated model group, group: %v", conv.DebugJsonToStr(g))
				continue
			}
		}
		vm := g.ToVirtualModel()
		if vm != nil {
			filteredModels = append(filteredModels, vm)
			presentIDs[vm.ID] = struct{}{}
		}
	}

	// Preserve backward compatibility for existing workflow nodes that still reference
	// a concrete model_instance ID directly in cur_model_ids.
	if req != nil && len(req.CurModelIds) > 0 {
		legacyIDs := make([]int64, 0)
		for _, rawID := range req.CurModelIds {
			id, pErr := strconv.ParseInt(rawID, 10, 64)
			if pErr != nil || id <= 0 {
				continue
			}
			if _, ok := presentIDs[id]; !ok {
				legacyIDs = append(legacyIDs, id)
				presentIDs[id] = struct{}{}
			}
		}
		if len(legacyIDs) > 0 {
			legacyModels, mErr := config.ModelConf().MGetModelByID(ctx, legacyIDs)
			if mErr != nil {
				logs.CtxWarnf(ctx, "mget legacy concrete models failed, err: %v", mErr)
			} else {
				filteredModels = append(filteredModels, legacyModels...)
			}
		}
	}

	locale := i18n.GetLocale(ctx)
	modelList, err := slices.TransformWithErrorCheck(filteredModels, func(mm *modelmgr.Model) (*developer_api.Model, error) {
		return modelDo2To(mm, locale)
	})
	if err != nil {
		return nil, err
	}

	return &developer_api.GetTypeListResponse{
		Code: 0,
		Msg:  "success",
		Data: &developer_api.GetTypeListData{
			ModelList: modelList,
		},
	}, nil
}

func modelDo2To(m *modelmgr.Model, locale i18n.Locale) (*developer_api.Model, error) {
	model := m.Model
	desc := ""
	if model.DisplayInfo.Description != nil {
		desc = ternary.IFElse(locale == i18n.LocaleZH, model.DisplayInfo.Description.ZhCn, model.DisplayInfo.Description.EnUs)
	}

	modelStatusDetails := &developer_api.ModelStatusDetails{}
	if model.Status == config.ModelStatus_StatusDeleted {
		modelStatusDetails.IsUpcomingDeprecated = true
		hideDate := time.Unix(model.DeleteAtMs/1000, 0).Add(deprecatedModelTimeAfterDelete)
		modelStatusDetails.DeprecatedDate = hideDate.Format(time.DateTime)
	}

	return &developer_api.Model{
		Name:             model.DisplayInfo.Name,
		ModelType:        model.ID,
		ModelClass:       model.Provider.ModelClass,
		ModelIcon:        model.Provider.IconURL,
		ModelInputPrice:  0,
		ModelOutputPrice: 0,
		ModelQuota: &developer_api.ModelQuota{
			TokenLimit: int32(model.DisplayInfo.MaxTokens),
			TokenResp:  int32(model.DisplayInfo.OutputTokens),
			// TokenSystem:       0,
			// TokenUserIn:       0,
			// TokenToolsIn:      0,
			// TokenToolsOut:     0,
			// TokenData:         0,
			// TokenHistory:      0,
			// TokenCutSwitch:    false,
			PriceIn:           0,
			PriceOut:          0,
			SystemPromptLimit: nil,
		},
		ModelName:      model.DisplayInfo.Name,
		ModelClassName: model.Provider.ModelClass.String(),
		IsOffline:      false,
		ModelParams:    model.Parameters,
		ModelDesc: []*developer_api.ModelDescGroup{
			{
				GroupName: "Description",
				Desc:      []string{desc},
			},
		},
		FuncConfig:     nil,
		EndpointName:   nil,
		ModelTagList:   nil,
		IsUpRequired:   nil,
		ModelBriefDesc: desc,
		ModelSeries: &developer_api.ModelSeriesInfo{
			SeriesName: "模型分组",
		},
		ModelStatusDetails: modelStatusDetails,
		ModelAbility:       model.Capability,
	}, nil
}

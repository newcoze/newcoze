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

package knowledge

import (
	"context"
	"strconv"
	"strings"

	"github.com/bytedance/sonic"

	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/infra/extknowledge"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type CreateExternalKnowledgeReq struct {
	SpaceID        string                       `json:"space_id"`
	Name           string                       `json:"name"`
	Description    string                       `json:"description"`
	IconURI        string                       `json:"icon_uri"`
	ExternalConfig *extknowledge.ExternalConfig `json:"external_config"`
	APIKey         string                       `json:"api_key"`
}

type CreateExternalKnowledgeResp struct {
	DatasetID string `json:"dataset_id"`
}

type ExternalKnowledgeDetailReq struct {
	DatasetID string `json:"dataset_id"`
}

type ExternalKnowledgeDetailResp struct {
	DatasetID      string                       `json:"dataset_id"`
	SpaceID        string                       `json:"space_id"`
	Name           string                       `json:"name"`
	Description    string                       `json:"description"`
	IconURI        string                       `json:"icon_uri"`
	IconURL        string                       `json:"icon_url"`
	Status         int32                        `json:"status"`
	SourceType     int32                        `json:"source_type"`
	ExternalConfig *extknowledge.ExternalConfig `json:"external_config"`
	APIKeyMasked   string                       `json:"api_key_masked"`
	HasAPIKey      bool                         `json:"has_api_key"`
	CanEdit        bool                         `json:"can_edit"`
	CreatedAt      int64                        `json:"created_at"`
	UpdatedAt      int64                        `json:"updated_at"`
}

type UpdateExternalKnowledgeReq struct {
	DatasetID      string                       `json:"dataset_id"`
	Name           *string                      `json:"name"`
	Description    *string                      `json:"description"`
	IconURI        *string                      `json:"icon_uri"`
	Status         *int32                       `json:"status"`
	ExternalConfig *extknowledge.ExternalConfig `json:"external_config"`
	APIKey         *string                      `json:"api_key"`
}

type TestExternalKnowledgeAppReq struct {
	SpaceID        string                       `json:"space_id"`
	DatasetID      string                       `json:"dataset_id"`
	ExternalConfig *extknowledge.ExternalConfig `json:"external_config"`
	APIKey         string                       `json:"api_key"`
	Query          string                       `json:"query"`
	TopK           int                          `json:"top_k"`
	ScoreThreshold *float64                     `json:"score_threshold"`
}

func (k *KnowledgeApplicationService) CreateExternalKnowledge(ctx context.Context, req *CreateExternalKnowledgeReq) (*CreateExternalKnowledgeResp, error) {
	if req == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	spaceID, err := strconv.ParseInt(strings.TrimSpace(req.SpaceID), 10, 64)
	if err != nil || spaceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid space_id"))
	}
	uid, err := k.requireWebSpaceRole(ctx, spaceID, permission.ActionWrite)
	if err != nil {
		return nil, err
	}
	iconURI := strings.TrimSpace(req.IconURI)
	if iconURI == "" {
		iconURI = getIconURI()
	}
	resp, err := k.DomainSVC.CreateKnowledge(ctx, &service.CreateKnowledgeRequest{
		Name:           req.Name,
		Description:    req.Description,
		CreatorID:      uid,
		SpaceID:        spaceID,
		IconUri:        iconURI,
		SourceType:     model.KnowledgeSourceTypeExternal,
		ExternalConfig: req.ExternalConfig,
		ExternalAPIKey: req.APIKey,
	})
	if err != nil {
		return nil, err
	}
	return &CreateExternalKnowledgeResp{DatasetID: strconv.FormatInt(resp.KnowledgeID, 10)}, nil
}

func (k *KnowledgeApplicationService) GetExternalKnowledgeDetail(ctx context.Context, req *ExternalKnowledgeDetailReq) (*ExternalKnowledgeDetailResp, error) {
	if req == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	kbID, err := strconv.ParseInt(strings.TrimSpace(req.DatasetID), 10, 64)
	if err != nil || kbID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id"))
	}
	kn, uid, err := k.checkKnowledgeAccess(ctx, kbID, false, permission.ActionRead)
	if err != nil {
		return nil, err
	}
	canEdit, _ := k.isWebSpaceEditor(ctx, kn.SpaceID, uid)
	var extCfg extknowledge.ExternalConfig
	if kn.ExternalConfig != "" {
		_ = sonic.UnmarshalString(kn.ExternalConfig, &extCfg)
	}
	return &ExternalKnowledgeDetailResp{
		DatasetID:      strconv.FormatInt(kn.ID, 10),
		SpaceID:        strconv.FormatInt(kn.SpaceID, 10),
		Name:           kn.Name,
		Description:    kn.Description,
		IconURI:        kn.IconURI,
		IconURL:        kn.IconURL,
		Status:         int32(kn.Status),
		SourceType:     kn.SourceType,
		ExternalConfig: &extCfg,
		APIKeyMasked:   kn.ExternalAPIKeyMasked,
		HasAPIKey:      kn.HasExternalAPIKey,
		CanEdit:        canEdit,
		CreatedAt:      kn.CreatedAtMs,
		UpdatedAt:      kn.UpdatedAtMs,
	}, nil
}

func (k *KnowledgeApplicationService) UpdateExternalKnowledge(ctx context.Context, req *UpdateExternalKnowledgeReq) error {
	if req == nil {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	kbID, err := strconv.ParseInt(strings.TrimSpace(req.DatasetID), 10, 64)
	if err != nil || kbID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id"))
	}
	kn, _, err := k.checkKnowledgeAccess(ctx, kbID, false, permission.ActionWrite)
	if err != nil {
		return err
	}
	if kn.SourceType != model.KnowledgeSourceTypeExternal {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "dataset is not an external knowledge base"))
	}
	uReq := &service.UpdateKnowledgeRequest{
		KnowledgeID:    kbID,
		Name:           req.Name,
		Description:    req.Description,
		IconUri:        req.IconURI,
		ExternalConfig: req.ExternalConfig,
		ExternalAPIKey: req.APIKey,
	}
	if req.Status != nil {
		uReq.Status = ptr.Of(model.KnowledgeStatus(*req.Status))
	}
	return k.DomainSVC.UpdateKnowledge(ctx, uReq)
}

func (k *KnowledgeApplicationService) TestExternalKnowledge(ctx context.Context, req *TestExternalKnowledgeAppReq) (*service.TestExternalKnowledgeResponse, error) {
	if req == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	var kbID int64
	if strings.TrimSpace(req.DatasetID) != "" {
		id, err := strconv.ParseInt(strings.TrimSpace(req.DatasetID), 10, 64)
		if err != nil || id <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid dataset_id"))
		}
		if _, _, err := k.checkKnowledgeAccess(ctx, id, false, permission.ActionRead); err != nil {
			return nil, err
		}
		kbID = id
	} else {
		spaceID, err := strconv.ParseInt(strings.TrimSpace(req.SpaceID), 10, 64)
		if err != nil || spaceID <= 0 {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "space_id or dataset_id is required"))
		}
		if _, err := k.requireWebSpaceRole(ctx, spaceID, permission.ActionWrite); err != nil {
			return nil, err
		}
	}
	return k.DomainSVC.TestExternalKnowledge(ctx, &service.TestExternalKnowledgeRequest{
		KnowledgeID:    kbID,
		ExternalConfig: req.ExternalConfig,
		ExternalAPIKey: req.APIKey,
		Query:          req.Query,
		TopK:           req.TopK,
		ScoreThreshold: req.ScoreThreshold,
	})
}

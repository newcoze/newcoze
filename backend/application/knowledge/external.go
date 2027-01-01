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

// MaskedExternalConfigView 在保持 external_config 原字段结构的同时对 headers 值脱敏，并标记 headers_masked=true。
type MaskedExternalConfigView struct {
	*extknowledge.ExternalConfig
	HeadersMasked bool `json:"headers_masked"`
}

type ExternalKnowledgeDetailResp struct {
	DatasetID      string                    `json:"dataset_id"`
	SpaceID        string                    `json:"space_id"`
	Name           string                    `json:"name"`
	Description    string                    `json:"description"`
	IconURI        string                    `json:"icon_uri"`
	IconURL        string                    `json:"icon_url"`
	Status         int32                     `json:"status"`
	SourceType     int32                     `json:"source_type"`
	ExternalConfig *MaskedExternalConfigView `json:"external_config"`
	APIKeyMasked   string                    `json:"api_key_masked"`
	HasAPIKey      bool                      `json:"has_api_key"`
	CanEdit        bool                      `json:"can_edit"`
	CreatedAt      int64                     `json:"created_at"`
	UpdatedAt      int64                     `json:"updated_at"`
}

type UpdateExternalKnowledgeReq struct {
	DatasetID      string                       `json:"dataset_id"`
	Name           *string                      `json:"name"`
	Description    *string                      `json:"description"`
	IconURI        *string                      `json:"icon_uri"`
	Status         *int32                       `json:"status"`
	ExternalConfig *extknowledge.ExternalConfig `json:"external_config"`
	APIKey         *string                      `json:"api_key"`
	// ClearHeaders 显式清空所有 headers；默认采用合并语义（nil headers 保留，掩码/空值保留该项原值，非掩码新值覆盖）。
	ClearHeaders bool `json:"clear_headers"`
	// ReplaceHeaders 为 true 时按请求中的 headers 键集合全量替换（缺失的旧键会被删除，掩码/空值保留原值）。
	ReplaceHeaders bool `json:"replace_headers,omitempty"`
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
	// headers 值脱敏后返回，绝不外泄明文密钥。
	extCfg.Headers = maskExternalHeaders(extCfg.Headers)
	return &ExternalKnowledgeDetailResp{
		DatasetID:      strconv.FormatInt(kn.ID, 10),
		SpaceID:        strconv.FormatInt(kn.SpaceID, 10),
		Name:           kn.Name,
		Description:    kn.Description,
		IconURI:        kn.IconURI,
		IconURL:        kn.IconURL,
		Status:         int32(kn.Status),
		SourceType:     kn.SourceType,
		ExternalConfig: &MaskedExternalConfigView{ExternalConfig: &extCfg, HeadersMasked: true},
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
	mergedCfg := mergeExternalConfigUpdate(req, kn.ExternalConfig)
	uReq := &service.UpdateKnowledgeRequest{
		KnowledgeID:    kbID,
		Name:           req.Name,
		Description:    req.Description,
		IconUri:        req.IconURI,
		ExternalConfig: mergedCfg,
		ExternalAPIKey: req.APIKey,
	}
	if req.Status != nil {
		uReq.Status = ptr.Of(model.KnowledgeStatus(*req.Status))
	}
	return k.DomainSVC.UpdateKnowledge(ctx, uReq)
}

func maskHeaderValue(v string) string {
	runes := []rune(v)
	if len(runes) <= 8 {
		return "****"
	}
	return "****" + string(runes[len(runes)-4:])
}

func maskExternalHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = maskHeaderValue(v)
	}
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// mergeExternalConfigUpdate 合并 external/update 的 external_config：
// - 未传 external_config 且不 clear_headers：返回 nil（领域层不改 external_config，原样保留）。
// - clear_headers=true：headers 置空。
// - headers=nil：保留原 headers。
// - headers 非 nil map：逐项合并，掩码（**** 开头）或空串保留该项原值（原 map 无此 key 才存空），非掩码新值覆盖。
// - protocol/endpoint/external_knowledge_id/timeout_ms/score_threshold 未传（空值/nil）时保留原值。
func mergeExternalConfigUpdate(req *UpdateExternalKnowledgeReq, existingJSON string) *extknowledge.ExternalConfig {
	if req.ExternalConfig == nil && !req.ClearHeaders && !req.ReplaceHeaders {
		return nil
	}
	var existing extknowledge.ExternalConfig
	if strings.TrimSpace(existingJSON) != "" {
		_ = sonic.UnmarshalString(existingJSON, &existing)
	}
	merged := extknowledge.ExternalConfig{Protocol: existing.Protocol, Endpoint: existing.Endpoint,
		ExternalKnowledgeID: existing.ExternalKnowledgeID, TimeoutMs: existing.TimeoutMs, ScoreThreshold: existing.ScoreThreshold}
	if req.ExternalConfig != nil {
		in := req.ExternalConfig
		if strings.TrimSpace(in.Protocol) != "" {
			merged.Protocol = in.Protocol
		}
		if strings.TrimSpace(in.Endpoint) != "" {
			merged.Endpoint = strings.TrimSpace(in.Endpoint)
		}
		if strings.TrimSpace(in.ExternalKnowledgeID) != "" {
			merged.ExternalKnowledgeID = strings.TrimSpace(in.ExternalKnowledgeID)
		}
		if in.TimeoutMs != 0 {
			merged.TimeoutMs = in.TimeoutMs
		}
		if in.ScoreThreshold != nil {
			merged.ScoreThreshold = in.ScoreThreshold
		}
	}
	switch {
	case req.ClearHeaders:
		merged.Headers = nil
	case req.ReplaceHeaders:
		if req.ExternalConfig == nil || len(req.ExternalConfig.Headers) == 0 {
			merged.Headers = nil
		} else {
			replaced := make(map[string]string, len(req.ExternalConfig.Headers))
			for k, v := range req.ExternalConfig.Headers {
				if v == "" || strings.HasPrefix(strings.TrimSpace(v), "****") {
					if old, ok := existing.Headers[k]; ok {
						replaced[k] = old
						continue
					}
				}
				replaced[k] = v
			}
			if len(replaced) == 0 {
				replaced = nil
			}
			merged.Headers = replaced
		}
	case req.ExternalConfig == nil || req.ExternalConfig.Headers == nil:
		merged.Headers = copyStringMap(existing.Headers)
	default:
		mergedHeaders := copyStringMap(existing.Headers)
		if mergedHeaders == nil {
			mergedHeaders = make(map[string]string, len(req.ExternalConfig.Headers))
		}
		for k, v := range req.ExternalConfig.Headers {
			if v == "" || strings.HasPrefix(strings.TrimSpace(v), "****") {
				if old, ok := existing.Headers[k]; ok {
					mergedHeaders[k] = old
				} else {
					mergedHeaders[k] = ""
				}
			} else {
				mergedHeaders[k] = v
			}
		}
		if len(mergedHeaders) == 0 {
			mergedHeaders = nil
		}
		merged.Headers = mergedHeaders
	}
	return &merged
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
		kn, _, err := k.checkKnowledgeAccess(ctx, id, false, permission.ActionRead)
		if err != nil {
			return nil, err
		}
		if kn.SourceType != model.KnowledgeSourceTypeExternal {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "该知识库为内置知识库，不是外部知识库，请使用内置知识库检索测试接口"))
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

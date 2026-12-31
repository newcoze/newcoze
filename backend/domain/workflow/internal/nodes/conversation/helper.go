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

package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
)

func execEnvString(mode workflowModel.ExecuteMode) string {
	if mode == workflowModel.ExecuteModeRelease {
		return "online"
	}
	return "draft"
}

func parseConversationIDInput(input map[string]any, fallback *int64) (int64, error) {
	if raw, ok := input["conversationId"]; ok && raw != nil {
		switch v := raw.(type) {
		case string:
			s := strings.TrimSpace(v)
			if s != "" {
				id, err := strconv.ParseInt(s, 10, 64)
				if err != nil || id <= 0 {
					if err == nil {
						err = errors.New("conversationId must be a positive integer")
					}
					return 0, fmt.Errorf("invalid conversationId %q: %w", v, err)
				}
				return id, nil
			}
		case json.Number:
			id, err := strconv.ParseInt(v.String(), 10, 64)
			if err != nil || id <= 0 {
				return 0, fmt.Errorf("invalid conversationId %q: must be a positive integer string", v.String())
			}
			return id, nil
		case int64:
			if v > 0 {
				return v, nil
			}
			return 0, fmt.Errorf("invalid conversationId %d: must be positive", v)
		case int:
			if v > 0 {
				return int64(v), nil
			}
			return 0, fmt.Errorf("invalid conversationId %d: must be positive", v)
		case float64:
			if v > 0 && v == float64(int64(v)) {
				return int64(v), nil
			}
			return 0, fmt.Errorf("invalid conversationId %v: must be a positive integer", v)
		}
		return 0, fmt.Errorf("invalid conversationId %v: expected numeric string", raw)
	}

	if _, hasLegacyName := input["conversationName"]; hasLegacyName {
		return 0, errors.New("conversationId is required（旧参数 conversationName 已废弃，请使用 conversationId 字符串引用）")
	}

	if fallback != nil && *fallback > 0 {
		return *fallback, nil
	}
	return 0, errors.New("conversationId is required")
}

func resolveOwnedConversation(ctx context.Context, execCtx *execute.Context, input map[string]any) (*conventity.Conversation, error) {
	convID, err := parseConversationIDInput(input, execCtx.ExeCfg.ConversationID)
	if err != nil {
		return nil, err
	}
	cInfo, err := crossconversation.DefaultSVC().GetByID(ctx, convID)
	if err != nil {
		return nil, err
	}
	if cInfo == nil || cInfo.Status != convmodel.ConversationStatusNormal {
		return nil, nil
	}
	if execCtx.ExeCfg.SpaceID > 0 && cInfo.SpaceID != 0 && cInfo.SpaceID != execCtx.ExeCfg.SpaceID {
		return nil, nil
	}
	if execCtx.ExeCfg.ID > 0 && cInfo.WorkflowID != 0 && cInfo.WorkflowID != execCtx.ExeCfg.ID {
		return nil, nil
	}
	return cInfo, nil
}

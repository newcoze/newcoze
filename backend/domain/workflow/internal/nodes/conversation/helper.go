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
	"errors"
	"fmt"
	"strconv"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/types/errno"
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
			if v != "" {
				id, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					return 0, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("invalid conversationId: %w", err))
				}
				return id, nil
			}
		case int64:
			if v > 0 {
				return v, nil
			}
		}
	}
	if fallback != nil && *fallback > 0 {
		return *fallback, nil
	}
	return 0, vo.WrapError(errno.ErrInvalidParameter, errors.New("conversationId is required"))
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

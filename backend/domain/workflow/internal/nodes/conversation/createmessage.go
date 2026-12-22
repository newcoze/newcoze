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

package conversation

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"

	einoSchema "github.com/cloudwego/eino/schema"

	crossagentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	model "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	agententity "github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type CreateMessageConfig struct{}

type CreateMessage struct{}

func (c *CreateMessageConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeCreateMessage,
		Name:    n.Data.Meta.Title,
		Configs: c,
	}

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (c *CreateMessageConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &CreateMessage{}, nil
}

func (c *CreateMessage) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	role, ok := input["role"].(string)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("role is required"))
	}
	if role != "user" && role != "assistant" {
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("role must be user or assistant"))
	}

	content, ok := input["content"].(string)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("content is required"))
	}

	cInfo, err := resolveOwnedConversation(ctx, execCtx, input)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return map[string]any{
			"isSuccess": false,
			"message": map[string]any{
				"messageId":   "0",
				"role":        role,
				"contentType": "text",
				"content":     content,
			},
		}, nil
	}

	isCurrentConversation := execCtx.ExeCfg.ConversationID != nil && *execCtx.ExeCfg.ConversationID == cInfo.ID
	sectionID := cInfo.SectionID
	if isCurrentConversation && execCtx.ExeCfg.SectionID != nil {
		sectionID = *execCtx.ExeCfg.SectionID
	}

	var runID int64
	if role == "user" {
		runRecord, err := crossagentrun.DefaultSVC().Create(ctx, &agententity.AgentRunMeta{
			SpaceID:        execCtx.ExeCfg.SpaceID,
			WorkflowID:     execCtx.ExeCfg.ID,
			ConversationID: cInfo.ID,
			ApiKeyID:       execCtx.ExeCfg.APIKeyID,
			SectionID:      sectionID,
		})
		if err != nil {
			return nil, err
		}
		if isCurrentConversation && execCtx.ExeCfg.RoundID != nil {
			atomic.StoreInt64(execCtx.ExeCfg.RoundID, runRecord.ID)
		}
		runID = runRecord.ID
	} else if isCurrentConversation && execCtx.ExeCfg.RoundID != nil {
		runID = *execCtx.ExeCfg.RoundID
	} else {
		runIDs, err := crossmessage.DefaultSVC().GetLatestRunIDs(ctx, &crossmessage.GetLatestRunIDsRequest{
			ConversationID: cInfo.ID,
			BizID:          execCtx.ExeCfg.ID,
			Rounds:         1,
			SectionID:      sectionID,
		})
		if err != nil {
			return nil, err
		}
		if len(runIDs) > 0 && runIDs[0] != 0 {
			runID = runIDs[0]
		} else {
			runRecord, err := crossagentrun.DefaultSVC().Create(ctx, &agententity.AgentRunMeta{
				SpaceID:        execCtx.ExeCfg.SpaceID,
				WorkflowID:     execCtx.ExeCfg.ID,
				ConversationID: cInfo.ID,
				ApiKeyID:       execCtx.ExeCfg.APIKeyID,
				SectionID:      sectionID,
			})
			if err != nil {
				return nil, vo.WrapError(errno.ErrMessageNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
			}
			runID = runRecord.ID
		}
	}

	msgEntity := &model.Message{
		SpaceID:        execCtx.ExeCfg.SpaceID,
		WorkflowID:     execCtx.ExeCfg.ID,
		ConversationID: cInfo.ID,
		ApiKeyID:       execCtx.ExeCfg.APIKeyID,
		Role:           einoSchema.RoleType(role),
		Content:        content,
		ContentType:    model.ContentType("text"),
		RunID:          runID,
		SectionID:      sectionID,
	}
	if msgEntity.Role == einoSchema.User {
		msgEntity.MessageType = model.MessageTypeQuestion
	} else {
		msgEntity.MessageType = model.MessageTypeAnswer
	}
	msg, err := crossmessage.DefaultSVC().Create(ctx, msgEntity)
	if err != nil {
		return nil, vo.WrapError(errno.ErrMessageNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
	}

	return map[string]any{
		"isSuccess": true,
		"message": map[string]any{
			"messageId":   strconv.FormatInt(msg.ID, 10),
			"role":        role,
			"contentType": "text",
			"content":     content,
		},
	}, nil
}

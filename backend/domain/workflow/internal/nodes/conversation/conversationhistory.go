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

	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type ConversationHistoryConfig struct{}

type ConversationHistory struct{}

func (ch *ConversationHistoryConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeConversationHistory,
		Name:    n.Data.Meta.Title,
		Configs: ch,
	}

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (ch *ConversationHistoryConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &ConversationHistory{}, nil
}

func (ch *ConversationHistory) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	rounds, ok := input["rounds"].(int64)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("rounds is required"))
	}

	cInfo, err := resolveOwnedConversation(ctx, execCtx, input)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return nil, vo.WrapError(errno.ErrConversationOfAppNotFound, fmt.Errorf("conversation not found"))
	}

	sectionID := cInfo.SectionID
	var initRunID *int64
	if execCtx.ExeCfg.ConversationID != nil && *execCtx.ExeCfg.ConversationID == cInfo.ID {
		if execCtx.ExeCfg.SectionID != nil {
			sectionID = *execCtx.ExeCfg.SectionID
		}
		initRunID = execCtx.ExeCfg.InitRoundID
	}

	runIDs, err := crossmessage.DefaultSVC().GetLatestRunIDs(ctx, &crossmessage.GetLatestRunIDsRequest{
		ConversationID: cInfo.ID,
		BizID:          execCtx.ExeCfg.ID,
		Rounds:         rounds,
		InitRunID:      initRunID,
		SectionID:      sectionID,
	})
	if err != nil {
		return nil, vo.WrapError(errno.ErrConversationNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
	}

	if len(runIDs) == 0 {
		return map[string]any{
			"messageList": []any{},
		}, nil
	}

	response, err := crossmessage.DefaultSVC().GetMessagesByRunIDs(ctx, &crossmessage.GetMessagesByRunIDsRequest{
		ConversationID: cInfo.ID,
		RunIDs:         runIDs,
	})
	if err != nil {
		return nil, vo.WrapError(errno.ErrConversationNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
	}

	messageList := make([]any, 0, len(response.Messages))
	for _, msg := range response.Messages {
		content, err := nodes.ConvertMessageToString(ctx, msg)
		if err != nil {
			return nil, vo.WrapError(errno.ErrConversationNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
		messageList = append(messageList, map[string]any{
			"role":    string(msg.Role),
			"content": content,
		})
	}

	return map[string]any{
		"messageList": messageList,
	}, nil
}

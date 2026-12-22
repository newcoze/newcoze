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
	"strconv"

	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	model "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type EditMessageConfig struct{}

type EditMessage struct{}

func (e *EditMessageConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeEditMessage,
		Name:    n.Data.Meta.Title,
		Configs: e,
	}

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (e *EditMessageConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &EditMessage{}, nil
}

func (e *EditMessage) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	messageStr, ok := input["messageId"].(string)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("messageId is required"))
	}
	messageID, err := strconv.ParseInt(messageStr, 10, 64)
	if err != nil {
		return nil, vo.WrapError(errno.ErrMessageNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
	}

	newContent, ok := input["newContent"].(string)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("newContent is required"))
	}

	cInfo, err := resolveOwnedConversation(ctx, execCtx, input)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return map[string]any{"isSuccess": false}, nil
	}

	msg, err := crossmessage.DefaultSVC().GetMessageByID(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil || msg.ConversationID != cInfo.ID {
		return nil, vo.NewError(errno.ErrMessageNodeOperationFail, errorx.KV("cause", "message not found"))
	}
	if msg.Content == newContent {
		return map[string]any{"isSuccess": true}, nil
	}

	if _, err = crossmessage.DefaultSVC().Edit(ctx, &model.Message{
		ConversationID: cInfo.ID,
		ID:             messageID,
		Content:        newContent,
	}); err != nil {
		return nil, vo.WrapError(errno.ErrMessageNodeOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
	}

	return map[string]any{"isSuccess": true}, nil
}

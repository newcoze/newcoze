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
	"fmt"
	"strconv"

	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type MessageListConfig struct{}

type MessageList struct{}

func (m *MessageListConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeMessageList,
		Name:    n.Data.Meta.Title,
		Configs: m,
	}

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (m *MessageListConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &MessageList{}, nil
}

func (m *MessageList) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	cInfo, err := resolveOwnedConversation(ctx, execCtx, input)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return map[string]any{
			"messageList": []any{},
			"firstId":     "0",
			"lastId":      "0",
			"hasMore":     false,
		}, nil
	}

	req := &crossmessage.MessageListRequest{
		BizID:          execCtx.ExeCfg.ID,
		ConversationID: cInfo.ID,
		Limit:          50,
	}
	if limit, ok := input["limit"].(int64); ok && limit > 0 && limit <= 50 {
		req.Limit = limit
	}
	if beforeID, ok := input["beforeId"].(string); ok && beforeID != "" {
		req.BeforeID = &beforeID
	}
	if afterID, ok := input["afterId"].(string); ok && afterID != "" {
		req.AfterID = &afterID
	}
	if req.BeforeID != nil && req.AfterID != nil {
		return nil, vo.WrapError(errno.ErrInvalidParameter, fmt.Errorf("beforeId and afterId cannot be set at the same time"))
	}

	ml, err := crossmessage.DefaultSVC().MessageList(ctx, req)
	if err != nil {
		return nil, err
	}

	messageList := make([]any, 0, len(ml.Messages))
	for _, msg := range ml.Messages {
		content, err := nodes.ConvertMessageToString(ctx, msg)
		if err != nil {
			return nil, err
		}
		messageList = append(messageList, map[string]any{
			"messageId":   strconv.FormatInt(msg.ID, 10),
			"role":        string(msg.Role),
			"contentType": msg.ContentType,
			"content":     content,
		})
	}

	return map[string]any{
		"messageList": messageList,
		"firstId":     ml.FirstID,
		"lastId":      ml.LastID,
		"hasMore":     ml.HasMore,
	}, nil
}

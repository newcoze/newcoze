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

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type UpdateConversationConfig struct{}

type UpdateConversation struct{}

func (c *UpdateConversationConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeConversationUpdate,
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

func (c *UpdateConversationConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &UpdateConversation{}, nil
}

func (c *UpdateConversation) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	newConversationName, ok := in["newConversationName"].(string)
	if !ok {
		return nil, vo.WrapError(errno.ErrInvalidParameter, errors.New("newConversationName is required"))
	}

	cInfo, err := resolveOwnedConversation(ctx, execCtx, in)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return map[string]any{
			"conversationId": "0",
			"isSuccess":      false,
			"isExisted":      false,
		}, nil
	}

	if _, err = crossconversation.DefaultSVC().Update(ctx, &conventity.UpdateMeta{
		ID:   cInfo.ID,
		Name: newConversationName,
	}); err != nil {
		return nil, err
	}

	return map[string]any{
		"conversationId": strconv.FormatInt(cInfo.ID, 10),
		"isSuccess":      true,
		"isExisted":      false,
	}, nil
}

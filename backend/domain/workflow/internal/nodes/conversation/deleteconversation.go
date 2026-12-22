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

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type DeleteConversationConfig struct{}

type DeleteConversation struct{}

func (d *DeleteConversationConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeConversationDelete,
		Name:    n.Data.Meta.Title,
		Configs: d,
	}

	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (d *DeleteConversationConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &DeleteConversation{}, nil
}

func (d *DeleteConversation) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	cInfo, err := resolveOwnedConversation(ctx, execCtx, in)
	if err != nil {
		return nil, err
	}
	if cInfo == nil {
		return nil, vo.WrapError(errno.ErrConversationOfAppNotFound, fmt.Errorf("conversation not found"))
	}

	if err = crossconversation.DefaultSVC().Delete(ctx, cInfo.ID); err != nil {
		return nil, err
	}

	return map[string]any{
		"isSuccess": true,
	}, nil
}

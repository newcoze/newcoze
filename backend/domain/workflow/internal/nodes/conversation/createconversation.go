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
	"strconv"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type CreateConversationConfig struct{}

type CreateConversation struct{}

func (c *CreateConversationConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeCreateConversation,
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

func (c *CreateConversationConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &CreateConversation{}, nil
}

func (c *CreateConversation) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)
	conversationName, _ := input["conversationName"].(string)

	conv, err := crossconversation.DefaultSVC().CreateConversation(ctx, &conventity.CreateMeta{
		SpaceID:    execCtx.ExeCfg.SpaceID,
		WorkflowID: execCtx.ExeCfg.ID,
		Env:        execEnvString(execCtx.ExeCfg.Mode),
		Name:       conversationName,
		ApiKeyID:   execCtx.ExeCfg.APIKeyID,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"isSuccess":      true,
		"conversationId": strconv.FormatInt(conv.ID, 10),
		"isExisted":      false,
	}, nil
}

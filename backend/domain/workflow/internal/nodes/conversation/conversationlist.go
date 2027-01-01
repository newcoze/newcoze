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
	"strings"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type ConversationList struct{}

type ConversationListConfig struct{}

func (c *ConversationListConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeConversationList,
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

func (c *ConversationListConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	return &ConversationList{}, nil
}

func optionalNonNegativeInt(in map[string]any, key string, def int) int {
	v, ok := in[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case int:
		if n >= 0 {
			return n
		}
	case int64:
		if n >= 0 {
			return int(n)
		}
	case float64:
		if n >= 0 {
			return int(n)
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && parsed >= 0 {
			return parsed
		}
	}
	return def
}

const maxConversationListOffset = 10000

func (c *ConversationList) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	execCtx := execute.GetExeCtx(ctx)

	limit := optionalNonNegativeInt(in, "limit", 100)
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := optionalNonNegativeInt(in, "offset", 0)
	if offset > maxConversationListOffset {
		offset = maxConversationListOffset
	}

	queryLimit := limit
	if offset > 0 {
		queryLimit = offset + limit
	}

	convs, _, err := crossconversation.DefaultSVC().List(ctx, &conventity.ListMeta{
		SpaceID:    execCtx.ExeCfg.SpaceID,
		WorkflowID: execCtx.ExeCfg.ID,
		Env:        execEnvString(execCtx.ExeCfg.Mode),
		Limit:      queryLimit,
		Page:       1,
	})
	if err != nil {
		return nil, err
	}

	if offset > 0 {
		if offset >= len(convs) {
			convs = convs[:0]
		} else {
			convs = convs[offset:]
		}
	}
	if len(convs) > limit {
		convs = convs[:limit]
	}

	resultList := make([]any, len(convs))
	for i, conv := range convs {
		resultList[i] = map[string]any{
			"conversationName": conv.Name,
			"conversationId":   strconv.FormatInt(conv.ID, 10),
		}
	}

	return map[string]any{
		"conversationList": resultList,
	}, nil
}

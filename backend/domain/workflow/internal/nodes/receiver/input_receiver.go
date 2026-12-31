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

package receiver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/compose"

	workflow0 "github.com/newcoze/newcoze/backend/api/model/workflow"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	sonic2 "github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type Config struct {
	OutputSchema string
}

func (c *Config) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	c.OutputSchema = n.Data.Inputs.OutputSchema

	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeInputReceiver,
		Name:    n.Data.Meta.Title,
		Configs: c,
	}

	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}

	return ns, nil
}

func (c *Config) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	nodeMeta := entity.NodeMetaByNodeType(entity.NodeTypeInputReceiver)
	if nodeMeta == nil {
		return nil, errors.New("node meta not found for input receiver")
	}

	interruptData := map[string]string{
		"content_type": "form_schema",
		"content":      c.OutputSchema,
	}

	interruptDataStr, err := sonic.ConfigStd.MarshalToString(interruptData) // keep the order of the keys
	if err != nil {
		return nil, err
	}

	return &InputReceiver{
		outputTypes:   ns.OutputTypes, // so the node can refer to its output types during execution
		nodeMeta:      *nodeMeta,
		nodeKey:       ns.Key,
		interruptData: interruptDataStr,
	}, nil
}

func (c *Config) RequireCheckpoint() bool {
	return true
}

type InputReceiver struct {
	outputTypes   map[string]*vo.TypeInfo
	interruptData string
	nodeKey       vo.NodeKey
	nodeMeta      entity.NodeTypeMeta
}

const (
	interruptedKey     = "&interrupted"
	receiverWarningKey = "receiver_warning_%d_%s"
)

func (i *InputReceiver) Invoke(ctx context.Context, _ map[string]any) (map[string]any, error) {
	var (
		resumeData string
		resumed    bool
		err        error
	)

	_ = compose.ProcessState(ctx, func(_ context.Context, s nodes.InterruptEventStore) error {
		resumeData, resumed = s.GetAndClearResumeData(i.nodeKey)
		return nil
	})

	if !resumed {
		var previouslyInterrupted bool
		_ = compose.ProcessState(ctx, func(_ context.Context, state nodes.IntermediateResultStore) error {
			irs := state.GetIntermediateResult(i.nodeKey)
			if len(irs) > 0 {
				_, previouslyInterrupted = irs[interruptedKey]
				if !previouslyInterrupted {
					state.SetIntermediateResult(i.nodeKey, map[string]any{interruptedKey: true})
				}
			}
			return nil
		})

		if previouslyInterrupted {
			return nil, compose.InterruptAndRerun
		}

		eventID, err := workflow.GetRepository().GenID(ctx)
		if err != nil {
			return nil, vo.WrapError(errno.ErrIDGenError, err)
		}
		return nil, compose.NewInterruptAndRerunErr(&entity.InterruptEvent{
			ID:            eventID,
			NodeKey:       i.nodeKey,
			NodeType:      entity.NodeTypeInputReceiver,
			NodeTitle:     i.nodeMeta.Name,
			NodeIcon:      i.nodeMeta.IconURI,
			InterruptData: i.interruptData,
			EventType:     entity.InterruptEventInput,
		})
	}

	execCtx := execute.GetExeCtx(ctx)
	if execCtx != nil && (execCtx.ExeCfg.BizType == workflowModel.BizTypeAgent || execCtx.ExeCfg.WorkflowMode == workflow0.WorkflowMode_ChatFlow) {
		resumeData, err = normalizeChatResumeData(resumeData, i.outputTypes)
		if err != nil {
			return nil, err
		}
	}

	out, err := jsonParseRelaxed(ctx, resumeData, i.outputTypes)
	if err != nil {
		return nil, err
	}

	return out, nil
}

func findColonSeparator(s string) (int, int) {
	halfIdx := strings.Index(s, ":")
	fullIdx := strings.Index(s, "：")
	switch {
	case halfIdx >= 0 && fullIdx >= 0:
		if halfIdx < fullIdx {
			return halfIdx, 1
		}
		return fullIdx, len("：")
	case halfIdx >= 0:
		return halfIdx, 1
	case fullIdx >= 0:
		return fullIdx, len("：")
	default:
		return -1, 0
	}
}

func normalizeChatResumeData(resumeData string, outputTypes map[string]*vo.TypeInfo) (string, error) {
	trimmed := strings.TrimSpace(resumeData)
	if trimmed == "" {
		return "{}", nil
	}

	if strings.HasPrefix(trimmed, "{") {
		var jsonMap map[string]any
		if err := sonic.UnmarshalString(trimmed, &jsonMap); err == nil && jsonMap != nil {
			return trimmed, nil
		}
	}

	sortedKeys := make([]string, 0, len(outputTypes))
	for k := range outputTypes {
		sortedKeys = append(sortedKeys, k)
	}
	slices.Sort(sortedKeys)

	m := make(map[string]any)
	filled := make(map[string]bool, len(sortedKeys))
	unassigned := make([]string, 0)
	lines := strings.Split(trimmed, "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		idx, sepLen := findColonSeparator(line)
		if idx > 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+sepLen:])
			_, declared := outputTypes[k]
			if k != "" && (declared || len(outputTypes) == 0) {
				m[k] = v
				filled[k] = true
				continue
			}
		}
		unassigned = append(unassigned, line)
	}

	if len(unassigned) > 0 {
		if len(sortedKeys) == 1 {
			onlyKey := sortedKeys[0]
			if !filled[onlyKey] {
				m[onlyKey] = trimmed
			}
		} else {
			missingKeys := make([]string, 0, len(sortedKeys))
			for _, k := range sortedKeys {
				if !filled[k] {
					missingKeys = append(missingKeys, k)
				}
			}
			if len(missingKeys) == 0 {
				return "", fmt.Errorf("输入恢复格式错误：存在无法归属的内容 %q，请使用 \"参数名: 参数值\" 格式（支持全角冒号）", unassigned[0])
			}
			for j, line := range unassigned {
				if j >= len(missingKeys) {
					return "", fmt.Errorf("输入恢复格式错误：无法归属第 %d 行内容 %q，请使用 \"参数名: 参数值\" 格式（支持全角冒号），待收集参数：%s", j+1, line, strings.Join(missingKeys, ", "))
				}
				m[missingKeys[j]] = line
			}
		}
	}

	return sonic.MarshalString(m)
}

func jsonParseRelaxed(ctx context.Context, data string, schema_ map[string]*vo.TypeInfo) (map[string]any, error) {
	var result map[string]any

	err := sonic2.UnmarshalString(data, &result)
	if err != nil {
		return nil, err
	}

	r, ws, err := nodes.ConvertInputs(ctx, result, schema_, nodes.SkipUnknownFields())
	if err != nil {
		return nil, err
	}
	if ws != nil && len(*ws) > 0 {
		logs.CtxWarnf(ctx, "convert inputs warnings: %v", *ws)
		var (
			executeID int64
			nodeKey   vo.NodeKey
		)
		if c := execute.GetExeCtx(ctx); c != nil {
			executeID = c.RootExecuteID
			nodeKey = c.NodeKey
		}

		warningKey := fmt.Sprintf(receiverWarningKey, executeID, nodeKey)
		ctxcache.Store(ctx, warningKey, *ws)
	}

	return r, nil
}

func (i *InputReceiver) ToCallbackOutput(ctx context.Context, output map[string]any) (
	*nodes.StructuredCallbackOutput, error) {
	var (
		executeID int64
		nodeKey   vo.NodeKey
	)
	if c := execute.GetExeCtx(ctx); c != nil {
		executeID = c.RootExecuteID
		nodeKey = c.NodeKey
	}

	warningKey := fmt.Sprintf(receiverWarningKey, executeID, nodeKey)

	var wfe vo.WorkflowError
	if warnings, ok := ctxcache.Get[nodes.ConversionWarnings](ctx, warningKey); ok {
		wfe = vo.WrapWarn(errno.ErrNodeOutputParseFail, warnings, errorx.KV("warnings", warnings.Error()))
	}
	return &nodes.StructuredCallbackOutput{
		Output: output,
		Error:  wfe,
		Input:  output, // set input to be the same as output
	}, nil
}

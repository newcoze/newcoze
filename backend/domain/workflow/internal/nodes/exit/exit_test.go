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

package exit

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes/emitter"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestExitConfig_Adapt(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects parent node", func(t *testing.T) {
		n := &vo.Node{ID: entity.ExitNodeKey}
		n.SetParent(&vo.Node{ID: "parent"})
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "cannot have parent")
	})

	t.Run("rejects wrong node id", func(t *testing.T) {
		n := &vo.Node{ID: "bad"}
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "exit node id must be")
	})

	t.Run("requires terminate plan", func(t *testing.T) {
		n := &vo.Node{
			ID:   entity.ExitNodeKey,
			Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "End"}, Inputs: &vo.Inputs{Exit: &vo.Exit{}}},
		}
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "TerminatePlan")

		nNilExit := &vo.Node{
			ID:   entity.ExitNodeKey,
			Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "End"}, Inputs: &vo.Inputs{}},
		}
		_, err = (&Config{}).Adapt(ctx, nNilExit)
		assert.ErrorContains(t, err, "TerminatePlan")
	})

	t.Run("validates content type and value type", func(t *testing.T) {
		n := &vo.Node{
			ID: entity.ExitNodeKey,
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "End"},
				Inputs: &vo.Inputs{
					Exit: &vo.Exit{TerminatePlan: ptr.Of(vo.UseAnswerContent)},
					OutputEmitter: &vo.OutputEmitter{
						Content: &vo.BlockInput{Type: vo.VariableTypeInteger},
					},
				},
			},
		}
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "content type must be")

		n.Data.Inputs.Content = &vo.BlockInput{
			Type:  vo.VariableTypeString,
			Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeRef},
		}
		_, err = (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "content value type must be")
	})

	t.Run("adapts streaming answer emitter config", func(t *testing.T) {
		cfg := &Config{}
		n := &vo.Node{
			ID: entity.ExitNodeKey,
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "End"},
				Inputs: &vo.Inputs{
					Exit: &vo.Exit{TerminatePlan: ptr.Of(vo.UseAnswerContent)},
					OutputEmitter: &vo.OutputEmitter{
						StreamingOutput: true,
						Content: &vo.BlockInput{
							Type:  vo.VariableTypeString,
							Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "hello {{x}}"},
						},
					},
				},
			},
		}
		ns, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		assert.True(t, ns.StreamConfigs.RequireStreamingInput)
		assert.Equal(t, "hello {{x}}", cfg.Template)
		assert.Equal(t, vo.UseAnswerContent, cfg.TerminatePlan)
	})
}

func TestExit_BuildInvokeAndCallbackOutput(t *testing.T) {
	ctx := context.Background()
	ns := &schema.NodeSchema{Key: entity.ExitNodeKey}

	t.Run("build return variables", func(t *testing.T) {
		built, err := (&Config{TerminatePlan: vo.ReturnVariables}).Build(ctx, ns)
		require.NoError(t, err)
		e, ok := built.(*Exit)
		require.True(t, ok)

		out, err := e.Invoke(ctx, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{}, out)

		out, err = e.Invoke(ctx, map[string]any{"a": 1})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"a": 1}, out)
	})

	t.Run("build answer emitter", func(t *testing.T) {
		built, err := (&Config{TerminatePlan: vo.UseAnswerContent, Template: "tpl"}).Build(ctx, ns)
		require.NoError(t, err)
		em, ok := built.(*emitter.OutputEmitter)
		require.True(t, ok)
		assert.Equal(t, "tpl", em.Template)
	})

	t.Run("ToCallbackOutput nil exe ctx subworkflow and root", func(t *testing.T) {
		e := &Exit{}
		outMap := map[string]any{"msg": "ok"}

		sco, err := e.ToCallbackOutput(ctx, outMap)
		require.NoError(t, err)
		assert.Equal(t, outMap, sco.Output)
		assert.Nil(t, sco.Answer)

		mockey.PatchConvey("subworkflow ctx", t, func() {
			mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
				SubWorkflowCtx: &execute.SubWorkflowCtx{SubExecuteID: 1},
			}).Build()
			sco, err := e.ToCallbackOutput(ctx, outMap)
			require.NoError(t, err)
			assert.Nil(t, sco.Answer)
		})

		mockey.PatchConvey("root workflow ctx", t, func() {
			mockey.Mock(execute.GetExeCtx).Return(&execute.Context{}).Build()
			sco, err := e.ToCallbackOutput(ctx, outMap)
			require.NoError(t, err)
			require.NotNil(t, sco.Answer)
			assert.JSONEq(t, `{"msg":"ok"}`, *sco.Answer)
		})
	})
}

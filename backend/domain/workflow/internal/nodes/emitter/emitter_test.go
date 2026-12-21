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

package emitter

import (
	"context"
	"io"
	"testing"

	"github.com/cloudwego/eino/compose"
	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workflow2 "github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
)

type stubDynSources struct {
	sources map[string]*schema.SourceInfo
}

func (s *stubDynSources) GetDynamicStreamType(vo.NodeKey, string) (schema.FieldStreamType, error) {
	return schema.FieldNotStream, nil
}
func (s *stubDynSources) GetAllDynamicStreamTypes(vo.NodeKey) (map[string]schema.FieldStreamType, error) {
	return nil, nil
}
func (s *stubDynSources) GetSourceForPath(vo.NodeKey, compose.FieldPath) *schema.SourceInfo {
	return nil
}
func (s *stubDynSources) GetFullSources(vo.NodeKey) map[string]*schema.SourceInfo {
	return s.sources
}

func TestEmitter_AdaptAndBuild(t *testing.T) {
	ctx := context.Background()

	cfg := &Config{}
	n := &vo.Node{
		ID: "em1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "Emitter"},
			Inputs: &vo.Inputs{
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
	assert.Equal(t, entity.NodeTypeOutputEmitter, ns.Type)
	assert.True(t, ns.StreamConfigs.RequireStreamingInput)
	assert.Equal(t, "hello {{x}}", cfg.Template)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	assert.Equal(t, "hello {{x}}", built.(*OutputEmitter).Template)

	// invalid content type / value type
	n.Data.Inputs.Content = &vo.BlockInput{Type: vo.VariableTypeInteger}
	_, err = (&Config{}).Adapt(ctx, n)
	assert.Error(t, err)

	n.Data.Inputs.Content = &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeRef}}
	_, err = (&Config{}).Adapt(ctx, n)
	assert.Error(t, err)
}

func TestEmitter_InvokeTransformAndCallbacks(t *testing.T) {
	ctx := context.Background()

	t.Run("Invoke renders template", func(t *testing.T) {
		em := &OutputEmitter{Template: "hi {{name}}", NodeKey: "em1"}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) nodes.DynamicStreamContainer {
				return &stubDynSources{sources: map[string]*schema.SourceInfo{"name": {FieldType: schema.FieldNotStream}}}
			}),
		)
		require.NoError(t, g.AddLambdaNode("em1", compose.InvokableLambda(em.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "em1"))
		require.NoError(t, g.AddEdge("em1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)

		out, err := r.Invoke(ctx, map[string]any{"name": "world"})
		require.NoError(t, err)
		assert.Equal(t, "hi world", out[outputKey])
	})

	t.Run("Transform streams literal and stream parts", func(t *testing.T) {
		em := &OutputEmitter{Template: "A:{{s}}:{{sk}}:{{inv}}:B", NodeKey: "em1"}
		sources := map[string]*schema.SourceInfo{
			"s":  {FieldType: schema.FieldIsStream},
			"sk": {FieldType: schema.FieldSkipped},
		}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) nodes.DynamicStreamContainer {
				return &stubDynSources{sources: sources}
			}),
		)
		require.NoError(t, g.AddLambdaNode("em1", compose.TransformableLambda(em.Transform)))
		require.NoError(t, g.AddEdge(compose.START, "em1"))
		require.NoError(t, g.AddEdge("em1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)

		sr, err := r.Transform(ctx, einoSchema.StreamReaderFromArray([]map[string]any{
			{"s": "he"},
			{"s": "llo" + nodes.KeyIsFinished},
		}))
		require.NoError(t, err)
		defer sr.Close()

		var got string
		for {
			chunk, err := sr.Recv()
			if err == io.EOF {
				break
			}
			require.NoError(t, err)
			got += nodes.TrimKeyFinishedMarker(chunk[outputKey].(string))
		}
		assert.Equal(t, "A:hello::{{inv}}:B", got)
	})

	t.Run("ToCallbackInput and ToCallbackOutput attach extra once", func(t *testing.T) {
		em := &OutputEmitter{}
		c := ctxcache.Init(ctx)

		in1, err := em.ToCallbackInput(c, map[string]any{"k": "v"})
		require.NoError(t, err)
		assert.Equal(t, workflow2.TerminatePlanType_USESETTING, in1.Extra["terminal_plan"])

		in2, err := em.ToCallbackInput(c, map[string]any{"k": "v"})
		require.NoError(t, err)
		assert.Nil(t, in2.Extra)

		c2 := ctxcache.Init(ctx)
		out1, err := em.ToCallbackOutput(c2, map[string]any{outputKey: "ans"})
		require.NoError(t, err)
		assert.Equal(t, "ans", *out1.Answer)
		assert.Equal(t, workflow2.TerminatePlanType_USESETTING, out1.Extra["terminal_plan"])

		out2, err := em.ToCallbackOutput(c2, map[string]any{outputKey: "2"})
		require.NoError(t, err)
		assert.Nil(t, out2.Extra)
	})
}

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

package textprocessor

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type stubDynamicState struct {
	sources map[string]*schema.SourceInfo
}

func (s *stubDynamicState) GetDynamicStreamType(_ vo.NodeKey, _ string) (schema.FieldStreamType, error) {
	return schema.FieldNotStream, nil
}
func (s *stubDynamicState) GetAllDynamicStreamTypes(_ vo.NodeKey) (map[string]schema.FieldStreamType, error) {
	return nil, nil
}
func (s *stubDynamicState) GetSourceForPath(_ vo.NodeKey, _ compose.FieldPath) *schema.SourceInfo {
	return nil
}
func (s *stubDynamicState) GetFullSources(_ vo.NodeKey) map[string]*schema.SourceInfo {
	return s.sources
}

func TestTextProcessor_AdaptAndBuild(t *testing.T) {
	ctx := context.Background()

	t.Run("adapt concat", func(t *testing.T) {
		cfg := &Config{}
		n := &vo.Node{
			ID: "tp1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Concat"},
				Inputs: &vo.Inputs{
					TextProcessor: &vo.TextProcessor{
						Method: vo.Concat,
						ConcatParams: []*vo.Param{
							{Name: "concatResult", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "{{a}}-{{b}}"}}},
							{Name: "arrayItemConcatChar", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: ","}}},
						},
					},
				},
				Outputs: []any{&vo.Variable{Name: OutputKey, Type: vo.VariableTypeString}},
			},
		}
		ns, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, entity.NodeTypeTextProcessor, ns.Type)
		assert.Equal(t, ConcatText, cfg.Type)
		assert.Equal(t, "{{a}}-{{b}}", cfg.Tpl)
		assert.Equal(t, ",", cfg.ConcatChar)
	})

	t.Run("adapt split", func(t *testing.T) {
		cfg := &Config{}
		n := &vo.Node{
			ID: "tp2",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Split"},
				Inputs: &vo.Inputs{
					TextProcessor: &vo.TextProcessor{
						Method: vo.Split,
						SplitParams: []*vo.Param{
							{Name: "delimiters", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: []any{",", ";"}}}},
						},
					},
				},
			},
		}
		_, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, SplitText, cfg.Type)
		assert.Equal(t, []string{",", ";"}, cfg.Separators)
	})

	t.Run("adapt unsupported method", func(t *testing.T) {
		_, err := (&Config{}).Adapt(ctx, &vo.Node{
			ID:   "tp3",
			Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Bad"}, Inputs: &vo.Inputs{TextProcessor: &vo.TextProcessor{Method: "bad"}}},
		})
		assert.Error(t, err)
	})

	t.Run("build concat missing tpl", func(t *testing.T) {
		_, err := (&Config{Type: ConcatText}).Build(ctx, &schema.NodeSchema{Key: "tp1"})
		assert.Error(t, err)
	})
}

func TestTextProcessor_Invoke(t *testing.T) {
	ctx := context.Background()

	t.Run("concat via eino graph with array rendering", func(t *testing.T) {
		tp := &TextProcessor{
			typ:        ConcatText,
			tpl:        "{{name}}: {{items}}",
			concatChar: "|",
			nodeKey:    "tp1",
		}
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(_ context.Context) nodes.DynamicStreamContainer {
				return &stubDynamicState{
					sources: map[string]*schema.SourceInfo{
						"name":  {FieldType: schema.FieldNotStream},
						"items": {FieldType: schema.FieldNotStream},
					},
				}
			}),
		)
		require.NoError(t, g.AddLambdaNode("tp1", compose.InvokableLambda(tp.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "tp1"))
		require.NoError(t, g.AddEdge("tp1", compose.END))
		r, err := g.Compile(ctx)
		require.NoError(t, err)

		out, err := r.Invoke(ctx, map[string]any{
			"name":  "list",
			"items": []any{"a", nil, map[string]any{"k": 1}},
		})
		require.NoError(t, err)
		assert.Equal(t, `list: a||{"k":1}`, out[OutputKey])
	})

	t.Run("concat without resolved sources fails", func(t *testing.T) {
		tp := &TextProcessor{typ: ConcatText, tpl: "{{a}}", nodeKey: "tp1"}
		_, err := tp.Invoke(ctx, map[string]any{"a": "x"})
		assert.ErrorContains(t, err, "resolved sources")
	})

	t.Run("split multiple delimiters and error cases", func(t *testing.T) {
		tp := &TextProcessor{typ: SplitText, separators: []string{",", ";"}}
		out, err := tp.Invoke(ctx, map[string]any{"String": "a,b;c,d"})
		require.NoError(t, err)
		assert.Equal(t, []any{"a", "b", "c", "d"}, out[OutputKey])

		_, err = tp.Invoke(ctx, map[string]any{})
		assert.ErrorContains(t, err, "requried")

		_, err = tp.Invoke(ctx, map[string]any{"String": 123})
		assert.ErrorContains(t, err, "must string")
	})

	t.Run("unsupported type", func(t *testing.T) {
		tp := &TextProcessor{typ: "unknown"}
		_, err := tp.Invoke(ctx, map[string]any{})
		assert.Error(t, err)
	})
}

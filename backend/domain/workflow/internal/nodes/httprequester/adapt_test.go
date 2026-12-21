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

package httprequester

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestHTTPAdaptHelpers(t *testing.T) {
	t.Run("extractBracesContent", func(t *testing.T) {
		assert.Equal(t, []string{"a", "b.c"}, extractBracesContent("https://x/{{a}}/{{b.c}}"))
		assert.Nil(t, extractBracesContent("https://plain"))
	})

	t.Run("getTypeInfoByPath", func(t *testing.T) {
		m := map[string]*vo.TypeInfo{
			"user": {
				Type: vo.DataTypeObject,
				Properties: map[string]*vo.TypeInfo{
					"name": {Type: vo.DataTypeString},
				},
			},
		}
		ti, ok := getTypeInfoByPath("user", []string{"name"}, m)
		assert.True(t, ok)
		assert.Equal(t, vo.DataTypeString, ti.Type)
		_, ok = getTypeInfoByPath("user", []string{"missing"}, m)
		assert.False(t, ok)
		_, ok = getTypeInfoByPath("missing", nil, m)
		assert.False(t, ok)
	})

	t.Run("extractImplicitDependency and setHttpRequesterInputsForNodeSchema", func(t *testing.T) {
		srcNode := &vo.Node{
			ID:   "src",
			Type: entity.NodeTypeLLM.IDStr(),
			Data: &vo.Data{
				Outputs: []any{
					&vo.Variable{Name: "token", Type: vo.VariableTypeString},
				},
			},
		}
		httpNode := &vo.Node{
			ID:   "h1",
			Type: entity.NodeTypeHTTPRequester.IDStr(),
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					HttpRequestNode: &vo.HttpRequestNode{
						APIInfo: vo.APIInfo{
							URL: "https://example.com/{{block_output_src.token}}/{{global_variable_app[\"env\"]}}",
						},
						Body: vo.Body{
							BodyType: string(BodyTypeJSON),
							BodyData: &vo.BodyData{Json: `{"t":"{{block_output_src.token}}"}`},
						},
						Headers: []*vo.Param{
							{Name: "X-Test", Input: &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "1"}}},
						},
						Auth: func() *vo.Auth {
							a := &vo.Auth{AuthOpen: true, AuthType: "BEARER_AUTH"}
							a.AuthData.BearerTokenData = []*vo.Param{
								{Input: &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "tok"}}},
							}
							return a
						}(),
					},
				},
			},
		}
		c := &vo.Canvas{Nodes: []*vo.Node{srcNode, httpNode}}
		deps, err := extractImplicitDependency(httpNode, c)
		require.NoError(t, err)
		require.Len(t, deps, 1)
		assert.Equal(t, "src", deps[0].NodeID)
		assert.Equal(t, vo.DataTypeString, deps[0].TypeInfo.Type)

		ns := &schema.NodeSchema{Key: "h1"}
		require.NoError(t, setHttpRequesterInputsForNodeSchema(httpNode, ns, deps))
		assert.NotEmpty(t, ns.InputSources)

		// Invalid block_output_ variable
		badNode := &vo.Node{
			ID: "h2",
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					HttpRequestNode: &vo.HttpRequestNode{
						APIInfo: vo.APIInfo{URL: "https://example.com/{{block_output_onlyone}}"},
						Body:    vo.Body{BodyType: string(BodyTypeNone)},
					},
				},
			},
		}
		_, err = extractImplicitDependency(badNode, &vo.Canvas{Nodes: []*vo.Node{badNode}})
		assert.Error(t, err)
	})
}

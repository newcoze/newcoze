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

package adaptor

import (
	"context"
	"testing"

	einoCompose "github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestAdaptorHelpers(t *testing.T) {
	t.Run("EdgeToConnection", func(t *testing.T) {
		c := EdgeToConnection(&vo.Edge{
			SourceNodeID: "a",
			SourcePortID: "p",
			TargetNodeID: "b",
			TargetPortID: "loop-function-inline-input",
		})
		assert.Equal(t, vo.NodeKey("a"), c.FromNode)
		assert.Equal(t, vo.NodeKey(einoCompose.END), c.ToNode)
		require.NotNil(t, c.FromPort)
		assert.Equal(t, "p", *c.FromPort)
	})

	t.Run("normalizePorts selector and loop outputs", func(t *testing.T) {
		pTrue := "true"
		pFalse := "false"
		pTrue2 := "true_2"
		pLoop := "loop-output"
		pBad := "true_x"
		nodeMap := map[string]*vo.Node{
			"sel": {ID: "sel", Type: entity.NodeTypeSelector.IDStr()},
			"lp":  {ID: "lp", Type: entity.NodeTypeLoop.IDStr()},
		}
		conns, err := normalizePorts([]*schema.Connection{
			{FromNode: "sel", ToNode: "a", FromPort: &pTrue},
			{FromNode: "sel", ToNode: "b", FromPort: &pFalse},
			{FromNode: "sel", ToNode: "c", FromPort: &pTrue2},
			{FromNode: "lp", ToNode: "d", FromPort: &pLoop},
		}, nodeMap)
		require.NoError(t, err)
		assert.Equal(t, "branch_0", *conns[0].FromPort)
		assert.Equal(t, schema.PortDefault, *conns[1].FromPort)
		assert.Equal(t, "branch_2", *conns[2].FromPort)
		assert.Nil(t, conns[3].FromPort)

		_, err = normalizePorts([]*schema.Connection{{FromNode: "sel", ToNode: "a", FromPort: &pBad}}, nodeMap)
		assert.Error(t, err)

		_, err = normalizePorts([]*schema.Connection{{FromNode: "missing", ToNode: "a", FromPort: &pTrue}}, nodeMap)
		assert.Error(t, err)
	})

	t.Run("toExceptionConfig", func(t *testing.T) {
		cfg, err := toExceptionConfig(&vo.Node{Data: &vo.Data{Inputs: &vo.Inputs{}}}, entity.NodeTypeLLM)
		require.NoError(t, err)
		assert.Nil(t, cfg)

		_, err = toExceptionConfig(&vo.Node{
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					SettingOnError: &vo.SettingOnError{
						ProcessType: ptr.Of(vo.ErrorProcessTypeReturnDefaultData),
					},
				},
			},
		}, entity.NodeTypeLLM)
		assert.ErrorContains(t, err, "dataOnError is not specified")

		cfg, err = toExceptionConfig(&vo.Node{
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					SettingOnError: &vo.SettingOnError{
						Switch:    true,
						DataOnErr: `{"x":1}`,
						TimeoutMs: 500,
					},
				},
			},
		}, entity.NodeTypeLLM)
		require.NoError(t, err)
		require.NotNil(t, cfg.ProcessType)
		assert.Equal(t, vo.ErrorProcessTypeReturnDefaultData, *cfg.ProcessType)
		assert.Equal(t, int64(500), cfg.TimeoutMS)
	})

	t.Run("NodeToNodeSchema skips comment and rejects unknown type", func(t *testing.T) {
		ns, h, err := NodeToNodeSchema(context.Background(), &vo.Node{
			ID:   "cmt",
			Type: entity.NodeTypeComment.IDStr(),
		}, &vo.Canvas{})
		require.NoError(t, err)
		assert.Nil(t, ns)
		assert.Nil(t, h)

		_, _, err = NodeToNodeSchema(context.Background(), &vo.Node{
			ID:   "unk",
			Type: "99999",
		}, &vo.Canvas{})
		assert.ErrorContains(t, err, "unsupported block type")
	})
}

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

package entry

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestEntryConfig_Adapt(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects parent node", func(t *testing.T) {
		n := &vo.Node{ID: entity.EntryNodeKey}
		n.SetParent(&vo.Node{ID: "parent"})
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "cannot have parent")
	})

	t.Run("rejects wrong node id", func(t *testing.T) {
		n := &vo.Node{ID: "wrong"}
		_, err := (&Config{}).Adapt(ctx, n)
		assert.ErrorContains(t, err, "entry node id must be")
	})

	t.Run("adapts outputs and default values", func(t *testing.T) {
		cfg := &Config{}
		n := &vo.Node{
			ID: entity.EntryNodeKey,
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Start"},
				Outputs: []any{
					&vo.Variable{Name: "s", Type: vo.VariableTypeString, DefaultValue: "hi"},
					&vo.Variable{Name: "n", Type: vo.VariableTypeInteger, DefaultValue: int64(7)},
					&vo.Variable{Name: "plain", Type: vo.VariableTypeString},
				},
			},
		}
		ns, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, entity.NodeTypeEntry, ns.Type)
		assert.Equal(t, map[string]any{"s": "hi", "n": int64(7)}, cfg.DefaultValues)
		assert.Contains(t, ns.OutputTypes, "plain")
	})
}

func TestEntry_BuildAndInvoke(t *testing.T) {
	ctx := context.Background()
	ns := &schema.NodeSchema{
		Key: entity.EntryNodeKey,
		OutputTypes: map[string]*vo.TypeInfo{
			"s":   {Type: vo.DataTypeString},
			"arr": {Type: vo.DataTypeArray, ElemTypeInfo: &vo.TypeInfo{Type: vo.DataTypeString}},
			"obj": {Type: vo.DataTypeObject, Properties: map[string]*vo.TypeInfo{"k": {Type: vo.DataTypeString}}},
			"num": {Type: vo.DataTypeInteger},
		},
	}
	cfg := &Config{
		DefaultValues: map[string]any{
			"s":   "default_s",
			"arr": []any{"a"},
			"obj": map[string]any{"k": "v"},
			"num": "42",
		},
	}
	nodeAny, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	e := nodeAny.(*Entry)

	t.Run("fills missing and empty values", func(t *testing.T) {
		out, err := e.Invoke(ctx, map[string]any{
			"s":   "",
			"arr": []any{},
			"obj": map[string]any{},
		})
		require.NoError(t, err)
		assert.Equal(t, "default_s", out["s"])
		assert.Equal(t, []any{"a"}, out["arr"])
		assert.Equal(t, map[string]any{"k": "v"}, out["obj"])
		assert.Equal(t, int64(42), out["num"])
	})

	t.Run("preserves non-empty input values", func(t *testing.T) {
		out, err := e.Invoke(ctx, map[string]any{
			"s":   "custom",
			"arr": []any{"x"},
			"obj": map[string]any{"k": "z"},
			"num": int64(9),
		})
		require.NoError(t, err)
		assert.Equal(t, "custom", out["s"])
		assert.Equal(t, []any{"x"}, out["arr"])
		assert.Equal(t, map[string]any{"k": "z"}, out["obj"])
		assert.Equal(t, int64(9), out["num"])
	})

	t.Run("build fails on invalid default value", func(t *testing.T) {
		badCfg := &Config{DefaultValues: map[string]any{"num": "not-int"}}
		_, err := badCfg.Build(ctx, ns)
		assert.Error(t, err)
	})
}

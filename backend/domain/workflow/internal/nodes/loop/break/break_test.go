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

package _break

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
)

func TestBreakNode(t *testing.T) {
	ctx := context.Background()
	cfg := &Config{}
	ns, err := cfg.Adapt(ctx, &vo.Node{
		ID:   "brk_1",
		Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "Break"}},
	})
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeBreak, ns.Type)
	assert.Equal(t, vo.NodeKey("brk_1"), ns.Key)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	b := built.(*Break)

	hasBreak := any(false)
	ctx = nodes.InitIntermediateVars(ctx, map[string]*any{
		BreakKey: &hasBreak,
	}, map[string]*vo.TypeInfo{
		BreakKey: {Type: vo.DataTypeBoolean},
	})

	out, err := b.Invoke(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, out)
	assert.Equal(t, true, hasBreak)

	// missing break key returns error
	emptyCtx := nodes.InitIntermediateVars(context.Background(), map[string]*any{}, map[string]*vo.TypeInfo{})
	_, err = b.Invoke(emptyCtx, nil)
	assert.Error(t, err)
}

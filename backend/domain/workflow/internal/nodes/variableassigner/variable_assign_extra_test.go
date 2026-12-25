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

package variableassigner

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/domain/workflow/variable"
	mockvar "github.com/newcoze/newcoze/backend/domain/workflow/variable/varmock"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestVariableAssigner_AdaptBuildAndInvoke(t *testing.T) {
	ctx := context.Background()

	n := &vo.Node{
		ID: "va1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "Assign"},
			Inputs: &vo.Inputs{
				InputParameters: []*vo.Param{
					{
						Left: &vo.BlockInput{
							Type: vo.VariableTypeString,
							Value: &vo.BlockInputValue{
								Type:    vo.BlockInputValueTypeRef,
								Content: map[string]any{"source": string(vo.RefSourceTypeGlobalUser), "path": []string{"theme"}},
							},
						},
						Input: &vo.BlockInput{
							Type:  vo.VariableTypeString,
							Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "dark"},
						},
					},
				},
			},
		},
	}

	mockey.PatchConvey("Adapt Build and Invoke global app and user vars", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockUser := mockvar.NewMockStore(ctrl)
		mockey.Mock(variable.GetVariableHandler).Return(&variable.Handler{UserVarStore: mockUser}).Build()

		cfg := &Config{}
		ns, err := cfg.Adapt(ctx, n)
		require.NoError(t, err)
		require.Len(t, cfg.Pairs, 1)

		// Build rejects GlobalSystem and nil variable type
		_, err = (&Config{Pairs: []*Pair{{Left: vo.Reference{VariableType: ptr.Of(vo.GlobalSystem)}}}}).Build(ctx, ns)
		assert.Error(t, err)
		_, err = (&Config{Pairs: []*Pair{{Left: vo.Reference{}}}}).Build(ctx, ns)
		assert.Error(t, err)

		built, err := cfg.Build(ctx, ns)
		require.NoError(t, err)
		va := built.(*VariableAssigner)

		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			RootCtx: execute.RootCtx{ExeCfg: workflowModel.ExecuteConfig{AppID: ptr.Of(int64(1))}},
		}).Build()

		mockUser.EXPECT().Set(ctx, compose.FieldPath{"theme"}, "dark", gomock.Any()).Return(nil)
		out, err := va.Invoke(ctx, map[string]any{"theme": "dark"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		_, err = va.Invoke(ctx, map[string]any{})
		assert.Error(t, err)

		// GlobalAPP assignment
		appVars := execute.NewAppVariables()
		mockey.Mock(execute.GetAppVarStore).Return(appVars).Build()
		vaApp := &VariableAssigner{
			pairs: []*Pair{{Left: vo.Reference{VariableType: ptr.Of(vo.GlobalAPP), FromPath: compose.FieldPath{"k"}}, Right: compose.FieldPath{"v"}}},
		}
		out, err = vaApp.Invoke(ctx, map[string]any{"v": "hello"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		got, ok := appVars.Get("k")
		assert.True(t, ok)
		assert.Equal(t, "hello", got)
	})

	t.Run("InLoopConfig Adapt requires parent", func(t *testing.T) {
		_, err := (&InLoopConfig{}).Adapt(ctx, &vo.Node{ID: "il1", Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "IL"}, Inputs: &vo.Inputs{}}})
		assert.ErrorContains(t, err, "must have parent")

		parent := &vo.Node{
			ID:   "loop_1",
			Data: &vo.Data{Inputs: &vo.Inputs{Loop: &vo.Loop{VariableParameters: []*vo.Param{{Name: "acc"}}}}},
		}
		child := &vo.Node{
			ID: "il2",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "IL"},
				Inputs: &vo.Inputs{
					InputParameters: []*vo.Param{
						{
							Left:  &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeRef, Content: map[string]any{"source": string(vo.RefSourceTypeBlockOutput), "blockID": "loop_1", "name": "acc"}}},
							Right: &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(3)}},
						},
					},
				},
			},
		}
		child.SetParent(parent)
		cfg := &InLoopConfig{}
		ns, err := cfg.Adapt(ctx, child)
		require.NoError(t, err)
		built, err := cfg.Build(ctx, &schema.NodeSchema{Key: ns.Key})
		require.NoError(t, err)
		assert.NotNil(t, built.(*InLoop))
	})
}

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

package database

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	crossdatabase "github.com/newcoze/newcoze/backend/crossdomain/database"
	"github.com/newcoze/newcoze/backend/crossdomain/database/databasemock"
	dbmodel "github.com/newcoze/newcoze/backend/crossdomain/database/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestDatabaseAdaptHelpers(t *testing.T) {
	ops := map[string]dbmodel.Operator{
		"EQUAL":         dbmodel.OperatorEqual,
		"NOT_EQUAL":     dbmodel.OperatorNotEqual,
		"GREATER_THAN":  dbmodel.OperatorGreater,
		"LESS_THAN":     dbmodel.OperatorLesser,
		"GREATER_EQUAL": dbmodel.OperatorGreaterOrEqual,
		"LESS_EQUAL":    dbmodel.OperatorLesserOrEqual,
		"IN":            dbmodel.OperatorIn,
		"NOT_IN":        dbmodel.OperatorNotIn,
		"IS_NULL":       dbmodel.OperatorIsNull,
		"IS_NOT_NULL":   dbmodel.OperatorIsNotNull,
		"LIKE":          dbmodel.OperatorLike,
		"NOT_LIKE":      dbmodel.OperatorNotLike,
	}
	for in, want := range ops {
		got, err := operationToOperator(in)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err := operationToOperator("BAD")
	assert.Error(t, err)

	rel, err := convertLogicTypeToRelation(vo.DatabaseLogicAnd)
	require.NoError(t, err)
	assert.Equal(t, dbmodel.ClauseRelationAND, rel)
	rel, err = convertLogicTypeToRelation(vo.DatabaseLogicOr)
	require.NoError(t, err)
	assert.Equal(t, dbmodel.ClauseRelationOR, rel)
	_, err = convertLogicTypeToRelation(vo.DatabaseLogicType("BAD"))
	assert.Error(t, err)
}

func TestDatabaseInsertUpdateDelete(t *testing.T) {
	ctx := context.Background()
	outSchema := &schema.NodeSchema{
		OutputTypes: map[string]*vo.TypeInfo{
			"outputList": {
				Type: vo.DataTypeArray,
				ElemTypeInfo: &vo.TypeInfo{
					Type:       vo.DataTypeObject,
					Properties: map[string]*vo.TypeInfo{},
				},
			},
			"rowNum": {Type: vo.DataTypeInteger},
		},
	}

	mockey.PatchConvey("Insert Update Delete Build Invoke and ToCallbackInput", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockDB := databasemock.NewMockDatabase(ctrl)
		mockey.Mock(crossdatabase.DefaultSVC).Return(mockDB).Build()
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			RootCtx: execute.RootCtx{
				ExeCfg: workflowModel.ExecuteConfig{
					Mode:        workflowModel.ExecuteModeDebug,
					Operator:    1,
					ConnectorID: 2,
				},
			},
		}).Build()

		n := int64(1)
		// Insert
		_, err := (&InsertConfig{}).Build(ctx, outSchema)
		assert.Error(t, err)
		insAny, err := (&InsertConfig{DatabaseInfoID: 10}).Build(ctx, outSchema)
		require.NoError(t, err)
		ins := insAny.(*Insert)
		mockDB.EXPECT().Insert(ctx, gomock.Any()).Return(&dbmodel.Response{RowNumber: &n}, nil)
		out, err := ins.Invoke(ctx, map[string]any{"__setting_field_f1": "v1"})
		require.NoError(t, err)
		assert.Equal(t, int64(1), out[rowNum])
		cb, err := ins.ToCallbackInput(ctx, map[string]any{"__setting_field_f1": "v1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"10"}, cb.Input["databaseInfoList"])

		// Update
		cg := &dbmodel.ClauseGroup{Single: &dbmodel.Clause{Left: "id", Operator: dbmodel.OperatorEqual}}
		_, err = (&UpdateConfig{}).Build(ctx, outSchema)
		assert.Error(t, err)
		_, err = (&UpdateConfig{DatabaseInfoID: 10}).Build(ctx, outSchema)
		assert.Error(t, err)
		updAny, err := (&UpdateConfig{DatabaseInfoID: 10, ClauseGroup: cg}).Build(ctx, outSchema)
		require.NoError(t, err)
		upd := updAny.(*Update)
		mockDB.EXPECT().Update(ctx, gomock.Any()).Return(&dbmodel.Response{RowNumber: &n}, nil)
		out, err = upd.Invoke(ctx, map[string]any{"__condition_right_0": int64(5), "__setting_field_f1": "v2"})
		require.NoError(t, err)
		assert.Equal(t, int64(1), out[rowNum])
		cb, err = upd.ToCallbackInput(ctx, map[string]any{"__condition_right_0": int64(5), "__setting_field_f1": "v2"})
		require.NoError(t, err)
		assert.Contains(t, cb.Input, "updateParam")

		// Delete
		_, err = (&DeleteConfig{}).Build(ctx, outSchema)
		assert.Error(t, err)
		_, err = (&DeleteConfig{DatabaseInfoID: 10}).Build(ctx, outSchema)
		assert.Error(t, err)
		delAny, err := (&DeleteConfig{DatabaseInfoID: 10, ClauseGroup: cg}).Build(ctx, outSchema)
		require.NoError(t, err)
		del := delAny.(*Delete)
		mockDB.EXPECT().Delete(ctx, gomock.Any()).Return(&dbmodel.Response{RowNumber: &n}, nil)
		out, err = del.Invoke(ctx, map[string]any{"__condition_right_0": int64(5)})
		require.NoError(t, err)
		assert.Equal(t, int64(1), out[rowNum])
		cb, err = del.ToCallbackInput(ctx, map[string]any{"__condition_right_0": int64(5)})
		require.NoError(t, err)
		assert.Contains(t, cb.Input, "deleteParam")
	})
}

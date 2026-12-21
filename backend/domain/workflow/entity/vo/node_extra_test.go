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

package vo

import (
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/config/base"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func TestTypeInfoZeroAndNamedTypeConversions(t *testing.T) {
	assert.Equal(t, "", (&TypeInfo{Type: DataTypeString}).Zero())
	assert.Equal(t, int64(0), (&TypeInfo{Type: DataTypeInteger}).Zero())
	assert.Equal(t, float64(0), (&TypeInfo{Type: DataTypeNumber}).Zero())
	assert.Equal(t, false, (&TypeInfo{Type: DataTypeBoolean}).Zero())
	assert.Equal(t, "", (&TypeInfo{Type: DataTypeTime}).Zero())
	assert.Equal(t, "", (&TypeInfo{Type: DataTypeFile}).Zero())
	assert.Nil(t, (&TypeInfo{Type: DataTypeObject}).Zero())
	assert.Nil(t, (&TypeInfo{Type: DataTypeArray}).Zero())

	nti := &NamedTypeInfo{
		Name: "root",
		Type: DataTypeObject,
		Properties: []*NamedTypeInfo{
			{Name: "s", Type: DataTypeString, Required: true, Desc: "str"},
			{Name: "f", Type: DataTypeFile, FileType: ptr.Of(FileTypeImage)},
			{Name: "arr", Type: DataTypeArray, ElemTypeInfo: &NamedTypeInfo{Name: "e", Type: DataTypeInteger}},
		},
	}
	param, err := nti.ToParameterInfo()
	require.NoError(t, err)
	assert.Equal(t, schema.Object, param.Type)
	assert.Equal(t, schema.String, param.SubParams["s"].Type)
	assert.True(t, param.SubParams["s"].Required)
	assert.Equal(t, schema.Array, param.SubParams["arr"].Type)
	assert.Equal(t, schema.Integer, param.SubParams["arr"].ElemInfo.Type)

	v, err := nti.ToVariable()
	require.NoError(t, err)
	assert.Equal(t, VariableTypeObject, v.Type)
	vars := v.Schema.([]*Variable)
	require.Len(t, vars, 3)
	assert.Equal(t, AssistTypeImage, vars[1].AssistType)
	assert.Equal(t, VariableTypeList, vars[2].Type)
}

func TestWorkflowErrorHelpersAndParseVariable(t *testing.T) {
	root := errors.New("root cause")
	wfe := WrapError(errno.ErrInvalidParameter, root)
	assert.Equal(t, LevelError, wfe.Level())
	assert.Contains(t, wfe.Error(), "root cause")
	assert.Equal(t, root, UnwrapRootErr(wfe))
	assert.Equal(t, wfe, WrapIfNeeded(errno.ErrWorkflowOperationFail, wfe))

	warn := NewWarn(errno.ErrNodeOutputParseFail)
	assert.Equal(t, LevelWarn, warn.Level())

	w2 := WrapWarn(errno.ErrNodeOutputParseFail, root)
	assert.Equal(t, LevelWarn, w2.Level())
	mockey.PatchConvey("DebugURL with mocked base config", t, func() {
		bc := &base.BaseConfig{}
		mockey.Mock(config.Base).Return(bc).Build()
		mockey.Mock((*base.BaseConfig).GetServerHost).Return("https://example.com", nil).Build()
		w2 = w2.AppendDebug(1, 2, 3)
		assert.Contains(t, w2.DebugURL(), "https://example.com/work_flow?")
	})

	assert.Equal(t, LevelCancel, CancelErr.Level())
	assert.Equal(t, LevelError, NodeTimeoutErr.Level())
	assert.Equal(t, LevelError, WorkflowTimeoutErr.Level())

	gt := GlobalUser
	fi := &FieldInfo{Source: FieldSource{Ref: &Reference{VariableType: &gt}}}
	assert.True(t, fi.IsRefGlobalVariable())
	pt := ParentIntermediate
	fi2 := &FieldInfo{Source: FieldSource{Ref: &Reference{VariableType: &pt}}}
	assert.False(t, fi2.IsRefGlobalVariable())

	orig := &Variable{Name: "x", Type: VariableTypeString}
	parsed, err := ParseVariable(orig)
	require.NoError(t, err)
	assert.Equal(t, orig, parsed)

	parsed, err = ParseVariable(map[string]any{"name": "y", "type": "integer"})
	require.NoError(t, err)
	assert.Equal(t, "y", parsed.Name)
	assert.Equal(t, VariableTypeInteger, parsed.Type)

	_, err = ParseVariable(123)
	assert.Error(t, err)
}

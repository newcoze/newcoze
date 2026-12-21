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

package convert

import (
	"testing"

	einoCompose "github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestCanvasVariableToTypeInfo(t *testing.T) {
	t.Run("primitive types and assist types", func(t *testing.T) {
		tests := []struct {
			name     string
			v        *vo.Variable
			expected *vo.TypeInfo
		}{
			{
				name:     "string",
				v:        &vo.Variable{Name: "s", Type: vo.VariableTypeString, Required: true, Description: "desc"},
				expected: &vo.TypeInfo{Type: vo.DataTypeString, Required: true, Desc: "desc"},
			},
			{
				name:     "time",
				v:        &vo.Variable{Name: "t", Type: vo.VariableTypeString, AssistType: vo.AssistTypeTime},
				expected: &vo.TypeInfo{Type: vo.DataTypeTime},
			},
			{
				name:     "integer",
				v:        &vo.Variable{Name: "i", Type: vo.VariableTypeInteger},
				expected: &vo.TypeInfo{Type: vo.DataTypeInteger},
			},
			{
				name:     "float",
				v:        &vo.Variable{Name: "f", Type: vo.VariableTypeFloat},
				expected: &vo.TypeInfo{Type: vo.DataTypeNumber},
			},
			{
				name:     "boolean",
				v:        &vo.Variable{Name: "b", Type: vo.VariableTypeBoolean},
				expected: &vo.TypeInfo{Type: vo.DataTypeBoolean},
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := CanvasVariableToTypeInfo(tc.v)
				require.NoError(t, err)
				assert.Equal(t, tc.expected, got)
			})
		}
	})

	t.Run("all file assist types", func(t *testing.T) {
		cases := map[vo.AssistType]vo.FileSubType{
			vo.AssistTypeImage:   vo.FileTypeImage,
			vo.AssistTypeAudio:   vo.FileTypeAudio,
			vo.AssistTypeVideo:   vo.FileTypeVideo,
			vo.AssistTypeDefault: vo.FileTypeDefault,
			vo.AssistTypeDoc:     vo.FileTypeDocument,
			vo.AssistTypeExcel:   vo.FileTypeExcel,
			vo.AssistTypeCode:    vo.FileTypeCode,
			vo.AssistTypePPT:     vo.FileTypePPT,
			vo.AssistTypeTXT:     vo.FileTypeTxt,
			vo.AssistTypeSvg:     vo.FileTypeSVG,
			vo.AssistTypeVoice:   vo.FileTypeVoice,
			vo.AssistTypeZip:     vo.FileTypeZip,
		}
		for assist, want := range cases {
			got, err := CanvasVariableToTypeInfo(&vo.Variable{
				Name:       "f",
				Type:       vo.VariableTypeString,
				AssistType: assist,
			})
			require.NoError(t, err)
			assert.Equal(t, vo.DataTypeFile, got.Type)
			require.NotNil(t, got.FileType)
			assert.Equal(t, want, *got.FileType)
		}
	})

	t.Run("object and list", func(t *testing.T) {
		objVar := &vo.Variable{
			Name: "obj",
			Type: vo.VariableTypeObject,
			Schema: []any{
				map[string]any{"name": "k1", "type": "string", "required": true},
				map[string]any{"name": "k2", "type": "integer"},
			},
		}
		got, err := CanvasVariableToTypeInfo(objVar)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeObject, got.Type)
		assert.Equal(t, vo.DataTypeString, got.Properties["k1"].Type)
		assert.True(t, got.Properties["k1"].Required)
		assert.Equal(t, vo.DataTypeInteger, got.Properties["k2"].Type)

		listVar := &vo.Variable{
			Name:   "arr",
			Type:   vo.VariableTypeList,
			Schema: map[string]any{"type": "float"},
		}
		gotList, err := CanvasVariableToTypeInfo(listVar)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeArray, gotList.Type)
		require.NotNil(t, gotList.ElemTypeInfo)
		assert.Equal(t, vo.DataTypeNumber, gotList.ElemTypeInfo.Type)
	})

	t.Run("error cases", func(t *testing.T) {
		_, err := CanvasVariableToTypeInfo(&vo.Variable{Name: "x", Type: "unknown"})
		assert.Error(t, err)

		_, err = CanvasVariableToTypeInfo(&vo.Variable{Name: "x", Type: vo.VariableTypeList, Schema: "bad"})
		assert.Error(t, err)

		_, err = CanvasVariableToTypeInfo(&vo.Variable{Name: "x", Type: vo.VariableTypeObject, Schema: []any{"bad"}})
		assert.Error(t, err)
	})
}

func TestCanvasBlockInputToTypeInfo(t *testing.T) {
	t.Run("nil block input", func(t *testing.T) {
		got, err := CanvasBlockInputToTypeInfo(nil)
		require.NoError(t, err)
		assert.Equal(t, &vo.TypeInfo{}, got)
	})

	t.Run("object schema variants", func(t *testing.T) {
		// []any with ref
		bRef := &vo.BlockInput{
			Type: vo.VariableTypeObject,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
			},
			Schema: []any{
				map[string]any{"name": "a", "type": "string"},
			},
		}
		got, err := CanvasBlockInputToTypeInfo(bRef)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeString, got.Properties["a"].Type)

		// map[string]any with nested "schema"
		bNested := &vo.BlockInput{
			Type: vo.VariableTypeObject,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
			},
			Schema: map[string]any{
				"schema": []any{
					map[string]any{"name": "n", "type": "integer"},
				},
			},
		}
		gotNested, err := CanvasBlockInputToTypeInfo(bNested)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeInteger, gotNested.Properties["n"].Type)

		// map[string]any with property map missing name
		bMapProps := &vo.BlockInput{
			Type: vo.VariableTypeObject,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
			},
			Schema: map[string]any{
				"age": map[string]any{"type": "integer"},
			},
		}
		gotMap, err := CanvasBlockInputToTypeInfo(bMapProps)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeInteger, gotMap.Properties["age"].Type)

		// ObjectRef
		bObjRef := &vo.BlockInput{
			Type: vo.VariableTypeObject,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeObjectRef,
			},
			Schema: []any{
				map[string]any{
					"name": "sub",
					"input": map[string]any{
						"type": "boolean",
					},
				},
			},
		}
		gotObjRef, err := CanvasBlockInputToTypeInfo(bObjRef)
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeBoolean, gotObjRef.Properties["sub"].Type)
	})

	t.Run("primitive list and errors", func(t *testing.T) {
		got, err := CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeString, AssistType: vo.AssistTypeTime})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeTime, got.Type)

		got, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeString, AssistType: vo.AssistTypeImage})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeFile, got.Type)
		assert.Equal(t, vo.FileTypeImage, *got.FileType)

		got, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeInteger})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeInteger, got.Type)

		got, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeFloat})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeNumber, got.Type)

		got, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeBoolean})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeBoolean, got.Type)

		got, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{
			Type:   vo.VariableTypeList,
			Schema: map[string]any{"type": "string"},
		})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeArray, got.Type)
		assert.Equal(t, vo.DataTypeString, got.ElemTypeInfo.Type)

		_, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: vo.VariableTypeObject, Schema: 123})
		assert.Error(t, err)

		_, err = CanvasBlockInputToTypeInfo(&vo.BlockInput{Type: "bogus"})
		assert.Error(t, err)
	})
}

func TestCanvasBlockInputToFieldInfo(t *testing.T) {
	t.Run("literal types", func(t *testing.T) {
		cases := []struct {
			name    string
			input   *vo.BlockInput
			wantVal any
			wantErr bool
		}{
			{
				name:    "object json string",
				input:   &vo.BlockInput{Type: vo.VariableTypeObject, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: `{"a":1}`}},
				wantVal: map[string]any{"a": int64(1)},
			},
			{
				name:    "list json string",
				input:   &vo.BlockInput{Type: vo.VariableTypeList, Schema: map[string]any{"type": "string"}, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: `["a","b"]`}},
				wantVal: []any{"a", "b"},
			},
			{
				name:    "list []string",
				input:   &vo.BlockInput{Type: vo.VariableTypeList, Schema: map[string]any{"type": "string"}, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: []string{"x"}}},
				wantVal: []string{"x"},
			},
			{
				name:    "list []any with file names",
				input:   &vo.BlockInput{Type: vo.VariableTypeList, Schema: map[string]any{"type": "string", "assistType": float64(vo.AssistTypeImage)}, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: []any{"http://x"}, RawMeta: map[string]any{"fileName": []any{"a.png"}}}},
				wantVal: []any{"http://x"},
			},
			{
				name:    "integer string",
				input:   &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "42"}},
				wantVal: int64(42),
			},
			{
				name:    "integer float64",
				input:   &vo.BlockInput{Type: vo.VariableTypeInteger, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: float64(7)}},
				wantVal: int64(7),
			},
			{
				name:    "float string",
				input:   &vo.BlockInput{Type: vo.VariableTypeFloat, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "3.14"}},
				wantVal: float64(3.14),
			},
			{
				name:    "float int64",
				input:   &vo.BlockInput{Type: vo.VariableTypeFloat, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(5)}},
				wantVal: float64(5),
			},
			{
				name:    "bool string",
				input:   &vo.BlockInput{Type: vo.VariableTypeBoolean, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "true"}},
				wantVal: true,
			},
			{
				name:    "file string with raw meta",
				input:   &vo.BlockInput{Type: vo.VariableTypeString, AssistType: vo.AssistTypeDoc, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: "http://doc", RawMeta: map[string]any{"fileName": "a.pdf"}}},
				wantVal: "http://doc",
			},
			{
				name:    "nil value error",
				input:   &vo.BlockInput{Type: vo.VariableTypeString},
				wantErr: true,
			},
			{
				name:    "nil literal content error",
				input:   &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral}},
				wantErr: true,
			},
			{
				name:    "unsupported value type error",
				input:   &vo.BlockInput{Type: vo.VariableTypeString, Value: &vo.BlockInputValue{Type: "unknown"}},
				wantErr: true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := CanvasBlockInputToFieldInfo(tc.input, einoCompose.FieldPath{"p"}, nil)
				if tc.wantErr {
					assert.Error(t, err)
					return
				}
				require.NoError(t, err)
				require.Len(t, got, 1)
				assert.Equal(t, tc.wantVal, got[0].Source.Val)
			})
		}
	})

	t.Run("object ref and ref sources", func(t *testing.T) {
		objRef := &vo.BlockInput{
			Type: vo.VariableTypeObject,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeObjectRef,
			},
			Schema: []any{
				map[string]any{
					"name": "child",
					"input": map[string]any{
						"type": "string",
						"value": map[string]any{
							"type":    "literal",
							"content": "hello",
						},
					},
				},
			},
		}
		got, err := CanvasBlockInputToFieldInfo(objRef, einoCompose.FieldPath{"root"}, nil)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, einoCompose.FieldPath{"root", "child"}, got[0].Path)
		assert.Equal(t, "hello", got[0].Source.Val)

		// Unbound empty blockID ref returns nil, nil
		emptyRef := &vo.BlockInput{
			Type: vo.VariableTypeString,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
				Content: &vo.BlockInputReference{
					Source:  vo.RefSourceTypeBlockOutput,
					BlockID: "",
				},
			},
		}
		gotEmpty, err := CanvasBlockInputToFieldInfo(emptyRef, einoCompose.FieldPath{"out"}, nil)
		require.NoError(t, err)
		assert.Nil(t, gotEmpty)

		// Parent intermediate ref inside loop
		parent := &vo.Node{
			ID: "loop_1",
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					Loop: &vo.Loop{
						VariableParameters: []*vo.Param{
							{Name: "acc"},
						},
					},
				},
			},
		}
		loopRef := &vo.BlockInput{
			Type: vo.VariableTypeString,
			Value: &vo.BlockInputValue{
				Type: vo.BlockInputValueTypeRef,
				Content: map[string]any{
					"source":  string(vo.RefSourceTypeBlockOutput),
					"blockID": "loop_1",
					"name":    "acc",
				},
			},
		}
		gotLoop, err := CanvasBlockInputToFieldInfo(loopRef, einoCompose.FieldPath{"v"}, parent)
		require.NoError(t, err)
		require.Len(t, gotLoop, 1)
		assert.Equal(t, vo.NodeKey(""), gotLoop[0].Source.Ref.FromNodeKey)
		require.NotNil(t, gotLoop[0].Source.Ref.VariableType)
		assert.Equal(t, vo.ParentIntermediate, *gotLoop[0].Source.Ref.VariableType)
	})
}

func TestCanvasBlockInputRefToFieldSourceAndSchemaSetters(t *testing.T) {
	t.Run("ref sources", func(t *testing.T) {
		fs, err := CanvasBlockInputRefToFieldSource(&vo.BlockInputReference{
			Source:  vo.RefSourceTypeBlockOutput,
			BlockID: "n1",
			Name:    "a.b",
		})
		require.NoError(t, err)
		assert.Equal(t, vo.NodeKey("n1"), fs.Ref.FromNodeKey)
		assert.Equal(t, einoCompose.FieldPath{"a", "b"}, fs.Ref.FromPath)

		for src, wantType := range map[vo.RefSourceType]vo.GlobalVarType{
			vo.RefSourceTypeGlobalApp:    vo.GlobalAPP,
			vo.RefSourceTypeGlobalSystem: vo.GlobalSystem,
			vo.RefSourceTypeGlobalUser:   vo.GlobalUser,
		} {
			fs, err := CanvasBlockInputRefToFieldSource(&vo.BlockInputReference{
				Source: src,
				Path:   []string{"g1"},
			})
			require.NoError(t, err)
			assert.Equal(t, wantType, *fs.Ref.VariableType)
			assert.Equal(t, einoCompose.FieldPath{"g1"}, fs.Ref.FromPath)
		}

		_, err = CanvasBlockInputRefToFieldSource(&vo.BlockInputReference{Source: vo.RefSourceTypeBlockOutput})
		assert.Error(t, err)

		_, err = CanvasBlockInputRefToFieldSource(&vo.BlockInputReference{Source: vo.RefSourceTypeGlobalApp})
		assert.Error(t, err)

		_, err = CanvasBlockInputRefToFieldSource(&vo.BlockInputReference{Source: "bad"})
		assert.Error(t, err)
	})

	t.Run("SetInputs SetOutputTypes SetOutputs", func(t *testing.T) {
		n := &vo.Node{
			Data: &vo.Data{
				Inputs: &vo.Inputs{
					InputParameters: []*vo.Param{
						{
							Name: "in1",
							Input: &vo.BlockInput{
								Type: vo.VariableTypeString,
								Value: &vo.BlockInputValue{
									Type:    vo.BlockInputValueTypeLiteral,
									Content: "val",
								},
							},
						},
					},
				},
				Outputs: []any{
					&vo.Variable{Name: "out1", Type: vo.VariableTypeString},
					&vo.Variable{Name: "errorBody", Type: vo.VariableTypeString, ReadOnly: true},
				},
			},
		}
		ns := &schema.NodeSchema{}
		require.NoError(t, SetInputsForNodeSchema(n, ns))
		assert.Equal(t, vo.DataTypeString, ns.InputTypes["in1"].Type)
		assert.Len(t, ns.InputSources, 1)

		require.NoError(t, SetOutputTypesForNodeSchema(n, ns))
		assert.Equal(t, vo.DataTypeString, ns.OutputTypes["out1"].Type)
		assert.NotContains(t, ns.OutputTypes, "errorBody")

		nOut := &vo.Node{
			Data: &vo.Data{
				Outputs: []any{
					&vo.Param{
						Name: "p1",
						Input: &vo.BlockInput{
							Type:  vo.VariableTypeInteger,
							Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeLiteral, Content: int64(9)},
						},
					},
				},
			},
		}
		ns2 := &schema.NodeSchema{}
		require.NoError(t, SetOutputsForNodeSchema(nOut, ns2))
		assert.Equal(t, vo.DataTypeInteger, ns2.OutputTypes["p1"].Type)
		assert.Len(t, ns2.OutputSources, 1)
	})

	t.Run("NamedTypeInfo conversions", func(t *testing.T) {
		gotNil, err := BlockInputToNamedTypeInfo("x", nil)
		require.NoError(t, err)
		assert.Equal(t, "x", gotNil.Name)

		gotObj, err := BlockInputToNamedTypeInfo("o", &vo.BlockInput{
			Type:  vo.VariableTypeObject,
			Value: &vo.BlockInputValue{Type: vo.BlockInputValueTypeObjectRef},
			Schema: []any{
				map[string]any{"name": "k", "input": map[string]any{"type": "string", "assistType": float64(vo.AssistTypeTime)}},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeObject, gotObj.Type)
		require.Len(t, gotObj.Properties, 1)
		assert.Equal(t, vo.DataTypeTime, gotObj.Properties[0].Type)

		gotArr, err := VariableToNamedTypeInfo(&vo.Variable{
			Name:        "arr",
			Type:        vo.VariableTypeList,
			Required:    true,
			Description: "items",
			Schema:      map[string]any{"name": "item", "type": "string", "assistType": float64(vo.AssistTypeZip)},
		})
		require.NoError(t, err)
		assert.Equal(t, vo.DataTypeArray, gotArr.Type)
		assert.True(t, gotArr.Required)
		assert.Equal(t, vo.DataTypeFile, gotArr.ElemTypeInfo.Type)
		assert.Equal(t, vo.FileTypeZip, *gotArr.ElemTypeInfo.FileType)

		_, err = ParseParam(123)
		assert.Error(t, err)
	})
}

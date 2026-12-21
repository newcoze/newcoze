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

package nodes

import (
	"context"
	"reflect"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestParseTemplateAndRender(t *testing.T) {
	ctx := context.Background()

	t.Run("ParseTemplate handles nested paths array indexes and malformed", func(t *testing.T) {
		parts := ParseTemplate("hi {{user.name}} item={{arr[0][1]}} bad={{a[x]}} end")
		require.Len(t, parts, 7)
		assert.False(t, parts[0].IsVariable)
		assert.Equal(t, "hi ", parts[0].Value)
		assert.True(t, parts[1].IsVariable)
		assert.Equal(t, "user", parts[1].Root)
		assert.Equal(t, []string{"name"}, parts[1].SubPathsBeforeSlice)
		assert.Equal(t, []any{"user", "name"}, parts[1].JsonPath)
		assert.Equal(t, []any{"arr", 0, 1}, parts[3].JsonPath)
		assert.False(t, parts[5].IsVariable)
	})

	t.Run("Render with custom renderer nil renderer reserved key skipped and invalid", func(t *testing.T) {
		sources := map[string]*schema.SourceInfo{
			"name":    {FieldType: schema.FieldNotStream},
			"skipped": {FieldType: schema.FieldSkipped},
			"arr":     {FieldType: schema.FieldNotStream},
			"nilVal":  {FieldType: schema.FieldNotStream},
		}
		out, err := Render(ctx, "{{name}}|{{skipped}}|{{missing}}|{{arr}}|{{nilVal}}|{{res}}", map[string]any{
			"name":    "alice",
			"skipped": "no",
			"arr":     []any{"a", "b"},
			"nilVal":  nil,
			"res":     true,
		}, sources,
			WithCustomRender(reflect.TypeOf([]any{}), func(any) (string, error) { return "ARR", nil }),
			WithNilRender(func() (string, error) { return "NULL", nil }),
			WithReservedKey("res"),
		)
		require.NoError(t, err)
		assert.Equal(t, "alice||{{missing}}|ARR|NULL|true", out)
	})

	t.Run("Render array errors", func(t *testing.T) {
		_, err := Render(ctx, "{{arr[5]}}", map[string]any{"arr": []any{"a"}}, nil)
		assert.Error(t, err)

		_, err = Render(ctx, "{{arr[0]}}", map[string]any{"arr": nil}, nil)
		assert.Error(t, err)
	})

	t.Run("TemplatePart Skipped and TypeInfo", func(t *testing.T) {
		tp := ParseTemplate("{{a.b}}")[0]
		skipped, invalid := tp.Skipped(nil)
		assert.False(t, skipped)
		assert.False(t, invalid)

		deepSources := map[string]*schema.SourceInfo{
			"a": {
				IsIntermediate: true,
				SubSources: map[string]*schema.SourceInfo{
					"b": {FieldType: schema.FieldSkipped},
				},
			},
		}
		skipped, invalid = tp.Skipped(deepSources)
		assert.True(t, skipped)
		assert.False(t, invalid)

		types := map[string]*vo.TypeInfo{
			"a": {
				Type: vo.DataTypeObject,
				Properties: map[string]*vo.TypeInfo{
					"b": {Type: vo.DataTypeString},
				},
			},
		}
		assert.Equal(t, vo.DataTypeString, tp.TypeInfo(types).Type)
		assert.Nil(t, ParseTemplate("{{a.missing}}")[0].TypeInfo(types))
	})
}

func TestConvertInputs_Comprehensive(t *testing.T) {
	ctx := context.Background()

	t.Run("converts all types and collects file fields", func(t *testing.T) {
		files := map[string]*workflowModel.FileInfo{}
		tInfo := map[string]*vo.TypeInfo{
			"s":    {Type: vo.DataTypeString},
			"i":    {Type: vo.DataTypeInteger},
			"f":    {Type: vo.DataTypeNumber},
			"b":    {Type: vo.DataTypeBoolean},
			"file": {Type: vo.DataTypeFile},
			"obj": {
				Type: vo.DataTypeObject,
				Properties: map[string]*vo.TypeInfo{
					"k": {Type: vo.DataTypeInteger},
				},
			},
			"arr": {
				Type:         vo.DataTypeArray,
				ElemTypeInfo: &vo.TypeInfo{Type: vo.DataTypeInteger},
			},
		}
		in := map[string]any{
			"s":     int64(10),
			"i":     "20",
			"f":     "3.5",
			"b":     "true",
			"file":  "https://example.com/a.pdf?x-wf-file_name=a.pdf&sig=1",
			"obj":   `{"k":"9"}`,
			"arr":   `["1","bad",3]`,
			"extra": "keep",
		}
		out, warns, err := ConvertInputs(ctx, in, tInfo, WithCollectFileFields(files))
		require.NoError(t, err)
		assert.Equal(t, "10", out["s"])
		assert.Equal(t, int64(20), out["i"])
		assert.Equal(t, 3.5, out["f"])
		assert.Equal(t, true, out["b"])
		assert.Equal(t, "https://example.com/a.pdf?sig=1", out["file"])
		assert.Equal(t, map[string]any{"k": int64(9)}, out["obj"])
		assert.Equal(t, []any{int64(1), int64(3)}, out["arr"])
		assert.Equal(t, "keep", out["extra"])
		require.NotNil(t, warns)
		assert.Contains(t, warns.Error(), "arr.1")
		require.Contains(t, files, "https://example.com/a.pdf?sig=1")
		assert.Equal(t, "a.pdf", files["https://example.com/a.pdf?sig=1"].FileName)
	})

	t.Run("fail fast skip unknown and required check", func(t *testing.T) {
		tInfo := map[string]*vo.TypeInfo{
			"req": {Type: vo.DataTypeInteger, Required: true},
		}
		_, _, err := ConvertInputs(ctx, map[string]any{}, tInfo)
		assert.Error(t, err)

		out, _, err := ConvertInputs(ctx, map[string]any{"unknown": 1}, tInfo, SkipUnknownFields(), SkipRequireCheck())
		require.NoError(t, err)
		assert.NotContains(t, out, "unknown")

		_, _, err = ConvertInputs(ctx, map[string]any{"req": "not-int"}, tInfo, FailFast())
		assert.Error(t, err)
	})

	t.Run("file without trimming query name and warnings merge", func(t *testing.T) {
		url := "https://example.com/a.pdf?x-wf-file_name=a.pdf"
		out, warns, err := Convert(ctx, url, "f", &vo.TypeInfo{Type: vo.DataTypeFile}, WithNotNeedTrimQueryFileName(true))
		require.NoError(t, err)
		assert.Nil(t, warns)
		assert.Equal(t, url, out)

		var w1 ConversionWarnings
		assert.Equal(t, "", w1.Error())
		merged := w1.Merge(ConversionWarnings{{Path: "p", Type: vo.DataTypeInteger}})
		assert.Equal(t, "field p is not integer", merged.Error())
	})
}

func TestUtilsCallbacksOptionsIntermediateAndStream(t *testing.T) {
	ctx := context.Background()

	t.Run("TakeMapValue SetMapValue TemplateRender", func(t *testing.T) {
		m := map[string]any{}
		SetMapValue(m, compose.FieldPath{"a", "b"}, 42)
		v, ok := TakeMapValue(m, compose.FieldPath{"a", "b"})
		assert.True(t, ok)
		assert.Equal(t, 42, v)
		_, ok = TakeMapValue(nil, compose.FieldPath{"a"})
		assert.False(t, ok)
		_, ok = TakeMapValue(m, compose.FieldPath{"a", "missing"})
		assert.False(t, ok)

		rendered, err := TemplateRender("hi {{name}}", map[string]any{"name": "go"})
		require.NoError(t, err)
		assert.Equal(t, "hi go", rendered)
	})

	t.Run("ConcatTwoMaps and ConvertMessageToString", func(t *testing.T) {
		merged, err := ConcatTwoMaps(
			map[string]any{"s": "hel", "m": map[string]any{"a": "1"}},
			map[string]any{"s": "lo" + KeyIsFinished, "m": map[string]any{"a": "2"}, "skip": KeyIsFinished},
		)
		require.NoError(t, err)
		assert.Equal(t, "hello", merged["s"])
		assert.Equal(t, map[string]any{"a": "12"}, merged["m"])
		assert.NotContains(t, merged, "skip")

		txt, err := ConvertMessageToString(ctx, &crossmessage.WfMessage{Text: ptr.Of("hello")})
		require.NoError(t, err)
		assert.Equal(t, "hello", txt)

		multi, err := ConvertMessageToString(ctx, &crossmessage.WfMessage{
			MultiContent: []*crossmessage.Content{
				{Text: ptr.Of("see")},
				{Uri: ptr.Of("u1"), Url: ptr.Of("https://x")},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, "see,https://x", multi)

		_, err = ConvertMessageToString(ctx, &crossmessage.WfMessage{})
		assert.Error(t, err)
	})

	t.Run("ConcatStructuredCallbackOutputs", func(t *testing.T) {
		res, err := ConcatStructuredCallbackOutputs(nil)
		require.NoError(t, err)
		assert.Nil(t, res)

		single := &StructuredCallbackOutput{Output: map[string]any{"a": "1"}}
		res, err = ConcatStructuredCallbackOutputs([]*StructuredCallbackOutput{single})
		require.NoError(t, err)
		assert.Equal(t, single, res)

		res, err = ConcatStructuredCallbackOutputs([]*StructuredCallbackOutput{
			{Output: map[string]any{"a": "he"}, RawOutput: ptr.Of("r1"), Answer: ptr.Of("A"), OutputStr: ptr.Of("o1"), Input: map[string]any{"i": "1"}, Extra: map[string]any{"e": "1"}},
			{Output: map[string]any{"a": "llo"}, RawOutput: ptr.Of("r2"), Answer: ptr.Of("B"), OutputStr: ptr.Of("o2"), Input: map[string]any{"i": "2"}, Extra: map[string]any{"e": "2"}},
		})
		require.NoError(t, err)
		assert.Equal(t, "hello", res.Output["a"])
		assert.Equal(t, "r1r2", *res.RawOutput)
		assert.Equal(t, "AB", *res.Answer)
		assert.Equal(t, "o1o2", *res.OutputStr)
		assert.Equal(t, "12", res.Input["i"])
		assert.Equal(t, "12", res.Extra["e"])

		// Empty RawOutput list leaves RawOutput nil
		resNoRaw, err := ConcatStructuredCallbackOutputs([]*StructuredCallbackOutput{
			{Output: map[string]any{"a": "1"}},
			{Output: map[string]any{"b": "2"}},
		})
		require.NoError(t, err)
		assert.Nil(t, resNoRaw.RawOutput)
	})

	t.Run("ConcatStructuredCallbackInputs empty single and multiple", func(t *testing.T) {
		res, err := ConcatStructuredCallbackInputs(nil)
		require.NoError(t, err)
		assert.Nil(t, res)

		single := &StructuredCallbackInput{Input: map[string]any{"k": "v"}}
		res, err = ConcatStructuredCallbackInputs([]*StructuredCallbackInput{single})
		require.NoError(t, err)
		assert.Equal(t, single, res)

		merged, err := ConcatStructuredCallbackInputs([]*StructuredCallbackInput{
			{Input: map[string]any{"s": "he"}, Extra: map[string]any{"e": "1"}},
			{Input: map[string]any{"s": "llo"}, Extra: map[string]any{"e": "2"}},
		})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"s": "hello"}, merged.Input)
		assert.Equal(t, map[string]any{"e": "12"}, merged.Extra)
	})

	t.Run("NodeOptions and NestedWorkflowState", func(t *testing.T) {
		type customOpt struct{ v int }
		opts := GetCommonOptions(nil,
			WithOptsForNested(compose.WithCheckPointID("cp1")),
			WithResumeIndex(2, nil),
			WithOptsForIndexed(2, compose.WithCheckPointID("cp2")),
		)
		assert.Len(t, opts.GetOptsForNested(), 1)
		assert.Contains(t, opts.GetResumeIndexes(), 2)
		assert.True(t, opts.HasIndexedOpts())
		assert.True(t, opts.HasOptsForIndex(2))
		assert.False(t, opts.HasOptsForIndex(9))
		assert.Len(t, opts.GetOptsForIndexed(2), 1)

		co := GetImplSpecificOptions[customOpt](nil, WrapImplSpecificOptFn(func(o *customOpt) { o.v = 7 }))
		assert.Equal(t, 7, co.v)

		st := &NestedWorkflowState{Index2Done: map[int]bool{0: true}}
		assert.Contains(t, st.String(), `"0": true`)
	})

	t.Run("ParentIntermediateStore", func(t *testing.T) {
		store := &ParentIntermediateStore{}
		store.Init(ctx)
		var v any
		iCtx := InitIntermediateVars(ctx, map[string]*any{"x": &v}, map[string]*vo.TypeInfo{"x": {Type: vo.DataTypeString}})
		got, err := store.Get(iCtx, compose.FieldPath{"x"})
		require.NoError(t, err)
		assert.Equal(t, "", got)

		require.NoError(t, store.Set(iCtx, compose.FieldPath{"x"}, "hi"))
		got, err = store.Get(iCtx, compose.FieldPath{"x"})
		require.NoError(t, err)
		assert.Equal(t, "hi", got)

		require.NoError(t, store.Set(iCtx, compose.FieldPath{"x"}, nil))
		assert.Equal(t, "", v)

		_, err = store.Get(iCtx, compose.FieldPath{"a", "b"})
		assert.Error(t, err)
		_, err = store.Get(iCtx, compose.FieldPath{"missing"})
		assert.Error(t, err)
	})

	t.Run("ResolveStreamSources and TrimKeyFinishedMarker", func(t *testing.T) {
		assert.Equal(t, "abc", TrimKeyFinishedMarker("abc"+KeyIsFinished))

		sources := map[string]*schema.SourceInfo{
			"static":  {FieldType: schema.FieldNotStream},
			"skipped": {FromNodeKey: "n_skip", FromPath: compose.FieldPath{"x"}},
			"maybe":   {FromNodeKey: "n_ok", FromPath: compose.FieldPath{"g"}, FieldType: schema.FieldMaybeStream},
			"nested": {
				IsIntermediate: true,
				SubSources: map[string]*schema.SourceInfo{
					"child": {FromNodeKey: "n_skip", FromPath: compose.FieldPath{"y"}},
				},
			},
		}
		resolved, err := ResolveStreamSources(ctx, sources, &fakeDynContainer{typ: schema.FieldIsStream}, &fakeExecStatus{executed: map[vo.NodeKey]bool{"n_ok": true}})
		require.NoError(t, err)
		assert.Equal(t, schema.FieldNotStream, resolved["static"].FieldType)
		assert.Equal(t, schema.FieldSkipped, resolved["skipped"].FieldType)
		assert.Equal(t, schema.FieldIsStream, resolved["maybe"].FieldType)
		assert.Equal(t, schema.FieldSkipped, resolved["nested"].SubSources["child"].FieldType)

		st, err := IsStreamingField(&schema.NodeSchema{}, compose.FieldPath{"x"}, &schema.WorkflowSchema{})
		require.NoError(t, err)
		assert.Equal(t, schema.FieldNotStream, st)
	})
}

type fakeDynContainer struct{ typ schema.FieldStreamType }

func (f *fakeDynContainer) GetDynamicStreamType(vo.NodeKey, string) (schema.FieldStreamType, error) {
	return f.typ, nil
}
func (f *fakeDynContainer) GetAllDynamicStreamTypes(vo.NodeKey) (map[string]schema.FieldStreamType, error) {
	return nil, nil
}
func (f *fakeDynContainer) GetSourceForPath(vo.NodeKey, compose.FieldPath) *schema.SourceInfo {
	return nil
}
func (f *fakeDynContainer) GetFullSources(vo.NodeKey) map[string]*schema.SourceInfo { return nil }

type fakeExecStatus struct{ executed map[vo.NodeKey]bool }

func (f *fakeExecStatus) NodeExecuted(key vo.NodeKey) bool { return f.executed[key] }

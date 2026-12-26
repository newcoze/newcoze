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

package service

import (
	"context"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	s, err := sonic.MarshalString(v)
	require.NoError(t, err)
	return s
}

func dpParam(content any) map[string]any {
	return map[string]any{
		"name": "datasetList",
		"input": map[string]any{
			"value": map[string]any{"content": content},
		},
	}
}

func TestRewriteLockedCanvasPreservesCustomFieldsAndConvertsStrings(t *testing.T) {
	canvas := mustJSON(t, map[string]any{
		"nodes": []any{map[string]any{
			"id": "n1",
			"data": map[string]any{
				"inputs": map[string]any{
					"datasetParam": []any{
						dpParam([]any{"1001", map[string]any{"id": "1002", "version": "latest"}}),
						map[string]any{"name": "topK", "input": map[string]any{"value": map[string]any{"content": 3}}},
					},
					"customExtra": map[string]any{"keep": true},
				},
			},
			"blocks": []any{map[string]any{
				"id": "sub1",
				"data": map[string]any{"inputs": map[string]any{
					"fcParam": map[string]any{"knowledgeFCParam": map[string]any{"knowledgeList": []any{"1003"}}},
				}},
			}},
		}},
		"edges":    []any{map[string]any{"id": "e1"}},
		"viewport": map[string]any{"zoom": 1},
	})
	out, err := rewriteLockedCanvas(canvas, map[int64]string{1001: "v1.0.1", 1002: "v1.0.2", 1003: "v1.0.3"})
	require.NoError(t, err)

	var root map[string]any
	require.NoError(t, sonic.UnmarshalString(out, &root))
	assert.Contains(t, root, "viewport")
	nodes := root["nodes"].([]any)
	n0 := nodes[0].(map[string]any)
	inputs := n0["data"].(map[string]any)["inputs"].(map[string]any)
	assert.Equal(t, map[string]any{"keep": true}, inputs["customExtra"])
	dp := inputs["datasetParam"].([]any)
	content := dp[0].(map[string]any)["input"].(map[string]any)["value"].(map[string]any)["content"].([]any)
	assert.Equal(t, map[string]any{"id": "1001", "version": "v1.0.1"}, content[0])
	assert.Equal(t, map[string]any{"id": "1002", "version": "v1.0.2"}, content[1])
	assert.Equal(t, float64(3), dp[1].(map[string]any)["input"].(map[string]any)["value"].(map[string]any)["content"])
	blocks := n0["blocks"].([]any)
	fc := blocks[0].(map[string]any)["data"].(map[string]any)["inputs"].(map[string]any)["fcParam"].(map[string]any)
	kl := fc["knowledgeFCParam"].(map[string]any)["knowledgeList"].([]any)
	assert.Equal(t, map[string]any{"id": "1003", "version": "v1.0.3"}, kl[0])
}

func TestRewriteLockedCanvasRejectsImpreciseFloatID(t *testing.T) {
	canvas := mustJSON(t, map[string]any{
		"nodes": []any{map[string]any{
			"id":   "n1",
			"data": map[string]any{"inputs": map[string]any{"datasetParam": []any{dpParam([]any{map[string]any{"id": 1 << 53, "version": "latest"}})}}},
		}},
	})
	_, err := rewriteLockedCanvas(canvas, map[int64]string{1: "v1.0.0"})
	require.Error(t, err)
	var se errorx.StatusError
	require.ErrorAs(t, err, &se)
	assert.EqualValues(t, errno.ErrKnowledgeInvalidSelectorCode, se.Code())
}

func TestLockKnowledgeRefsSelectorRules(t *testing.T) {
	ctx := context.Background()

	runWith := func(t *testing.T, content string, lk *entity.KnowledgeReleaseLookup) (string, []*entity.KnowledgeVersionDependency, error) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		repoMock := mockWorkflow.NewMockRepository(ctrl)
		repoMock.EXPECT().QueryKnowledgeForLock(gomock.Any(), int64(77), int64(1001), gomock.Any()).Return(lk, nil).AnyTimes()
		svc := &impl{repo: repoMock}
		var items []any
		require.NoError(t, sonic.UnmarshalString(content, &items))
		canvas := mustJSON(t, map[string]any{
			"nodes": []any{map[string]any{
				"id":   "n1",
				"type": "6",
				"data": map[string]any{"inputs": map[string]any{"datasetParam": []any{dpParam(items)}}},
			}},
		})
		return svc.lockKnowledgeRefs(ctx, 77, canvas)
	}

	t.Run("draft selector rejected 105000045", func(t *testing.T) {
		_, _, err := runWith(t, `[{"id":"1001","version":"draft"}]`, &entity.KnowledgeReleaseLookup{})
		require.Error(t, err)
		var se errorx.StatusError
		require.ErrorAs(t, err, &se)
		assert.EqualValues(t, errno.ErrKnowledgeInvalidSelectorCode, se.Code())
	})

	t.Run("disabled KB returns 105000038 without template placeholder", func(t *testing.T) {
		_, _, err := runWith(t, `[{"id":"1001","version":"latest"}]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 3})
		require.Error(t, err)
		var se errorx.StatusError
		require.ErrorAs(t, err, &se)
		assert.EqualValues(t, errno.ErrKnowledgeDisabledCode, se.Code())
		assert.NotContains(t, err.Error(), "{msg}")
	})

	t.Run("revoked release returns 105000044", func(t *testing.T) {
		_, _, err := runWith(t, `[{"id":"1001","version":"v1.0.0"}]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 1, ReleaseFound: true, ReleaseID: 5, ReleaseVersion: "v1.0.0", ReleaseStatus: 3})
		require.Error(t, err)
		var se errorx.StatusError
		require.ErrorAs(t, err, &se)
		assert.EqualValues(t, errno.ErrKnowledgeReleaseRevokedCode, se.Code())
	})

	t.Run("building release returns 105000043", func(t *testing.T) {
		_, _, err := runWith(t, `[{"id":"1001","version":"v1.0.0"}]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 1, ReleaseFound: true, ReleaseID: 5, ReleaseVersion: "v1.0.0", ReleaseStatus: 1})
		require.Error(t, err)
		var se errorx.StatusError
		require.ErrorAs(t, err, &se)
		assert.EqualValues(t, errno.ErrKnowledgeNotReleasedCode, se.Code())
	})

	t.Run("latest locked to concrete version", func(t *testing.T) {
		out, deps, err := runWith(t, `["1001"]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 1, ReleaseFound: true, ReleaseID: 6, ReleaseVersion: "v1.0.5", ReleaseStatus: 2, ManifestHash: "abc"})
		require.NoError(t, err)
		require.Len(t, deps, 1)
		assert.Equal(t, "v1.0.5", deps[0].ResourceVersion)
		assert.Contains(t, out, `"version":"v1.0.5"`)
	})

	t.Run("external KB locked to external without release", func(t *testing.T) {
		out, deps, err := runWith(t, `[{"id":"1001","version":"latest"}]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 1, KBSourceType: 1})
		require.NoError(t, err)
		require.Len(t, deps, 1)
		assert.Equal(t, "external", deps[0].ResourceVersion)
		assert.EqualValues(t, 0, deps[0].ReleaseID)
		assert.Contains(t, out, `"version":"external"`)
	})

	t.Run("built-in KB rejects external selector", func(t *testing.T) {
		_, _, err := runWith(t, `[{"id":"1001","version":"external"}]`, &entity.KnowledgeReleaseLookup{KBFound: true, KBSpaceID: 77, KBStatus: 1, KBSourceType: 0, ReleaseFound: true, ReleaseID: 6, ReleaseVersion: "v1.0.5", ReleaseStatus: 2})
		require.Error(t, err)
		var se errorx.StatusError
		require.ErrorAs(t, err, &se)
		assert.EqualValues(t, errno.ErrKnowledgeInvalidSelectorCode, se.Code())
	})
}

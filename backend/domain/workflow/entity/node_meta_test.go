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

package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

func TestNodeTypeMetaHelpers(t *testing.T) {
	t.Run("IDStr known and unknown", func(t *testing.T) {
		assert.Equal(t, "1", NodeTypeEntry.IDStr())
		assert.Equal(t, "2", NodeTypeExit.IDStr())
		assert.Equal(t, "3", NodeTypeLLM.IDStr())
		assert.Equal(t, "", NodeType("NonExistentNodeType").IDStr())
	})

	t.Run("IDStrToNodeType valid invalid and unknown", func(t *testing.T) {
		assert.Equal(t, NodeTypeEntry, IDStrToNodeType("1"))
		assert.Equal(t, NodeTypeExit, IDStrToNodeType("2"))
		assert.Equal(t, NodeType(""), IDStrToNodeType("60"))
		assert.Equal(t, NodeType(""), IDStrToNodeType("27"))
		assert.Equal(t, NodeType(""), IDStrToNodeType("not-a-number"))
		assert.Equal(t, NodeType(""), IDStrToNodeType("999999"))
	})

	t.Run("round trip for all registered node types", func(t *testing.T) {
		for nt, meta := range NodeTypeMetas {
			idStr := nt.IDStr()
			assert.NotEmpty(t, idStr, "node type %s should have IDStr", nt)
			assert.Equal(t, nt, IDStrToNodeType(idStr))
			assert.Equal(t, meta, NodeMetaByNodeType(nt))
		}
		assert.Nil(t, NodeMetaByNodeType(NodeType("Unknown")))
	})

	t.Run("GetDisplayKey falls back to Key", func(t *testing.T) {
		withDisplay := &NodeTypeMeta{Key: NodeTypeEntry, DisplayKey: "Start"}
		assert.Equal(t, "Start", withDisplay.GetDisplayKey())

		withoutDisplay := &NodeTypeMeta{Key: NodeTypeVariableAggregator}
		assert.Equal(t, string(NodeTypeVariableAggregator), withoutDisplay.GetDisplayKey())
	})
}

func TestWorkflowEntityHelpers(t *testing.T) {
	appID := int64(42)
	pubVer := "v1.2.3"

	w := &Workflow{
		ID:       100,
		CommitID: "commit-abc",
		Meta: &vo.Meta{
			SpaceID:                10,
			AppID:                  &appID,
			LatestPublishedVersion: &pubVer,
		},
		VersionMeta: &vo.VersionMeta{
			Version: "v1.0.0",
		},
	}

	basic := w.GetBasic()
	require.NotNil(t, basic)
	assert.Equal(t, int64(100), basic.ID)
	assert.Equal(t, "v1.0.0", basic.Version)
	assert.Equal(t, int64(10), basic.SpaceID)
	assert.Equal(t, &appID, basic.AppID)
	assert.Equal(t, "commit-abc", basic.CommitID)
	assert.Equal(t, "v1.2.3", w.GetLatestVersion())
	assert.Equal(t, "v1.0.0", w.GetVersion())

	wNoVer := &Workflow{
		ID:   200,
		Meta: &vo.Meta{SpaceID: 20},
	}
	assert.Equal(t, "", wNoVer.GetBasic().Version)
	assert.Equal(t, "", wNoVer.GetLatestVersion())
	assert.Equal(t, "", wNoVer.GetVersion())
}

func TestInterruptEventAndResumeRequest(t *testing.T) {
	ev := &InterruptEvent{
		ID:        123,
		NodeKey:   "node_1",
		NodeType:  NodeTypeQuestionAnswer,
		EventType: InterruptEventQuestion,
	}
	s := ev.String()
	assert.Contains(t, s, `"id": 123`)
	assert.Contains(t, s, `"node_key": "node_1"`)

	req := &ResumeRequest{
		ExecuteID: 99,
		EventID:   77,
	}
	assert.Equal(t, "99_77", req.GetResumeID())
}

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

package schema

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

type stubCheckpointCfg struct{ need bool }

func (s *stubCheckpointCfg) RequireCheckpoint() bool { return s.need }

type stubHistoryCfg struct {
	enabled bool
	rounds  int64
}

func (s *stubHistoryCfg) ChatHistoryEnabled() bool { return s.enabled }
func (s *stubHistoryCfg) ChatHistoryRounds() int64 { return s.rounds }

type stubBranchBuilder struct {
	hasBranch bool
	idx       int64
	isDefault bool
	err       error
}

func (b *stubBranchBuilder) BuildBranch(_ context.Context) (func(context.Context, map[string]any) (int64, bool, error), bool) {
	if !b.hasBranch {
		return nil, false
	}
	return func(_ context.Context, _ map[string]any) (int64, bool, error) {
		return b.idx, b.isDefault, b.err
	}, true
}

func TestWorkflowSchemaHelpers(t *testing.T) {
	t.Run("Connection ID", func(t *testing.T) {
		c1 := &Connection{FromNode: "a", ToNode: "b"}
		assert.Equal(t, "a:b", c1.ID())
		port := "branch_0"
		c2 := &Connection{FromNode: "a", ToNode: "b", FromPort: &port}
		assert.Equal(t, "a:b:branch_0", c2.ID())
	})

	t.Run("Init composite streaming checkpoint history", func(t *testing.T) {
		producer := &NodeSchema{
			Key:           "p",
			Name:          "producer",
			Type:          entity.NodeTypeLLM,
			Configs:       &stubHistoryCfg{enabled: true, rounds: 5},
			StreamConfigs: &StreamConfig{CanGeneratesStream: true},
		}
		consumer := &NodeSchema{
			Key:           "c",
			Name:          "consumer",
			Type:          entity.NodeTypeExit,
			StreamConfigs: &StreamConfig{RequireStreamingInput: true},
			InputSources: []*vo.FieldInfo{
				{Path: compose.FieldPath{"out"}, Source: vo.FieldSource{Ref: &vo.Reference{FromNodeKey: "p", FromPath: compose.FieldPath{"out"}}}},
			},
		}
		parent := &NodeSchema{Key: "loop", Name: "loop", Type: entity.NodeTypeLoop}
		child := &NodeSchema{Key: "child", Name: "child", Type: entity.NodeTypeBreak, Configs: &stubCheckpointCfg{need: true}}

		ws := &WorkflowSchema{
			Nodes:          []*NodeSchema{producer, consumer, parent, child},
			GeneratedNodes: []vo.NodeKey{"gen"},
			Hierarchy: map[vo.NodeKey]vo.NodeKey{
				"child": "loop",
			},
		}
		ws.Init()

		assert.Equal(t, producer, ws.GetNode("p"))
		assert.Len(t, ws.GetAllNodes(), 4)
		assert.Len(t, ws.GetCompositeNodes(), 1)
		assert.Equal(t, parent, ws.GetCompositeNodes()[0].Parent)
		assert.True(t, ws.RequireCheckpoint())
		assert.True(t, ws.RequireStreaming())
		assert.Equal(t, int64(5), ws.HistoryRounds())
		ws.SetHistoryRounds(8)
		assert.Equal(t, int64(8), ws.HistoryRounds())
		assert.Equal(t, int32(3), ws.NodeCount())
		assert.Nil(t, ws.GetBranch("missing"))

		// Checkpoint node before history-aware node must NOT stop historyRounds accumulation
		wsOrder := &WorkflowSchema{
			Nodes: []*NodeSchema{
				{Key: "cp", Type: entity.NodeTypeBreak, Configs: &stubCheckpointCfg{need: true}},
				{Key: "hist", Type: entity.NodeTypeLLM, Configs: &stubHistoryCfg{enabled: true, rounds: 7}},
			},
		}
		wsOrder.Init()
		assert.True(t, wsOrder.RequireCheckpoint())
		assert.Equal(t, int64(7), wsOrder.HistoryRounds())
	})

	t.Run("hierarchy predicates", func(t *testing.T) {
		assert.True(t, IsInSameWorkflow(nil, "a", "b"))
		assert.False(t, IsBelowOneLevel(nil, "a", "b"))
		assert.False(t, IsParentOf(nil, "a", "b"))

		h := map[vo.NodeKey]vo.NodeKey{"c1": "p", "c2": "p", "c3": "q"}
		assert.True(t, IsInSameWorkflow(h, "p", "q"))
		assert.True(t, IsInSameWorkflow(h, "c1", "c2"))
		assert.False(t, IsInSameWorkflow(h, "c1", "c3"))
		assert.False(t, IsInSameWorkflow(h, "c1", "p"))
		assert.True(t, IsBelowOneLevel(h, "c1", "p"))
		assert.False(t, IsBelowOneLevel(h, "p", "c1"))
		assert.True(t, IsParentOf(h, "p", "c1"))
		assert.False(t, IsParentOf(h, "q", "c1"))
	})

	t.Run("IsEqual", func(t *testing.T) {
		p := "default"
		a := &WorkflowSchema{
			Nodes:       []*NodeSchema{{Key: "1", Name: "n1"}},
			Connections: []*Connection{{FromNode: "1", ToNode: "2", FromPort: &p}},
		}
		b := &WorkflowSchema{
			Nodes:       []*NodeSchema{{Key: "1", Name: "n1"}},
			Connections: []*Connection{{FromNode: "1", ToNode: "2", FromPort: &p}},
		}
		assert.True(t, a.IsEqual(b))

		c := &WorkflowSchema{
			Nodes:       []*NodeSchema{{Key: "1", Name: "different"}},
			Connections: []*Connection{{FromNode: "1", ToNode: "2", FromPort: &p}},
		}
		assert.False(t, a.IsEqual(c))

		d := &WorkflowSchema{
			Nodes:       []*NodeSchema{{Key: "1", Name: "n1"}},
			Connections: []*Connection{{FromNode: "1", ToNode: "3"}},
		}
		assert.False(t, a.IsEqual(d))
	})

	t.Run("GetAllNodesInputFileFields", func(t *testing.T) {
		fname := "doc.pdf"
		subWS := &WorkflowSchema{
			Nodes: []*NodeSchema{
				{
					Key: "sub_n",
					InputSources: []*vo.FieldInfo{
						{
							Source: vo.FieldSource{
								Val:       []any{"https://example.com/a.png?x-wf-file_name=a.png"},
								FileExtra: &vo.FileExtra{FileNames: []string{"a.png"}},
							},
						},
					},
				},
			},
		}
		ws := &WorkflowSchema{
			Nodes: []*NodeSchema{
				{
					Key: "n1",
					InputSources: []*vo.FieldInfo{
						{
							Source: vo.FieldSource{
								Val:       "https://example.com/doc.pdf?x-wf-file_name=doc.pdf&k=1",
								FileExtra: &vo.FileExtra{FileName: &fname},
							},
						},
					},
					SubWorkflowSchema: subWS,
				},
			},
		}
		files := ws.GetAllNodesInputFileFields(context.Background())
		require.Len(t, files, 2)
		assert.Equal(t, "doc.pdf", files[0].FileName)
		assert.Equal(t, ".pdf", files[0].FileExtension)
		assert.Equal(t, "https://example.com/doc.pdf?k=1", files[0].FileURL)
		assert.Equal(t, "a.png", files[1].FileName)
		assert.Equal(t, ".png", files[1].FileExtension)
		assert.Equal(t, "https://example.com/a.png", files[1].FileURL)
	})

	t.Run("NodeSchema setters", func(t *testing.T) {
		ns := &NodeSchema{}
		ns.SetConfigKV("k", "v")
		assert.Equal(t, "v", ns.Configs.(map[string]any)["k"])
		ns.SetInputType("in", &vo.TypeInfo{Type: vo.DataTypeString})
		assert.Equal(t, vo.DataTypeString, ns.InputTypes["in"].Type)
		ns.SetOutputType("out", &vo.TypeInfo{Type: vo.DataTypeInteger})
		assert.Equal(t, vo.DataTypeInteger, ns.OutputTypes["out"].Type)
		ns.AddInputSource(&vo.FieldInfo{Path: compose.FieldPath{"in"}})
		ns.AddOutputSource(&vo.FieldInfo{Path: compose.FieldPath{"out"}})
		assert.Len(t, ns.InputSources, 1)
		assert.Len(t, ns.OutputSources, 1)
	})
}

func TestBranchSchema(t *testing.T) {
	defPort := PortDefault
	errPort := PortBranchError
	b0Port := "branch_0"
	emptyPort := ""
	badPort := "bogus"

	t.Run("BuildBranches valid and invalid", func(t *testing.T) {
		bm, err := BuildBranches([]*Connection{
			{FromNode: "n1", ToNode: "t1", FromPort: nil},
			{FromNode: "n1", ToNode: "t2", FromPort: &emptyPort},
			{FromNode: "n1", ToNode: "def", FromPort: &defPort},
			{FromNode: "n1", ToNode: "err", FromPort: &errPort},
			{FromNode: "n2", ToNode: "b0", FromPort: &b0Port},
			{FromNode: "n2", ToNode: "def2", FromPort: &defPort},
		})
		require.NoError(t, err)
		assert.True(t, bm["n1"].OnlyException())
		assert.False(t, bm["n2"].OnlyException())
		assert.True(t, bm["n2"].Mappings[0]["b0"])

		_, err = BuildBranches([]*Connection{{FromNode: "n1", ToNode: "t", FromPort: &badPort}})
		assert.Error(t, err)
	})

	t.Run("GetExceptionBranch", func(t *testing.T) {
		bs := &BranchSchema{
			DefaultMapping:   map[string]bool{"ok": true},
			ExceptionMapping: map[string]bool{"err": true},
		}
		gb := bs.GetExceptionBranch()
		require.NotNil(t, gb)
		assert.Equal(t, map[string]bool{"ok": true, "err": true}, gb.GetEndNode())
	})

	t.Run("GetFullBranch", func(t *testing.T) {
		bs := &BranchSchema{
			DefaultMapping: map[string]bool{"def": true},
			Mappings:       map[int64]map[string]bool{0: {"b0": true}},
		}
		_, err := bs.GetFullBranch(context.Background(), &stubBranchBuilder{hasBranch: false})
		assert.Error(t, err)

		gb, err := bs.GetFullBranch(context.Background(), &stubBranchBuilder{hasBranch: true, idx: 0})
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{"def": true, "b0": true}, gb.GetEndNode())

		bsWithErr := &BranchSchema{
			DefaultMapping:   map[string]bool{"def": true},
			ExceptionMapping: map[string]bool{"err": true},
			Mappings:         map[int64]map[string]bool{0: {"b0": true}},
		}
		gbErr, err := bsWithErr.GetFullBranch(context.Background(), &stubBranchBuilder{hasBranch: true, idx: 0})
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{"def": true, "err": true, "b0": true}, gbErr.GetEndNode())

		// Out-of-range index returns error even when ExceptionMapping is configured
		gbOOR, err := bsWithErr.GetFullBranch(context.Background(), &stubBranchBuilder{hasBranch: true, idx: 9})
		require.NoError(t, err)
		g := compose.NewGraph[map[string]any, map[string]any]()
		noop := compose.InvokableLambda(func(_ context.Context, in map[string]any) (map[string]any, error) { return in, nil })
		require.NoError(t, g.AddLambdaNode("src", noop))
		require.NoError(t, g.AddLambdaNode("b0", noop))
		require.NoError(t, g.AddLambdaNode("def", noop))
		require.NoError(t, g.AddLambdaNode("err", noop))
		require.NoError(t, g.AddEdge(compose.START, "src"))
		require.NoError(t, g.AddBranch("src", gbOOR))
		require.NoError(t, g.AddEdge("b0", compose.END))
		require.NoError(t, g.AddEdge("def", compose.END))
		require.NoError(t, g.AddEdge("err", compose.END))
		runnable, err := g.Compile(context.Background())
		require.NoError(t, err)
		_, err = runnable.Invoke(context.Background(), map[string]any{"isSuccess": true})
		assert.ErrorContains(t, err, "out of range")
	})
}

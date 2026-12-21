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

package subworkflow

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes/exit"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

func TestSubWorkflow_FieldStreamType(t *testing.T) {
	cfg := &Config{}

	buildParentAndSub := func(parentReqStream, subReqStream bool, plan vo.TerminatePlan, exitReqStream bool) (*schema.WorkflowSchema, *schema.NodeSchema) {
		exitNode := &schema.NodeSchema{
			Key:           entity.ExitNodeKey,
			Configs:       &exit.Config{TerminatePlan: plan},
			StreamConfigs: &schema.StreamConfig{RequireStreamingInput: exitReqStream},
		}
		producer := &schema.NodeSchema{
			Key:           "p",
			StreamConfigs: &schema.StreamConfig{CanGeneratesStream: subReqStream},
		}
		if subReqStream {
			exitNode.InputSources = []*vo.FieldInfo{
				{Path: compose.FieldPath{"out"}, Source: vo.FieldSource{Ref: &vo.Reference{FromNodeKey: "p"}}},
			}
		}
		inner := &schema.WorkflowSchema{Nodes: []*schema.NodeSchema{producer, exitNode}}
		inner.Init()

		subNS := &schema.NodeSchema{Key: "sub", SubWorkflowSchema: inner}
		parentProducer := &schema.NodeSchema{Key: "pp", StreamConfigs: &schema.StreamConfig{CanGeneratesStream: parentReqStream}}
		parentConsumer := &schema.NodeSchema{
			Key:           "pc",
			StreamConfigs: &schema.StreamConfig{RequireStreamingInput: parentReqStream},
			InputSources:  []*vo.FieldInfo{{Source: vo.FieldSource{Ref: &vo.Reference{FromNodeKey: "pp"}}}},
		}
		parent := &schema.WorkflowSchema{Nodes: []*schema.NodeSchema{parentProducer, parentConsumer, subNS}}
		parent.Init()
		return parent, subNS
	}

	parent, subNS := buildParentAndSub(false, true, vo.UseAnswerContent, true)
	st, err := cfg.FieldStreamType(compose.FieldPath{"output"}, subNS, parent)
	require.NoError(t, err)
	assert.Equal(t, schema.FieldNotStream, st)

	parent, subNS = buildParentAndSub(true, true, vo.ReturnVariables, true)
	st, err = cfg.FieldStreamType(compose.FieldPath{"output"}, subNS, parent)
	require.NoError(t, err)
	assert.Equal(t, schema.FieldNotStream, st)

	parent, subNS = buildParentAndSub(true, true, vo.UseAnswerContent, true)
	st, err = cfg.FieldStreamType(compose.FieldPath{"output"}, subNS, parent)
	require.NoError(t, err)
	assert.Equal(t, schema.FieldIsStream, st)

	_, err = cfg.FieldStreamType(compose.FieldPath{"bad"}, subNS, parent)
	assert.Error(t, err)
}

func TestSubWorkflow_InvokeStreamAndInterrupt(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("Invoke Stream and Interrupt handling", t, func() {
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			CheckPointID:   "cp",
			SubWorkflowCtx: &execute.SubWorkflowCtx{SubExecuteID: 2},
			NodeCtx:        &execute.NodeCtx{NodeKey: "sub1", NodeExecuteID: 3},
		}).Build()

		cpStore := &memSubCPStore{}
		g := compose.NewGraph[map[string]any, map[string]any]()
		require.NoError(t, g.AddLambdaNode("n", compose.InvokableLambda(func(_ context.Context, in map[string]any) (map[string]any, error) {
			if in["mode"] == "err" {
				return nil, errors.New("sub fail")
			}
			if in["mode"] == "int" {
				return nil, compose.NewInterruptAndRerunErr("inner-int")
			}
			return map[string]any{"res": "ok"}, nil
		})))
		require.NoError(t, g.AddEdge(compose.START, "n"))
		require.NoError(t, g.AddEdge("n", compose.END))
		r, err := g.Compile(ctx, compose.WithCheckPointStore(cpStore))
		require.NoError(t, err)

		sw := &SubWorkflow{Runner: r}

		out, err := sw.Invoke(ctx, map[string]any{"mode": "ok"})
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"res": "ok"}, out)

		_, err = sw.Invoke(ctx, map[string]any{"mode": "err"})
		assert.ErrorContains(t, err, "sub fail")

		_, err = sw.Invoke(ctx, map[string]any{"mode": "int"})
		extra, ok := compose.IsInterruptRerunError(err)
		require.True(t, ok, "err=%v", err)
		ie, ok := extra.(*entity.InterruptEvent)
		require.True(t, ok)
		assert.Equal(t, vo.NodeKey("sub1"), ie.NodeKey)
		assert.Equal(t, entity.NodeTypeSubWorkflow, ie.NodeType)

		sr, err := sw.Stream(ctx, map[string]any{"mode": "ok"})
		require.NoError(t, err)
		defer sr.Close()
		ch, err := sr.Recv()
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"res": "ok"}, ch)
		_, err = sr.Recv()
		assert.Equal(t, io.EOF, err)

		_, err = sw.Stream(ctx, map[string]any{"mode": "ok"},
			nodes.WithResumeIndex(0, nil),
			nodes.WithResumeIndex(1, nil),
		)
		assert.ErrorContains(t, err, "length must be 1")

		_, err = sw.Stream(ctx, map[string]any{"mode": "ok"},
			nodes.WithResumeIndex(1, nil),
		)
		assert.ErrorContains(t, err, "index 0")
	})
}

type memSubCPStore struct {
	data map[string][]byte
}

func (m *memSubCPStore) Get(_ context.Context, id string) ([]byte, bool, error) {
	v, ok := m.data[id]
	return v, ok, nil
}

func (m *memSubCPStore) Set(_ context.Context, id string, b []byte) error {
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[id] = b
	return nil
}

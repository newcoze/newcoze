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

package receiver

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	workflow0 "github.com/newcoze/newcoze/backend/api/model/workflow"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
)

type stubReceiverState struct {
	Resume       map[vo.NodeKey]string
	Intermediate map[vo.NodeKey]map[string]any
}

type memReceiverCPStore struct {
	data map[string][]byte
}

func (m *memReceiverCPStore) Get(_ context.Context, id string) ([]byte, bool, error) {
	v, ok := m.data[id]
	return v, ok, nil
}

func (m *memReceiverCPStore) Set(_ context.Context, id string, b []byte) error {
	if m.data == nil {
		m.data = map[string][]byte{}
	}
	m.data[id] = b
	return nil
}

func init() {
	schema.RegisterName[*stubReceiverState]("_test_stub_receiver_state")
	schema.RegisterName[*entity.InterruptEvent]("_test_receiver_interrupt_event")
}

func (s *stubReceiverState) GetAndClearResumeData(k vo.NodeKey) (string, bool) {
	v, ok := s.Resume[k]
	if ok {
		delete(s.Resume, k)
	}
	return v, ok
}
func (s *stubReceiverState) GetIntermediateResult(k vo.NodeKey) map[string]any {
	return s.Intermediate[k]
}
func (s *stubReceiverState) SetIntermediateResult(k vo.NodeKey, r map[string]any) {
	if s.Intermediate == nil {
		s.Intermediate = map[vo.NodeKey]map[string]any{}
	}
	s.Intermediate[k] = r
}

func TestInputReceiver_AdaptBuildInvokeAndCallback(t *testing.T) {
	ctx := context.Background()
	cfg := &Config{}
	assert.True(t, cfg.RequireCheckpoint())

	ns, err := cfg.Adapt(ctx, &vo.Node{
		ID: "rec1",
		Data: &vo.Data{
			Meta:    &vo.NodeMetaFE{Title: "Receiver"},
			Inputs:  &vo.Inputs{InputReceiver: &vo.InputReceiver{OutputSchema: `{"type":"object"}`}},
			Outputs: []any{&vo.Variable{Name: "age", Type: vo.VariableTypeInteger}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeInputReceiver, ns.Type)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	rec := built.(*InputReceiver)

	run := func(st *stubReceiverState, c context.Context) (map[string]any, error) {
		g := compose.NewGraph[map[string]any, map[string]any](
			compose.WithGenLocalState(func(context.Context) *stubReceiverState { return st }),
		)
		require.NoError(t, g.AddLambdaNode("rec1", compose.InvokableLambda(rec.Invoke)))
		require.NoError(t, g.AddEdge(compose.START, "rec1"))
		require.NoError(t, g.AddEdge("rec1", compose.END))
		r, err := g.Compile(ctx, compose.WithCheckPointStore(&memReceiverCPStore{}))
		require.NoError(t, err)
		return r.Invoke(c, map[string]any{}, compose.WithCheckPointID("rec-cp"))
	}

	mockey.PatchConvey("interrupt resume workflow and chatflow parsing", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockRepo.EXPECT().GenID(gomock.Any()).Return(int64(777), nil)

		_, err := run(&stubReceiverState{}, ctx)
		info, ok := compose.ExtractInterruptInfo(err)
		require.True(t, ok)
		assert.Equal(t, int64(777), info.RerunNodesExtra["rec1"].(*entity.InterruptEvent).ID)

		// Standard JSON resume
		curExeCtx := &execute.Context{
			RootCtx: execute.RootCtx{RootExecuteID: 1, ExeCfg: workflowModel.ExecuteConfig{}},
			NodeCtx: &execute.NodeCtx{NodeKey: "rec1"},
		}
		mockey.Mock(execute.GetExeCtx).To(func(context.Context) *execute.Context {
			return curExeCtx
		}).Build()
		c := ctxcache.Init(ctx)
		out, err := run(&stubReceiverState{Resume: map[vo.NodeKey]string{"rec1": `{"age":"bad"}`}}, c)
		require.NoError(t, err)
		assert.Nil(t, out["age"])
		cbOut, err := rec.ToCallbackOutput(c, out)
		require.NoError(t, err)
		assert.NotNil(t, cbOut.Error)

		// Chatflow key:value resume format
		curExeCtx = &execute.Context{
			RootCtx: execute.RootCtx{RootExecuteID: 2, ExeCfg: workflowModel.ExecuteConfig{WorkflowMode: workflow0.WorkflowMode_ChatFlow}},
			NodeCtx: &execute.NodeCtx{NodeKey: "rec1"},
		}
		out, err = run(&stubReceiverState{Resume: map[vo.NodeKey]string{"rec1": "age:18"}}, ctxcache.Init(ctx))
		require.NoError(t, err)
		assert.Equal(t, int64(18), out["age"])
	})
}

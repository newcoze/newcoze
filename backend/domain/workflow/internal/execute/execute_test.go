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

package execute

import (
	"context"
	"io"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

func TestTokenCollectorAndHandler(t *testing.T) {
	parent := newTokenCollector("parent", nil)
	child := newTokenCollector("child", parent)

	child.addTokenUsage(&model.TokenUsage{PromptTokens: 2, CompletionTokens: 3, TotalTokens: 5})
	assert.Equal(t, 2, child.wait().PromptTokens)
	assert.Equal(t, 5, parent.wait().TotalTokens)

	raw, err := sonic.Marshal(child)
	require.NoError(t, err)
	var restored TokenCollector
	require.NoError(t, sonic.Unmarshal(raw, &restored))
	assert.Equal(t, "child", restored.Key)
	assert.Equal(t, 5, restored.Usage.TotalTokens)

	handler := GetTokenCallbackHandler()
	exeCtx := &Context{TokenCollector: newTokenCollector("root", nil)}
	ctx := context.WithValue(context.Background(), contextKey{}, exeCtx)
	info := &callbacks.RunInfo{Component: "ChatModel"}

	// OnStart + OnEnd
	ctx = handler.OnStart(ctx, info, &model.CallbackInput{})
	ctx = handler.OnEnd(ctx, info, &model.CallbackOutput{TokenUsage: &model.TokenUsage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}})
	assert.Equal(t, 3, exeCtx.TokenCollector.wait().TotalTokens)

	// OnStart + OnError
	ctx = handler.OnStart(ctx, info, &model.CallbackInput{})
	ctx = handler.OnError(ctx, info, io.ErrUnexpectedEOF)
	assert.Equal(t, 3, exeCtx.TokenCollector.wait().TotalTokens)

	// OnStart + OnEnd nil usage
	ctx = handler.OnStart(ctx, info, &model.CallbackInput{})
	_ = handler.OnEnd(ctx, info, &model.CallbackOutput{})
	assert.Equal(t, 3, exeCtx.TokenCollector.wait().TotalTokens)

	// OnStart + OnEndWithStreamOutput
	ctx = handler.OnStart(ctx, info, &model.CallbackInput{})
	streamOut := schema.StreamReaderFromArray([]callbacks.CallbackOutput{
		&model.CallbackOutput{TokenUsage: &model.TokenUsage{PromptTokens: 4, CompletionTokens: 6, TotalTokens: 10}},
	})
	_ = handler.OnEndWithStreamOutput(ctx, info, streamOut)
	assert.Equal(t, 13, exeCtx.TokenCollector.wait().TotalTokens)

	// nil exeCtx safe
	handler.OnStart(context.Background(), info, &model.CallbackInput{})
	handler.OnEnd(context.Background(), info, &model.CallbackOutput{})
}

func TestStreamContainerAndMessagePipe(t *testing.T) {
	opt, sr, done := WithMessagePipe()
	assert.NotNil(t, opt)
	defer sr.Close()

	childOut := schema.StreamReaderFromArray([]*entity.Message{
		{DataMessage: &entity.DataMessage{Content: "chunk1"}},
		{DataMessage: &entity.DataMessage{Content: "chunk2"}},
	})
	srLocal, swLocal := schema.Pipe[*entity.Message](4)
	sc := NewStreamContainer(swLocal)
	go sc.PipeAll()
	sc.AddChild(childOut)
	sc.Done()

	var got []string
	for {
		msg, err := srLocal.Recv()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		got = append(got, msg.DataMessage.Content)
	}
	srLocal.Close()
	assert.Equal(t, []string{"chunk1", "chunk2"}, got)
	done()

	// Non-EOF error terminates child goroutine cleanly without hanging
	errSR, errSW := schema.Pipe[*entity.Message](2)
	errChildSR, errChildSW := schema.Pipe[*entity.Message](2)
	errSC := NewStreamContainer(errSW)
	go errSC.PipeAll()
	errSC.AddChild(errChildSR)
	errChildSW.Send(nil, io.ErrUnexpectedEOF)
	errChildSW.Close()
	_, recvErr := errSR.Recv()
	assert.ErrorIs(t, recvErr, io.ErrUnexpectedEOF)
	errSR.Close()
	errSC.Done()
}

func TestEventAndToolOptions(t *testing.T) {
	e := &Event{}
	assert.Equal(t, int64(0), e.GetInputTokens())
	assert.Equal(t, int64(0), e.GetOutputTokens())
	assert.Equal(t, int64(0), e.GetResumedEventID())

	e = &Event{
		Token: &TokenInfo{InputToken: 11, OutputToken: 22},
		Context: &Context{
			RootCtx: RootCtx{ResumeEvent: &entity.InterruptEvent{ID: 33}},
		},
	}
	assert.Equal(t, int64(11), e.GetInputTokens())
	assert.Equal(t, int64(22), e.GetOutputTokens())
	assert.Equal(t, int64(33), e.GetResumedEventID())

	req := &entity.ResumeRequest{ExecuteID: 1, EventID: 2}
	all := map[string]int64{"c1": 1}
	gotReq, gotAll := GetResumeRequest(WithResume(req, all))
	assert.Equal(t, req, gotReq)
	assert.Equal(t, all, gotAll)

	sc := &StreamContainer{}
	assert.Equal(t, sc, GetParentStreamContainer(WithParentStreamContainer(sc)))
}

func TestContextPreparationAndAppVars(t *testing.T) {
	mockey.PatchConvey("PrepareSubExeCtx PrepareNodeExeCtx InheritExeCtxWithBatchInfo", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockRepo.EXPECT().GenID(gomock.Any()).Return(int64(200), nil)
		mockRepo.EXPECT().GenID(gomock.Any()).Return(int64(300), nil)

		rootHandler := NewRootWorkflowHandler(&entity.WorkflowBasic{ID: 1}, 100, false, nil, nil, defaultExecCfg(), 2).(*WorkflowHandler)
		ctx, err := PrepareRootExeCtx(context.Background(), rootHandler)
		require.NoError(t, err)
		assert.Equal(t, int64(100), GetExeCtx(ctx).RootExecuteID)

		ctx, err = PrepareNodeExeCtx(ctx, "n1", "N1", entity.NodeTypeLLM, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"n1"}, GetExeCtx(ctx).NodePath)

		subCtx, err := PrepareSubExeCtx(ctx, &entity.WorkflowBasic{ID: 2}, false)
		require.NoError(t, err)
		assert.Equal(t, int64(300), GetExeCtx(subCtx).SubExecuteID)

		batchCtx, _ := InheritExeCtxWithBatchInfo(subCtx, 2, map[string]any{"x": 1})
		assert.Equal(t, 2, GetExeCtx(batchCtx).BatchInfo.Index)

		av := GetAppVarStore(batchCtx)
		require.NotNil(t, av)
		av.Set("k", "v")
		val, ok := av.Get("k")
		assert.True(t, ok)
		assert.Equal(t, "v", val)
		_, ok = av.Get("missing")
		assert.False(t, ok)
	})
}

func TestExtractInterruptEvents(t *testing.T) {
	leaf := &entity.InterruptEvent{ID: 1, NodeKey: "leaf"}
	nestedLeaf := &entity.InterruptEvent{ID: 2, NodeKey: "nleaf"}
	subLeaf := &entity.InterruptEvent{ID: 3, NodeKey: "sleaf"}

	info := &compose.InterruptInfo{
		RerunNodes: []string{"leaf", "batch", "sub"},
		RerunNodesExtra: map[string]any{
			"leaf": leaf,
			"batch": &entity.InterruptEvent{
				NodeKey: "batch",
				NestedInterruptInfo: map[int]*compose.InterruptInfo{
					0: {
						RerunNodes:      []string{"nleaf"},
						RerunNodesExtra: map[string]any{"nleaf": nestedLeaf},
					},
				},
			},
			"sub": &entity.InterruptEvent{
				NodeKey: "sub",
				SubWorkflowInterruptInfo: &compose.InterruptInfo{
					RerunNodes:      []string{"sleaf"},
					RerunNodesExtra: map[string]any{"sleaf": subLeaf},
				},
			},
		},
	}

	events, err := extractInterruptEvents(info)
	require.NoError(t, err)
	require.Len(t, events, 3)
	assert.Equal(t, []string{"leaf"}, events[0].NodePath)
	assert.Equal(t, []string{"batch", "interrupt_event_index_0", "nleaf"}, events[1].NodePath)
	assert.Equal(t, []string{"sub", "sleaf"}, events[2].NodePath)
}

func defaultExecCfg() workflowModel.ExecuteConfig {
	return workflowModel.ExecuteConfig{}
}

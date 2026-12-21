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
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
)

func TestWorkflowAndToolHandlers(t *testing.T) {
	mockey.PatchConvey("WorkflowHandler OnStart emits WorkflowStart or cancels", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()

		ch := make(chan *Event, 4)
		wb := &entity.WorkflowBasic{ID: 77}
		h := NewRootWorkflowHandler(wb, 100, false, ch, nil, defaultExecCfg(), 3).(*WorkflowHandler)
		assert.Equal(t, int64(77), h.getRootWorkflowID())
		assert.Equal(t, int64(0), h.getSubWorkflowID())

		// Non-matching component is ignored
		bg := context.Background()
		info := &callbacks.RunInfo{Component: compose.ComponentOfLambda, Name: "77"}
		assert.Equal(t, bg, h.OnStart(bg, info, map[string]any{}))

		// Matching WorkflowStart
		wfInfo := &callbacks.RunInfo{Component: compose.ComponentOfWorkflow, Name: "77"}
		mockRepo.EXPECT().GetWorkflowCancelFlag(gomock.Any(), int64(100)).Return(false, nil)
		newCtx := h.OnStart(bg, wfInfo, map[string]any{"k": "v"})
		require.NotNil(t, GetExeCtx(newCtx))
		ev := <-ch
		assert.Equal(t, WorkflowStart, ev.Type)
		assert.Equal(t, map[string]any{"k": "v"}, ev.Input)

		// Cancel flag returns canceled context
		mockRepo.EXPECT().GetWorkflowCancelFlag(gomock.Any(), int64(100)).Return(true, nil)
		canceledCtx := h.OnStart(bg, wfInfo, map[string]any{})
		assert.ErrorIs(t, canceledCtx.Err(), context.Canceled)

		// SubWorkflowHandler helpers
		subH := NewSubWorkflowHandler(h, &entity.WorkflowBasic{ID: 88}, nil, 2).(*WorkflowHandler)
		assert.Equal(t, int64(77), subH.getRootWorkflowID())
		assert.Equal(t, int64(88), subH.getSubWorkflowID())
	})

	mockey.PatchConvey("ToolHandler OnStart OnEnd OnError emit events", t, func() {
		ch := make(chan *Event, 4)
		th := &ToolHandler{ch: ch, info: entity.FunctionInfo{Name: "my_tool"}}
		ctx := context.WithValue(context.Background(), contextKey{}, &Context{
			RootCtx: RootCtx{RootExecuteID: 10},
			NodeCtx: &NodeCtx{NodeKey: "llm1"},
		})
		ri := &callbacks.RunInfo{Name: "my_tool"}
		th.OnStart(ctx, ri, &tool.CallbackInput{ArgumentsInJSON: `{"a":1}`})
		ev := <-ch
		assert.Equal(t, FunctionCall, ev.Type)

		th.OnEnd(ctx, ri, &tool.CallbackOutput{Response: `{"ok":true}`})
		ev = <-ch
		assert.Equal(t, ToolResponse, ev.Type)

		th.OnError(ctx, ri, errors.New("tool boom"))
		ev = <-ch
		assert.Equal(t, ToolError, ev.Type)

		assert.NotNil(t, NewToolHandler(ch, entity.FunctionInfo{Name: "t"}))
	})
}

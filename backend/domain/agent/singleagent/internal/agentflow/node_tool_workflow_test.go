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

package agentflow

import (
	"context"
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/model/app/bot_common"
	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

type stubWorkflowTool struct {
	name string
	plan vo.TerminatePlan
	err  error
}

func (s *stubWorkflowTool) Info(context.Context) (*schema.ToolInfo, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &schema.ToolInfo{Name: s.name}, nil
}
func (s *stubWorkflowTool) InvokableRun(context.Context, string, ...interface{}) (string, error) {
	return "", nil
}
func (s *stubWorkflowTool) TerminatePlan() vo.TerminatePlan      { return s.plan }
func (s *stubWorkflowTool) GetWorkflow() *entity.Workflow         { return &entity.Workflow{} }
func (s *stubWorkflowTool) WorkflowID() int64                     { return 1 }

type stubCrossWF struct {
	crossworkflow.Workflow
	tools []workflow.ToolFromWorkflow
	err   error
}

func (s *stubCrossWF) WorkflowAsModelTool(_ context.Context, _ []*vo.GetPolicy) ([]workflow.ToolFromWorkflow, error) {
	return s.tools, s.err
}

func TestNewWorkflowTools(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("newWorkflowTools collects returnDirectly tools and propagates errors", t, func() {
		mockWF := &stubCrossWF{
			tools: []workflow.ToolFromWorkflow{
				&stubWorkflowTool{name: "answer_wf", plan: vo.UseAnswerContent},
				&stubWorkflowTool{name: "", plan: vo.UseAnswerContent},
				&stubWorkflowTool{name: "vars_wf", plan: vo.ReturnVariables},
			},
		}
		mockey.Mock(crossworkflow.DefaultSVC).Return(mockWF).Build()

		tools, retDirect, err := newWorkflowTools(ctx, &workflowConfig{
			wfInfos: []*bot_common.WorkflowInfo{{WorkflowId: ptr.Of(int64(10))}},
		})
		require.NoError(t, err)
		assert.Len(t, tools, 3)
		assert.Contains(t, retDirect, "answer_wf")
		assert.NotContains(t, retDirect, "vars_wf")
		assert.Len(t, retDirect, 1)

		mockWF.tools = []workflow.ToolFromWorkflow{
			&stubWorkflowTool{plan: vo.UseAnswerContent, err: errors.New("info fail")},
		}
		_, _, err = newWorkflowTools(ctx, &workflowConfig{})
		assert.ErrorContains(t, err, "info fail")
	})
}

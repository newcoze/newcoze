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

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/crossdomain/conversation/conversationmock"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/validate"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestServiceUtils(t *testing.T) {
	t.Run("parseVersion and isIncremental", func(t *testing.T) {
		v1, err := parseVersion("v1.2.3")
		require.NoError(t, err)
		assert.Equal(t, version{Major: 1, Minor: 2, Patch: 3}, v1)

		v2, err := parseVersion("v1.2.4")
		require.NoError(t, err)
		v3, err := parseVersion("v1.3.0")
		require.NoError(t, err)
		v4, err := parseVersion("v2.0.0")
		require.NoError(t, err)

		assert.True(t, isIncremental(v1, v2))
		assert.True(t, isIncremental(v1, v3))
		assert.True(t, isIncremental(v1, v4))
		assert.False(t, isIncremental(v2, v1))
		assert.False(t, isIncremental(v3, v1))
		assert.False(t, isIncremental(v4, v1))
		assert.False(t, isIncremental(v1, v1))

		for _, bad := range []string{"1.2.3", "v1.2", "va.2.3", "v1.b.3", "v1.2.c"} {
			_, err := parseVersion(bad)
			assert.Error(t, err)
		}
	})

	t.Run("validation issue converters", func(t *testing.T) {
		issues := []*validate.Issue{
			{NodeErr: &validate.NodeErr{NodeID: "n1"}, Message: "node err"},
			{PathErr: &validate.PathErr{StartNode: "a", EndNode: "b"}, Message: "path err"},
		}
		errData := toValidateErrorData(issues)
		require.Len(t, errData, 2)
		assert.Equal(t, workflow.ValidateErrorType_BotValidateNodeErr, errData[0].Type)
		assert.Equal(t, "n1", errData[0].NodeError.NodeID)
		assert.Equal(t, workflow.ValidateErrorType_BotValidatePathErr, errData[1].Type)
		assert.Equal(t, "a", errData[1].PathError.Start)

		vi := toValidateIssue(42, "my_wf", issues)
		assert.Equal(t, int64(42), vi.WorkflowID)
		assert.Equal(t, "my_wf", vi.WorkflowName)
		assert.Equal(t, []string{"node err", "path err"}, vi.IssueMessages)
	})
}

func TestAsToolImpl(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockRepo := mockWorkflow.NewMockRepository(ctrl)
	a := &asToolImpl{repo: mockRepo}

	opt, sr, done := a.WithMessagePipe()
	assert.NotNil(t, opt)
	assert.NotNil(t, sr)
	sr.Close()
	done()

	assert.NotNil(t, a.WithExecuteConfig(workflowModel.ExecuteConfig{ID: 1}))
	assert.NotNil(t, a.WithResumeToolWorkflow(
		&entity.ToolInterruptEvent{ExecuteID: 10, InterruptEvent: &entity.InterruptEvent{ID: 20}},
		"resume",
		map[string]*entity.ToolInterruptEvent{"c1": {ExecuteID: 10}},
	))

	mockRepo.EXPECT().WorkflowAsTool(ctx, vo.GetPolicy{ID: 7}, vo.WorkflowToolConfig{}).Return(nil, nil)
	tools, err := a.WorkflowAsModelTool(ctx, []*vo.GetPolicy{{ID: 7}})
	require.NoError(t, err)
	assert.Len(t, tools, 1)
}

func TestConversationImpl(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("conversationImpl CRUD and helpers", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockConv := conversationmock.NewMockConversation(ctrl)
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()

		c := &conversationImpl{repo: mockRepo}

		// CreateDraftConversationTemplate (success and duplicate)
		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(1), gomock.Any(), int64(2), "Default").Return(nil, false, nil)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, vo.GetConversationTemplatePolicy{AppID: ptr.Of(int64(1)), Name: ptr.Of("Default")}).Return(nil, false, nil)
		mockRepo.EXPECT().CreateDraftConversationTemplate(ctx, gomock.Any()).Return(int64(100), nil)
		id, err := c.CreateDraftConversationTemplate(ctx, &vo.CreateConversationTemplateMeta{SpaceID: 1, AppID: 1, Name: "Default", UserID: 2})
		require.NoError(t, err)
		assert.Equal(t, int64(100), id)

		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(1), gomock.Any(), int64(2), "Dup").Return(&entity.DynamicConversation{}, true, nil)
		_, err = c.CreateDraftConversationTemplate(ctx, &vo.CreateConversationTemplateMeta{AppID: 1, Name: "Dup", UserID: 2})
		assert.Error(t, err)

		// ReleaseConversationTemplate (empty vs non-empty)
		mockRepo.EXPECT().ListConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(nil, nil)
		require.NoError(t, c.ReleaseConversationTemplate(ctx, 1, "v1"))

		tmpls := []*entity.ConversationTemplate{{TemplateID: 10, Name: "T1"}}
		mockRepo.EXPECT().ListConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(tmpls, nil)
		mockRepo.EXPECT().BatchCreateOnlineConversationTemplate(ctx, tmpls, "v1").Return(nil)
		require.NoError(t, c.ReleaseConversationTemplate(ctx, 1, "v1"))

		// InitApplicationDefaultConversationTemplate
		mockRepo.EXPECT().CreateDraftConversationTemplate(ctx, gomock.Any()).Return(int64(1), nil)
		require.NoError(t, c.InitApplicationDefaultConversationTemplate(ctx, 1, 2, 3))

		// GetOrCreateConversation (static)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 9}, true, nil)
		mockRepo.EXPECT().GetOrCreateStaticConversation(ctx, vo.Draft, gomock.Any(), gomock.Any()).Return(int64(50), int64(60), true, nil)
		cID, sID, err := c.GetOrCreateConversation(ctx, vo.Draft, 1, 2, 3, "Default")
		require.NoError(t, err)
		assert.Equal(t, int64(50), cID)
		assert.Equal(t, int64(60), sID)

		// UpdateConversation (static)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 9}, true, nil)
		mockConv.EXPECT().CreateConversation(ctx, gomock.Any()).Return(&conventity.Conversation{ID: 77}, nil)
		mockRepo.EXPECT().UpdateStaticConversation(ctx, vo.Draft, int64(9), int64(2), int64(3), int64(77)).Return(nil)
		newID, err := c.UpdateConversation(ctx, vo.Draft, 1, 2, 3, "Default")
		require.NoError(t, err)
		assert.Equal(t, int64(77), newID)

		// GetConversationNameByID (static then dynamic then missing)
		mockRepo.EXPECT().GetStaticConversationByID(ctx, vo.Draft, int64(1), int64(2), int64(50)).Return("Static", true, nil)
		name, ok, err := c.GetConversationNameByID(ctx, vo.Draft, 1, 2, 50)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "Static", name)

		mockRepo.EXPECT().GetStaticConversationByID(ctx, vo.Draft, int64(1), int64(2), int64(51)).Return("", false, nil)
		mockRepo.EXPECT().GetDynamicConversationByID(ctx, vo.Draft, int64(1), int64(2), int64(51)).Return(&entity.DynamicConversation{Name: "Dyn"}, true, nil)
		name, ok, err = c.GetConversationNameByID(ctx, vo.Draft, 1, 2, 51)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, "Dyn", name)

		// DeleteDraftConversationTemplate (no replace map)
		mockRepo.EXPECT().DeleteDraftConversationTemplate(ctx, int64(9)).Return(int64(1), nil)
		rows, err := c.DeleteDraftConversationTemplate(ctx, 9, nil)
		require.NoError(t, err)
		assert.Equal(t, int64(1), rows)

		// UpdateDraftConversationTemplateName returns error when template does not exist
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, vo.GetConversationTemplatePolicy{TemplateID: ptr.Of(int64(404))}).Return(nil, false, nil)
		err = c.UpdateDraftConversationTemplateName(ctx, 1, 2, 404, "NewName")
		assert.Error(t, err)

		// Suggest
		mockRepo.EXPECT().Suggest(ctx, gomock.Any()).Return([]string{"q1"}, nil)
		sugs, err := c.Suggest(ctx, &vo.SuggestInfo{})
		require.NoError(t, err)
		assert.Equal(t, []string{"q1"}, sugs)
	})
}

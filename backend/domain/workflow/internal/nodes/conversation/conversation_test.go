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

package conversation

import (
	"context"
	"testing"

	"github.com/bytedance/mockey"
	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	crossagentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun"
	"github.com/newcoze/newcoze/backend/crossdomain/agentrun/agentrunmock"
	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/crossdomain/conversation/conversationmock"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	"github.com/newcoze/newcoze/backend/crossdomain/message/messagemock"
	msgmodel "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	agententity "github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func appExeCtx(appID int64) *execute.Context {
	convID := int64(50)
	secID := int64(60)
	roundID := int64(70)
	return &execute.Context{
		RootCtx: execute.RootCtx{
			ExeCfg: workflowModel.ExecuteConfig{
				Mode:           workflowModel.ExecuteModeDebug,
				AppID:          ptr.Of(appID),
				ConnectorID:    1,
				Operator:       9,
				Version:        "v1",
				ConversationID: &convID,
				SectionID:      &secID,
				RoundID:        &roundID,
				InitRoundID:    &roundID,
			},
		},
	}
}

func TestConversationNodes_AdaptAndBuild(t *testing.T) {
	ctx := context.Background()
	n := &vo.Node{ID: "n1", Data: &vo.Data{Meta: &vo.NodeMetaFE{Title: "T"}, Inputs: &vo.Inputs{}}}

	cfgs := []struct {
		adapt func() error
	}{
		{func() error {
			c := &CreateConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &UpdateConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &DeleteConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &ConversationListConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &ConversationHistoryConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &ClearConversationHistoryConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &CreateMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &EditMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &DeleteMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
		{func() error {
			c := &MessageListConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		}},
	}
	for _, tc := range cfgs {
		assert.NoError(t, tc.adapt())
	}
}

func TestConversationManagementNodes_Invoke(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("Create Update Delete List Clear History", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockConv := conversationmock.NewMockConversation(ctrl)
		mockMsg := messagemock.NewMockMessage(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()
		mockey.Mock(crossmessage.DefaultSVC).Return(mockMsg).Build()

		exeCtx := appExeCtx(100)
		mockey.Mock(execute.GetExeCtx).To(func(context.Context) *execute.Context {
			return exeCtx
		}).Build()

		// CreateConversation (static template exists)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetOrCreateStaticConversation(ctx, vo.Draft, gomock.Any(), gomock.Any()).Return(int64(50), int64(60), true, nil)
		out, err := (&CreateConversation{}).Invoke(ctx, map[string]any{"conversationName": "Default"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, int64(50), out["conversationId"])

		// CreateConversation (dynamic)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(nil, false, nil)
		mockRepo.EXPECT().GetOrCreateDynamicConversation(ctx, vo.Draft, gomock.Any(), gomock.Any()).Return(int64(51), int64(61), false, nil)
		out, err = (&CreateConversation{}).Invoke(ctx, map[string]any{"conversationName": "dyn"})
		require.NoError(t, err)
		assert.Equal(t, int64(51), out["conversationId"])

		// UpdateConversation (success)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(nil, false, nil)
		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(100), int64(1), int64(9), "old").Return(&entity.DynamicConversation{ID: 7, ConversationID: 51}, true, nil)
		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(100), int64(1), int64(9), "new").Return(nil, false, nil)
		mockRepo.EXPECT().UpdateDynamicConversationNameByID(ctx, vo.Draft, int64(7), "new").Return(nil)
		out, err = (&UpdateConversation{}).Invoke(ctx, map[string]any{"conversationName": "old", "newConversationName": "new"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, "51", out["conversationId"])

		// DeleteConversation (rejects template, deletes dynamic)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		_, err = (&DeleteConversation{}).Invoke(ctx, map[string]any{"conversationName": "Default"})
		assert.Error(t, err)

		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(nil, false, nil)
		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(100), int64(1), int64(9), "dyn").Return(&entity.DynamicConversation{ID: 8}, true, nil)
		mockRepo.EXPECT().DeleteDynamicConversation(ctx, vo.Draft, int64(8)).Return(int64(1), nil)
		out, err = (&DeleteConversation{}).Invoke(ctx, map[string]any{"conversationName": "dyn"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// ConversationList
		mockRepo.EXPECT().ListConversationTemplate(ctx, vo.Draft, gomock.Any()).Return([]*entity.ConversationTemplate{{TemplateID: 1, Name: "Default"}}, nil)
		mockRepo.EXPECT().MGetStaticConversation(ctx, vo.Draft, int64(9), int64(1), []int64{1}).Return([]*entity.StaticConversation{{TemplateID: 1, ConversationID: 50}}, nil)
		mockRepo.EXPECT().ListDynamicConversation(ctx, vo.Draft, gomock.Any()).Return([]*entity.DynamicConversation{{Name: "dyn", ConversationID: 51}}, nil)
		out, err = (&ConversationList{}).Invoke(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, out["conversationList"], 2)

		// ClearConversationHistory
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetStaticConversationByTemplateID(ctx, vo.Draft, int64(9), int64(1), int64(1)).Return(&entity.StaticConversation{ConversationID: 50}, true, nil)
		mockConv.EXPECT().ClearConversationHistory(ctx, gomock.Any()).Return(&conventity.NewConversationCtxResponse{SectionID: 99}, nil)
		out, err = (&ClearConversationHistory{}).Invoke(ctx, map[string]any{"conversationName": "Default"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, int64(99), *exeCtx.ExeCfg.SectionID)

		// ConversationHistory
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetStaticConversationByTemplateID(ctx, vo.Draft, int64(9), int64(1), int64(1)).Return(&entity.StaticConversation{ConversationID: 50}, true, nil)
		mockMsg.EXPECT().GetLatestRunIDs(ctx, gomock.Any()).Return([]int64{11}, nil)
		mockMsg.EXPECT().GetMessagesByRunIDs(ctx, gomock.Any()).Return(&crossmessage.GetMessagesByRunIDsResponse{
			Messages: []*crossmessage.WfMessage{{Role: einoSchema.User, Text: ptr.Of("hi")}},
		}, nil)
		out, err = (&ConversationHistory{}).Invoke(ctx, map[string]any{"conversationName": "Default", "rounds": int64(2)})
		require.NoError(t, err)
		assert.Len(t, out["messageList"], 1)
	})
}

func TestMessageNodes_Invoke(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("CreateMessage EditMessage DeleteMessage MessageList", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockRepo := mockWorkflow.NewMockRepository(ctrl)
		mockConv := conversationmock.NewMockConversation(ctrl)
		mockMsg := messagemock.NewMockMessage(ctrl)
		mockRun := agentrunmock.NewMockAgentRun(ctrl)
		mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()
		mockey.Mock(crossmessage.DefaultSVC).Return(mockMsg).Build()
		mockey.Mock(crossagentrun.DefaultSVC).Return(mockRun).Build()

		exeCtx := appExeCtx(100)
		mockey.Mock(execute.GetExeCtx).To(func(context.Context) *execute.Context {
			return exeCtx
		}).Build()

		// CreateMessage (user)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetOrCreateStaticConversation(ctx, vo.Draft, gomock.Any(), gomock.Any()).Return(int64(50), int64(60), true, nil)
		mockRun.EXPECT().Create(ctx, gomock.Any()).Return(&agententity.RunRecordMeta{ID: 77}, nil)
		mockMsg.EXPECT().Create(ctx, gomock.Any()).Return(&msgmodel.Message{ID: 88}, nil)
		out, err := (&CreateMessage{}).Invoke(ctx, map[string]any{"conversationName": "Default", "role": "user", "content": "hi"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, int64(77), *exeCtx.ExeCfg.RoundID)

		// CreateMessage invalid role
		_, err = (&CreateMessage{}).Invoke(ctx, map[string]any{"conversationName": "Default", "role": "system", "content": "hi"})
		assert.Error(t, err)

		// EditMessage (same content short-circuit)
		mockMsg.EXPECT().GetMessageByID(ctx, int64(88)).Return(&msgmodel.Message{ID: 88, Content: "same"}, nil)
		out, err = (&EditMessage{}).Invoke(ctx, map[string]any{"conversationName": "Default", "messageId": "88", "newContent": "same"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// EditMessage (update dynamic)
		mockMsg.EXPECT().GetMessageByID(ctx, int64(88)).Return(&msgmodel.Message{ID: 88, Content: "old"}, nil)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(nil, false, nil)
		mockRepo.EXPECT().GetDynamicConversationByName(ctx, vo.Draft, int64(100), int64(1), int64(9), "dyn").Return(&entity.DynamicConversation{ConversationID: 55}, true, nil)
		mockMsg.EXPECT().Edit(ctx, gomock.Any()).Return(&msgmodel.Message{ID: 88}, nil)
		out, err = (&EditMessage{}).Invoke(ctx, map[string]any{"conversationName": "dyn", "messageId": "88", "newContent": "new"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// DeleteMessage (static)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetStaticConversationByTemplateID(ctx, vo.Draft, int64(9), int64(1), int64(1)).Return(&entity.StaticConversation{ConversationID: 50}, true, nil)
		mockMsg.EXPECT().Delete(ctx, gomock.Any()).Return(nil)
		out, err = (&DeleteMessage{}).Invoke(ctx, map[string]any{"conversationName": "Default", "messageId": "88"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// MessageList (both beforeId and afterId rejected; normal succeeds)
		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetStaticConversationByTemplateID(ctx, vo.Draft, int64(9), int64(1), int64(1)).Return(&entity.StaticConversation{ConversationID: 50}, true, nil)
		_, err = (&MessageList{}).Invoke(ctx, map[string]any{"conversationName": "Default", "beforeId": "1", "afterId": "2"})
		assert.Error(t, err)

		mockRepo.EXPECT().GetConversationTemplate(ctx, vo.Draft, gomock.Any()).Return(&entity.ConversationTemplate{TemplateID: 1}, true, nil)
		mockRepo.EXPECT().GetStaticConversationByTemplateID(ctx, vo.Draft, int64(9), int64(1), int64(1)).Return(&entity.StaticConversation{ConversationID: 50}, true, nil)
		mockMsg.EXPECT().MessageList(ctx, gomock.Any()).Return(&crossmessage.MessageListResponse{
			Messages: []*crossmessage.WfMessage{{ID: 1, Role: einoSchema.User, ContentType: "text", Text: ptr.Of("hello")}},
			FirstID:  "1",
			LastID:   "1",
			HasMore:  false,
		}, nil)
		out, err = (&MessageList{}).Invoke(ctx, map[string]any{"conversationName": "Default", "limit": int64(10)})
		require.NoError(t, err)
		assert.Len(t, out["messageList"], 1)

		// Agent scenario rejects non-Default conversation name
		exeCtx = &execute.Context{
			RootCtx: execute.RootCtx{
				ExeCfg: workflowModel.ExecuteConfig{
					AgentID:        ptr.Of(int64(200)),
					ConversationID: ptr.Of(int64(50)),
				},
			},
		}
		_, err = (&CreateConversation{}).Invoke(ctx, map[string]any{"conversationName": "x"})
		assert.Error(t, err)
		_, err = (&MessageList{}).Invoke(ctx, map[string]any{"conversationName": "Other"})
		assert.Error(t, err)
		_ = conventity.Conversation{}
	})
}

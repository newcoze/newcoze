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
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	"github.com/newcoze/newcoze/backend/crossdomain/message/messagemock"
	msgmodel "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	agententity "github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func wfExeCtx(spaceID, workflowID int64) *execute.Context {
	convID := int64(50)
	secID := int64(60)
	roundID := int64(70)
	return &execute.Context{
		RootCtx: execute.RootCtx{
			ExeCfg: workflowModel.ExecuteConfig{
				ID:             workflowID,
				SpaceID:        spaceID,
				Mode:           workflowModel.ExecuteModeDebug,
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

	cfgs := []func() error{
		func() error {
			c := &CreateConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &UpdateConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &DeleteConversationConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &ConversationListConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &ConversationHistoryConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &ClearConversationHistoryConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &CreateMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &EditMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &DeleteMessageConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
		func() error {
			c := &MessageListConfig{}
			ns, err := c.Adapt(ctx, n)
			if err != nil {
				return err
			}
			_, err = c.Build(ctx, ns)
			return err
		},
	}
	for _, fn := range cfgs {
		assert.NoError(t, fn())
	}
}

func TestConversationManagementNodes_Invoke(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("Create Update Delete List Clear History with conversationId", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockConv := conversationmock.NewMockConversation(ctrl)
		mockMsg := messagemock.NewMockMessage(ctrl)
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()
		mockey.Mock(crossmessage.DefaultSVC).Return(mockMsg).Build()

		exeCtx := wfExeCtx(10, 100)
		mockey.Mock(execute.GetExeCtx).To(func(context.Context) *execute.Context { return exeCtx }).Build()

		activeConv := &conventity.Conversation{
			ID: 50, SpaceID: 10, WorkflowID: 100, Env: "draft", SectionID: 60,
			Name: "old", Status: convmodel.ConversationStatusNormal,
		}

		// CreateConversation
		mockConv.EXPECT().CreateConversation(ctx, gomock.Any()).Return(&conventity.Conversation{ID: 51, SpaceID: 10, WorkflowID: 100, SectionID: 61}, nil)
		out, err := (&CreateConversation{}).Invoke(ctx, map[string]any{"conversationName": "my-conv"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, "51", out["conversationId"])

		// UpdateConversation
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockConv.EXPECT().Update(ctx, &conventity.UpdateMeta{ID: 50, Name: "new-name"}).Return(activeConv, nil)
		out, err = (&UpdateConversation{}).Invoke(ctx, map[string]any{"conversationId": "50", "newConversationName": "new-name"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, "50", out["conversationId"])

		// DeleteConversation
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockConv.EXPECT().Delete(ctx, int64(50)).Return(nil)
		out, err = (&DeleteConversation{}).Invoke(ctx, map[string]any{"conversationId": "50"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// ConversationList
		mockConv.EXPECT().List(ctx, gomock.Any()).Return([]*conventity.Conversation{activeConv}, false, nil)
		out, err = (&ConversationList{}).Invoke(ctx, nil)
		require.NoError(t, err)
		assert.Len(t, out["conversationList"], 1)

		// ClearConversationHistory
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockConv.EXPECT().ClearConversationHistory(ctx, &crossconversation.ClearConversationHistoryReq{ConversationID: 50}).
			Return(&conventity.NewConversationCtxResponse{SectionID: 99}, nil)
		out, err = (&ClearConversationHistory{}).Invoke(ctx, map[string]any{"conversationId": "50"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, int64(99), *exeCtx.ExeCfg.SectionID)

		// ConversationHistory
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockMsg.EXPECT().GetLatestRunIDs(ctx, gomock.Any()).Return([]int64{11}, nil)
		mockMsg.EXPECT().GetMessagesByRunIDs(ctx, gomock.Any()).Return(&crossmessage.GetMessagesByRunIDsResponse{
			Messages: []*crossmessage.WfMessage{{Role: einoSchema.User, Text: ptr.Of("hi")}},
		}, nil)
		out, err = (&ConversationHistory{}).Invoke(ctx, map[string]any{"conversationId": "50", "rounds": int64(2)})
		require.NoError(t, err)
		assert.Len(t, out["messageList"], 1)
	})
}

func TestMessageNodes_Invoke(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("CreateMessage EditMessage DeleteMessage MessageList with conversationId", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mockConv := conversationmock.NewMockConversation(ctrl)
		mockMsg := messagemock.NewMockMessage(ctrl)
		mockRun := agentrunmock.NewMockAgentRun(ctrl)
		mockey.Mock(crossconversation.DefaultSVC).Return(mockConv).Build()
		mockey.Mock(crossmessage.DefaultSVC).Return(mockMsg).Build()
		mockey.Mock(crossagentrun.DefaultSVC).Return(mockRun).Build()

		exeCtx := wfExeCtx(10, 100)
		mockey.Mock(execute.GetExeCtx).To(func(context.Context) *execute.Context { return exeCtx }).Build()

		activeConv := &conventity.Conversation{
			ID: 50, SpaceID: 10, WorkflowID: 100, Env: "draft", SectionID: 60,
			Status: convmodel.ConversationStatusNormal,
		}

		// CreateMessage (user)
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockRun.EXPECT().Create(ctx, gomock.Any()).Return(&agententity.RunRecordMeta{ID: 77}, nil)
		mockMsg.EXPECT().Create(ctx, gomock.Any()).Return(&msgmodel.Message{ID: 88}, nil)
		out, err := (&CreateMessage{}).Invoke(ctx, map[string]any{"conversationId": "50", "role": "user", "content": "hi"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])
		assert.Equal(t, int64(77), *exeCtx.ExeCfg.RoundID)

		// CreateMessage invalid role
		_, err = (&CreateMessage{}).Invoke(ctx, map[string]any{"conversationId": "50", "role": "system", "content": "hi"})
		assert.Error(t, err)

		// EditMessage
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockMsg.EXPECT().GetMessageByID(ctx, int64(88)).Return(&msgmodel.Message{ID: 88, ConversationID: 50, Content: "old"}, nil)
		mockMsg.EXPECT().Edit(ctx, gomock.Any()).Return(&msgmodel.Message{ID: 88}, nil)
		out, err = (&EditMessage{}).Invoke(ctx, map[string]any{"conversationId": "50", "messageId": "88", "newContent": "new"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// DeleteMessage
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockMsg.EXPECT().Delete(ctx, gomock.Any()).Return(nil)
		out, err = (&DeleteMessage{}).Invoke(ctx, map[string]any{"conversationId": "50", "messageId": "88"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		// MessageList (rejects both beforeId and afterId)
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		_, err = (&MessageList{}).Invoke(ctx, map[string]any{"conversationId": "50", "beforeId": "1", "afterId": "2"})
		assert.Error(t, err)

		// MessageList success
		mockConv.EXPECT().GetByID(ctx, int64(50)).Return(activeConv, nil)
		mockMsg.EXPECT().MessageList(ctx, gomock.Any()).Return(&crossmessage.MessageListResponse{
			Messages: []*crossmessage.WfMessage{{ID: 1, Role: einoSchema.User, ContentType: "text", Text: ptr.Of("hello")}},
			FirstID:  "1",
			LastID:   "1",
			HasMore:  false,
		}, nil)
		out, err = (&MessageList{}).Invoke(ctx, map[string]any{"conversationId": "50", "limit": int64(10)})
		require.NoError(t, err)
		assert.Len(t, out["messageList"], 1)
	})
}

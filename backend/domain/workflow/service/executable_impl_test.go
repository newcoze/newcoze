/*
 * Copyright 2025 coze-dev Authors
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
	"errors"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/crossdomain/conversation/conversationmock"
	convmodel "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	messagemock "github.com/newcoze/newcoze/backend/crossdomain/message/messagemock"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	conventity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	mock_workflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestImpl_handleHistory(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t, gomock.WithOverridableExpectations())
	defer ctrl.Finish()

	mockMessage := messagemock.NewMockMessage(ctrl)
	crossmessage.SetDefaultSVC(mockMessage)
	mockConv := conversationmock.NewMockConversation(ctrl)
	crossconversation.SetDefaultSVC(mockConv)

	tests := []struct {
		name            string
		setupMock       func(msgSvc *messagemock.MockMessage, convSvc *conversationmock.MockConversation)
		config          *workflowModel.ExecuteConfig
		input           map[string]any
		historyRounds   int64
		shouldFetch     bool
		expectErr       bool
		expectedHistory []*crossmessage.WfMessage
	}{
		{
			name:          "historyRounds is zero",
			historyRounds: 0,
			shouldFetch:   true,
			config:        &workflowModel.ExecuteConfig{ID: 10, SpaceID: 1},
			setupMock:     func(*messagemock.MockMessage, *conversationmock.MockConversation) {},
			expectErr:     false,
		},
		{
			name:          "shouldFetch is false",
			historyRounds: 5,
			shouldFetch:   false,
			config: &workflowModel.ExecuteConfig{
				ID:             10,
				SpaceID:        1,
				ConversationID: ptr.Of(int64(100)),
				SectionID:      ptr.Of(int64(101)),
			},
			setupMock: func(msgSvc *messagemock.MockMessage, _ *conversationmock.MockConversation) {
				msgSvc.EXPECT().GetLatestRunIDs(gomock.Any(), gomock.Any()).Return([]int64{1, 2}, nil).Times(1)
				msgSvc.EXPECT().GetMessagesByRunIDs(gomock.Any(), gomock.Any()).Return(&crossmessage.GetMessagesByRunIDsResponse{
					Messages:       []*crossmessage.WfMessage{{ID: 1}},
					SchemaMessages: []*schema.Message{{Role: schema.User, Content: "123"}},
				}, nil).Times(1)
			},
			expectErr:       false,
			expectedHistory: []*crossmessage.WfMessage{{ID: 1}},
		},
		{
			name:          "fetch conversation by CONVERSATION_ID - exists",
			historyRounds: 3,
			shouldFetch:   true,
			config:        &workflowModel.ExecuteConfig{ID: 10, SpaceID: 1},
			input:         map[string]any{"CONVERSATION_ID": "200"},
			setupMock: func(msgSvc *messagemock.MockMessage, convSvc *conversationmock.MockConversation) {
				convSvc.EXPECT().GetByID(gomock.Any(), int64(200)).Return(&conventity.Conversation{
					ID: 200, SpaceID: 1, WorkflowID: 10, SectionID: 201, Status: convmodel.ConversationStatusNormal,
				}, nil).Times(1)
				msgSvc.EXPECT().GetLatestRunIDs(gomock.Any(), gomock.Any()).Return([]int64{3, 4}, nil).Times(1)
				msgSvc.EXPECT().GetMessagesByRunIDs(gomock.Any(), gomock.Any()).Return(&crossmessage.GetMessagesByRunIDsResponse{
					Messages: []*crossmessage.WfMessage{{ID: 2}},
				}, nil).Times(1)
			},
			expectErr:       false,
			expectedHistory: []*crossmessage.WfMessage{{ID: 2}},
		},
		{
			name:          "input with wrong type for CONVERSATION_ID",
			historyRounds: 5,
			shouldFetch:   true,
			config:        &workflowModel.ExecuteConfig{ID: 10, SpaceID: 1},
			input:         map[string]any{"CONVERSATION_ID": 12345},
			setupMock:     func(*messagemock.MockMessage, *conversationmock.MockConversation) {},
			expectErr:     true,
		},
		{
			name:          "GetByID returns error",
			historyRounds: 5,
			shouldFetch:   true,
			config:        &workflowModel.ExecuteConfig{ID: 10, SpaceID: 1},
			input:         map[string]any{"CONVERSATION_ID": "404"},
			setupMock: func(_ *messagemock.MockMessage, convSvc *conversationmock.MockConversation) {
				convSvc.EXPECT().GetByID(gomock.Any(), int64(404)).Return(nil, errors.New("db error")).Times(1)
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := mock_workflow.NewMockRepository(ctrl)
			testImpl := &impl{repo: mockRepo}

			tt.setupMock(mockMessage, mockConv)

			err := testImpl.handleHistory(ctx, tt.config, tt.input, tt.historyRounds, tt.shouldFetch)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.expectedHistory != nil {
					assert.Equal(t, tt.expectedHistory, tt.config.ConversationHistory)
				}
			}
		})
	}
}

func TestImpl_prefetchChatHistory(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t, gomock.WithOverridableExpectations())
	defer ctrl.Finish()

	mockMessage := messagemock.NewMockMessage(ctrl)
	crossmessage.SetDefaultSVC(mockMessage)

	tests := []struct {
		name          string
		setupMock     func(msgSvc *messagemock.MockMessage)
		config        workflowModel.ExecuteConfig
		historyRounds int64
		expectErr     bool
	}{
		{
			name:          "SectionID is nil",
			config:        workflowModel.ExecuteConfig{ID: 10, ConversationID: ptr.Of(int64(100))},
			historyRounds: 5,
			setupMock:     func(*messagemock.MockMessage) {},
			expectErr:     false,
		},
		{
			name:          "ConversationID is nil",
			config:        workflowModel.ExecuteConfig{ID: 10, SectionID: ptr.Of(int64(101))},
			historyRounds: 5,
			setupMock:     func(*messagemock.MockMessage) {},
			expectErr:     false,
		},
		{
			name: "GetLatestRunIDs returns error",
			config: workflowModel.ExecuteConfig{
				ID:             10,
				ConversationID: ptr.Of(int64(100)),
				SectionID:      ptr.Of(int64(101)),
			},
			historyRounds: 5,
			setupMock: func(msgSvc *messagemock.MockMessage) {
				msgSvc.EXPECT().GetLatestRunIDs(gomock.Any(), gomock.Any()).Return(nil, errors.New("db error"))
			},
			expectErr: true,
		},
		{
			name: "GetMessagesByRunIDs returns error",
			config: workflowModel.ExecuteConfig{
				ID:             10,
				ConversationID: ptr.Of(int64(100)),
				SectionID:      ptr.Of(int64(101)),
			},
			historyRounds: 5,
			setupMock: func(msgSvc *messagemock.MockMessage) {
				msgSvc.EXPECT().GetLatestRunIDs(gomock.Any(), gomock.Any()).Return([]int64{1, 2, 3}, nil)
				msgSvc.EXPECT().GetMessagesByRunIDs(gomock.Any(), gomock.Any()).Return(nil, errors.New("db error"))
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testImpl := &impl{}
			tt.setupMock(mockMessage)
			_, _, err := testImpl.prefetchChatHistory(ctx, tt.config, tt.historyRounds)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

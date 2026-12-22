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

package message

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	message "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/message/entity"
	"github.com/newcoze/newcoze/backend/domain/conversation/message/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/message/repository"
	mock "github.com/newcoze/newcoze/backend/internal/mock/infra/idgen"
	"github.com/newcoze/newcoze/backend/internal/mock/infra/orm"
)

func TestListMessage(t *testing.T) {
	ctx := context.Background()

	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Message{}).
		AddRows(
			&model.Message{ID: 1, ConversationID: 1, SpaceID: 10, WorkflowID: 20},
			&model.Message{ID: 2, ConversationID: 1, SpaceID: 10, WorkflowID: 20},
		)

	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{
		MessageRepo: repository.NewMessageRepo(mockDB, nil),
	}

	resp, err := NewService(components).List(ctx, &entity.ListMeta{
		ConversationID: 1,
		Limit:          1,
	})
	assert.NoError(t, err)
	assert.Len(t, resp.Messages, 0)
}

func TestCreateMessage(t *testing.T) {
	ctx := context.Background()

	ctrl := gomock.NewController(t)
	idGen := mock.NewMockIDGenerator(ctrl)
	idGen.EXPECT().GenID(gomock.Any()).DoAndReturn(func(_ context.Context) (int64, error) {
		return time.Now().UnixNano(), nil
	}).AnyTimes()
	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Message{})
	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{
		MessageRepo: repository.NewMessageRepo(mockDB, idGen),
	}
	content := []*message.InputMetaData{
		{Type: message.InputTypeText, Text: "解析图片中的内容"},
		{Type: message.InputTypeImage, FileData: []*message.FileData{{Url: "https://xxxxx.xxxx/image", Name: "test_img"}}},
		{Type: message.InputTypeFile, FileData: []*message.FileData{{Url: "https://xxxxx.xxxx/file", Name: "test_file"}}},
	}
	service := NewService(components)
	insert := &entity.Message{
		ID:             7498710126354759680,
		SpaceID:        10,
		WorkflowID:     7366055842027922437,
		ConversationID: 7496795464885338112,
		RunID:          7498710102375923712,
		Content:        "你是谁？",
		MultiContent:   content,
		Role:           schema.Assistant,
		MessageType:    message.MessageTypeFunctionCall,
		SectionID:      7496795464897921024,
		ModelContent:   "{\"role\":\"tool\",\"content\":\"tool call\"}",
		ContentType:    message.ContentTypeMix,
	}
	resp, err := service.Create(ctx, insert)
	assert.NoError(t, err)
	assert.Equal(t, int64(7366055842027922437), resp.WorkflowID)
	assert.Equal(t, "你是谁？", resp.Content)
}

func TestEditMessage(t *testing.T) {
	ctx := context.Background()
	mockDBGen := orm.NewMockDB()
	ext, _ := json.Marshal(map[string]string{"test": "test"})
	mockDBGen.AddTable(&model.Message{}).
		AddRows(
			&model.Message{ID: 1, ConversationID: 1, SpaceID: 10, WorkflowID: 20, Role: string(schema.User), RunID: 123},
			&model.Message{ID: 2, ConversationID: 1, SpaceID: 10, WorkflowID: 20, Role: string(schema.User), RunID: 124, Ext: string(ext)},
		)

	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{
		MessageRepo: repository.NewMessageRepo(mockDB, nil),
	}

	_, err = NewService(components).Edit(ctx, &entity.Message{
		ID:      2,
		Content: "test edit message",
		Ext:     map[string]string{"newext": "true"},
	})
	assert.NoError(t, err)

	msg, err := NewService(components).GetByID(ctx, 2)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), msg.ID)
	assert.Equal(t, "test edit message", msg.Content)
	var modelContent *schema.Message
	assert.NoError(t, json.Unmarshal([]byte(msg.ModelContent), &modelContent))
	assert.Equal(t, "test edit message", modelContent.Content)
	assert.Equal(t, "true", msg.Ext["newext"])
}

func TestListWithoutPair(t *testing.T) {
	ctx := context.Background()
	t.Run("success_with_messages", func(t *testing.T) {
		mockDBGen := orm.NewMockDB()
		mockDBGen.AddTable(&model.Message{}).
			AddRows(
				&model.Message{
					ID: 1, ConversationID: 100, SpaceID: 10, WorkflowID: 20, RunID: 200,
					Content: "Hello", MessageType: string(message.MessageTypeAnswer), Status: 1,
					CreatedAt: time.Now().UnixMilli(),
				},
				&model.Message{
					ID: 2, ConversationID: 100, SpaceID: 10, WorkflowID: 20, RunID: 201,
					Content: "World", MessageType: string(message.MessageTypeAnswer), Status: 1,
					CreatedAt: time.Now().UnixMilli(),
				},
			)

		mockDB, err := mockDBGen.DB()
		assert.NoError(t, err)

		components := &Components{MessageRepo: repository.NewMessageRepo(mockDB, nil)}
		resp, err := NewService(components).ListWithoutPair(ctx, &entity.ListMeta{
			ConversationID: 100,
			Limit:          10,
			Direction:      entity.ScrollPageDirectionNext,
		})
		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.False(t, resp.HasMore)
		assert.Len(t, resp.Messages, 2)
	})

	t.Run("empty_result", func(t *testing.T) {
		mockDBGen := orm.NewMockDB()
		mockDBGen.AddTable(&model.Message{})
		mockDB, err := mockDBGen.DB()
		assert.NoError(t, err)

		components := &Components{MessageRepo: repository.NewMessageRepo(mockDB, nil)}
		resp, err := NewService(components).ListWithoutPair(ctx, &entity.ListMeta{
			ConversationID: 999,
			Limit:          10,
			Direction:      entity.ScrollPageDirectionNext,
		})
		assert.NoError(t, err)
		assert.Len(t, resp.Messages, 0)
	})

	t.Run("pagination_has_more", func(t *testing.T) {
		mockDBGen := orm.NewMockDB()
		mockDBGen.AddTable(&model.Message{}).
			AddRows(
				&model.Message{ID: 1, ConversationID: 100, RunID: 200, Content: "M1", MessageType: string(message.MessageTypeAnswer), Status: 1, CreatedAt: time.Now().UnixMilli() - 3000},
				&model.Message{ID: 2, ConversationID: 100, RunID: 201, Content: "M2", MessageType: string(message.MessageTypeAnswer), Status: 1, CreatedAt: time.Now().UnixMilli() - 2000},
				&model.Message{ID: 3, ConversationID: 100, RunID: 202, Content: "M3", MessageType: string(message.MessageTypeAnswer), Status: 1, CreatedAt: time.Now().UnixMilli() - 1000},
			)
		mockDB, err := mockDBGen.DB()
		assert.NoError(t, err)

		components := &Components{MessageRepo: repository.NewMessageRepo(mockDB, nil)}
		resp, err := NewService(components).ListWithoutPair(ctx, &entity.ListMeta{
			ConversationID: 100,
			Limit:          2,
			Direction:      entity.ScrollPageDirectionNext,
		})
		assert.NoError(t, err)
		assert.True(t, resp.HasMore)
		assert.Len(t, resp.Messages, 2)
	})
}

func TestBatchCreate(t *testing.T) {
	ctx := context.Background()
	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Message{})
	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{MessageRepo: repository.NewMessageRepo(mockDB, nil)}
	inputMsgs := []*entity.Message{
		{ID: 1, SpaceID: 10, WorkflowID: 300, ConversationID: 100, RunID: 200, Content: "Hello World", Role: schema.User, ContentType: message.ContentTypeText, MessageType: message.MessageTypeQuestion, Status: message.MessageStatusAvailable},
		{ID: 2, SpaceID: 10, WorkflowID: 300, ConversationID: 100, RunID: 200, Content: "Hello World", Role: schema.Assistant, ContentType: message.ContentTypeText, MessageType: message.MessageTypeQuestion, Status: message.MessageStatusAvailable},
	}

	result, err := NewService(components).BatchCreate(ctx, inputMsgs)
	assert.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, inputMsgs[1].ID, result[1].ID)
}

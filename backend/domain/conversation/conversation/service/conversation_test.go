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

package conversation

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	conversation "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/repository"
	mock "github.com/newcoze/newcoze/backend/internal/mock/infra/idgen"
	"github.com/newcoze/newcoze/backend/internal/mock/infra/orm"
)

func TestCreateConversation(t *testing.T) {
	ctx := context.Background()

	ctrl := gomock.NewController(t)
	idGen := mock.NewMockIDGenerator(ctrl)
	idGen.EXPECT().GenMultiIDs(gomock.Any(), 2).Return([]int64{1, 2}, nil).AnyTimes()

	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Conversation{})
	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{
		ConversationRepo: repository.NewConversationRepo(mockDB, idGen),
	}

	createData, err := NewService(components).Create(ctx, &entity.CreateMeta{
		SpaceID:    10,
		WorkflowID: 100000,
		Env:        "online",
		Name:       "session-1",
		Ext:        "debug ext9999",
	})
	assert.NoError(t, err)
	assert.NotNil(t, createData)
	assert.Equal(t, int64(100000), createData.WorkflowID)
	assert.Equal(t, "debug ext9999", createData.Ext)
}

func TestGetById(t *testing.T) {
	ctx := context.Background()

	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Conversation{}).
		AddRows(&model.Conversation{
			ID:         7494574457319587840,
			SpaceID:    10,
			WorkflowID: 8888,
			Env:        "online",
			SectionID:  100001,
			Ext:        "debug ext1111",
		})

	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)
	ctrl := gomock.NewController(t)
	idGen := mock.NewMockIDGenerator(ctrl)
	idGen.EXPECT().GenID(gomock.Any()).Return(time.Now().UnixMilli(), nil).AnyTimes()

	components := &Components{
		ConversationRepo: repository.NewConversationRepo(mockDB, idGen),
	}

	cd, err := NewService(components).GetByID(ctx, 7494574457319587840)
	assert.NoError(t, err)
	assert.Equal(t, "debug ext1111", cd.Ext)
	assert.Equal(t, int64(8888), cd.WorkflowID)
}

func TestNewConversationCtx(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	idGen := mock.NewMockIDGenerator(ctrl)
	idGen.EXPECT().GenID(gomock.Any()).Return(int64(123456), nil).Times(1)
	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Conversation{}).
		AddRows(&model.Conversation{
			ID:         7494574457319587840,
			SpaceID:    10,
			WorkflowID: 8888,
			Env:        "online",
			SectionID:  100001,
		})
	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)

	components := &Components{
		ConversationRepo: repository.NewConversationRepo(mockDB, idGen),
	}
	res, err := NewService(components).NewConversationCtx(ctx, &entity.NewConversationCtxRequest{
		ID: 7494574457319587840,
	})
	assert.NoError(t, err)
	assert.Equal(t, int64(123456), res.SectionID)
}

func TestConversationImpl_Delete(t *testing.T) {
	ctx := context.Background()
	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.Conversation{}).
		AddRows(&model.Conversation{
			ID:         7494574457319587840,
			SpaceID:    10,
			WorkflowID: 9999,
			Env:        "online",
			SectionID:  100001,
			Status:     int32(conversation.ConversationStatusNormal),
		})

	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)
	components := &Components{
		ConversationRepo: repository.NewConversationRepo(mockDB, nil),
	}
	err = NewService(components).Delete(ctx, 7494574457319587840)
	assert.NoError(t, err)

	currentConversation, err := NewService(components).GetByID(ctx, 7494574457319587840)
	assert.NoError(t, err)
	assert.NotNil(t, currentConversation)
	assert.Equal(t, conversation.ConversationStatusDeleted, currentConversation.Status)
}

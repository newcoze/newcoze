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

package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	messageentity "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	crossupload "github.com/newcoze/newcoze/backend/crossdomain/upload"
	"github.com/newcoze/newcoze/backend/crossdomain/upload/uploadmock"
	uploadentity "github.com/newcoze/newcoze/backend/domain/upload/entity"
	"github.com/newcoze/newcoze/backend/domain/upload/service"
)

func TestChatMessageToUserInput(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUpload := uploadmock.NewMockUploader(ctrl)
	crossupload.SetDefaultSVC(mockUpload)

	tests := []struct {
		name      string
		msg       *OpenAPIChatMessage
		setupMock func()
		expected  string
		expectErr bool
	}{
		{
			name:      "text content",
			msg:       &OpenAPIChatMessage{ContentType: "text", Content: "hello"},
			setupMock: func() {},
			expected:  "hello",
		},
		{
			name:      "default empty content_type treated as text",
			msg:       &OpenAPIChatMessage{Content: "hello default"},
			setupMock: func() {},
			expected:  "hello default",
		},
		{
			name:      "object_string with text and file_url",
			msg:       &OpenAPIChatMessage{ContentType: "object_string", Content: `[{"type":"text","text":"look"},{"type":"image","file_url":"https://example.com/a.png"}]`},
			setupMock: func() {},
			expected:  "look,https://example.com/a.png",
		},
		{
			name: "object_string with file_id in same space",
			msg:  &OpenAPIChatMessage{ContentType: "object_string", Content: `[{"type":"file","file_id":"123"}]`},
			setupMock: func() {
				mockUpload.EXPECT().GetFile(gomock.Any(), &service.GetFileRequest{ID: 123}).Return(&service.GetFileResponse{
					File: &uploadentity.File{SpaceID: 10, Url: "https://example.com/file"},
				}, nil)
			},
			expected: "https://example.com/file",
		},
		{
			name: "object_string with file_id in different space rejected",
			msg:  &OpenAPIChatMessage{ContentType: "object_string", Content: `[{"type":"file","file_id":"124"}]`},
			setupMock: func() {
				mockUpload.EXPECT().GetFile(gomock.Any(), &service.GetFileRequest{ID: 124}).Return(&service.GetFileResponse{
					File: &uploadentity.File{SpaceID: 999, Url: "https://example.com/other"},
				}, nil)
			},
			expectErr: true,
		},
		{
			name: "get file error",
			msg:  &OpenAPIChatMessage{ContentType: "object_string", Content: `[{"type":"file","file_id":"123"}]`},
			setupMock: func() {
				mockUpload.EXPECT().GetFile(gomock.Any(), &service.GetFileRequest{ID: 123}).Return(nil, errors.New("get file error"))
			},
			expectErr: true,
		},
		{
			name:      "invalid content_type",
			msg:       &OpenAPIChatMessage{ContentType: "invalid", Content: "x"},
			setupMock: func() {},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupMock()
			got, err := chatMessageToUserInput(ctx, 10, tt.msg)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expected, got)
			}
		})
	}
}

func TestChatMessageToConvAndSchemaMessage(t *testing.T) {
	ctx := context.Background()

	convMsg, err := chatMessageToConvMessage(ctx, 10, 20, 30, 40, 50, 60, &OpenAPIChatMessage{
		Content:     "hi",
		ContentType: "text",
		MetaData:    map[string]string{"k": "v"},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(10), convMsg.SpaceID)
	assert.Equal(t, int64(20), convMsg.WorkflowID)
	assert.Equal(t, int64(30), convMsg.ConversationID)
	assert.Equal(t, messageentity.ContentTypeText, convMsg.ContentType)
	assert.Equal(t, "v", convMsg.Ext["k"])

	scMsg, err := chatMessageToSchemaMessage(ctx, 10, &OpenAPIChatMessage{
		ContentType: "object_string",
		Content:     `[{"type":"text","text":"describe"},{"type":"image","file_url":"https://img.test/1.png"}]`,
	})
	require.NoError(t, err)
	assert.Equal(t, schema.User, scMsg.Role)
	require.Len(t, scMsg.MultiContent, 2)
	assert.Equal(t, schema.ChatMessagePartTypeText, scMsg.MultiContent[0].Type)
	assert.Equal(t, schema.ChatMessagePartTypeImageURL, scMsg.MultiContent[1].Type)
	assert.Equal(t, "https://img.test/1.png", scMsg.MultiContent[1].ImageURL.URL)
}

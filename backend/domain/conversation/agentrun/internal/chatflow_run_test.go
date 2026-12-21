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

package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"

	message "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/agentrun/entity"
)

func TestConcatWfInput(t *testing.T) {
	rt := &AgentRuntime{
		RunMeta: &entity.AgentRunMeta{
			Content: []*message.InputMetaData{
				{
					Type: message.InputTypeText,
					Text: "hello",
				},
				{
					Type: message.InputTypeText,
					Text: "world",
				},
				{
					Type: message.InputTypeFile,
					FileData: []*message.FileData{
						{Url: "https://example.com/a.png"},
					},
				},
			},
		},
	}
	assert.Equal(t, "hello,world,https://example.com/a.png", concatWfInput(rt))

	empty := &AgentRuntime{RunMeta: &entity.AgentRunMeta{}}
	assert.Equal(t, "", concatWfInput(empty))
}

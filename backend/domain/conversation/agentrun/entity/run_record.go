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

package entity

import (
	agentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/agentrun/internal/dal/model"
)

type RunRecord = model.RunRecord

type RunRecordMeta struct {
	ID             int64           `json:"id"`
	SpaceID        int64           `json:"space_id"`
	WorkflowID     int64           `json:"workflow_id"`
	ConversationID int64           `json:"conversation_id"`
	SectionID      int64           `json:"section_id"`
	ApiKeyID       int64           `json:"api_key_id"`
	Status         RunStatus       `json:"status"`
	Error          *RunError       `json:"error"`
	Usage          *agentrun.Usage `json:"usage"`
	Ext            string          `json:"ext"`
	CreatedAt      int64           `json:"created_at"`
	UpdatedAt      int64           `json:"updated_at"`
	ChatRequest    *string         `json:"chat_message"`
	CompletedAt    int64           `json:"completed_at"`
	FailedAt       int64           `json:"failed_at"`
}

type RunError struct {
	Code int64  `json:"code"`
	Msg  string `json:"msg"`
}

type Tool = agentrun.Tool

type AgentRunMeta struct {
	SpaceID        int64             `json:"space_id"`
	WorkflowID     int64             `json:"workflow_id"`
	ConversationID int64             `json:"conversation_id"`
	SectionID      int64             `json:"section_id"`
	ApiKeyID       int64             `json:"api_key_id"`
	Ext            map[string]string `json:"ext"`
	IsDraft        bool              `json:"is_draft"`
}

type UpdateMeta struct {
	Status      RunStatus
	LastError   *RunError
	Usage       *agentrun.Usage
	UpdatedAt   int64
	CompletedAt int64
	FailedAt    int64
}

type ListRunRecordMeta struct {
	SpaceID        int64  `json:"space_id"`
	WorkflowID     int64  `json:"workflow_id"`
	ConversationID int64  `json:"conversation_id"`
	SectionID      int64  `json:"section_id"`
	Limit          int32  `json:"limit"`
	OrderBy        string `json:"order_by"` // desc asc
	BeforeID       int64  `json:"before_id"`
	AfterID        int64  `json:"after_id"`
}

type CancelRunMeta struct {
	ConversationID int64 `json:"conversation_id"`
	RunID          int64 `json:"run_id"`
}

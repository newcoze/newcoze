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
	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/api/model/conversation/common"
	message2 "github.com/newcoze/newcoze/backend/api/model/conversation/message"
	agentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun/model"
	message "github.com/newcoze/newcoze/backend/crossdomain/message/model"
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
	CreatorID      int64           `json:"creator_id"`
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

type ChunkRunItem = RunRecordMeta

type ChunkMessageItem struct {
	ID               int64                    `json:"id"`
	SpaceID          int64                    `json:"space_id"`
	WorkflowID       int64                    `json:"workflow_id"`
	ConversationID   int64                    `json:"conversation_id"`
	SectionID        int64                    `json:"section_id"`
	RunID            int64                    `json:"run_id"`
	Role             RoleType                 `json:"role"`
	Type             message.MessageType      `json:"type"`
	Content          string                   `json:"content"`
	ContentType      message.ContentType      `json:"content_type"`
	MessageType      message.MessageType      `json:"message_type"`
	ReplyID          int64                    `json:"reply_id"`
	Ext              map[string]string        `json:"ext"`
	ReasoningContent *string                  `json:"reasoning_content"`
	Index            int64                    `json:"index"`
	RequiredAction   *message2.RequiredAction `json:"required_action"`
	SeqID            int64                    `json:"seq_id"`
	CreatedAt        int64                    `json:"created_at"`
	UpdatedAt        int64                    `json:"updated_at"`
	IsFinish         bool                     `json:"is_finish"`
}

type RunError struct {
	Code int64  `json:"code"`
	Msg  string `json:"msg"`
}

type Tool = agentrun.Tool

type AnswerFinshContent struct {
	MsgType  MessageSubType `json:"msg_type"`
	Data     string         `json:"data"`
	FromUnit string         `json:"from_unit"`
}

type Data struct {
	FinishReason int32  `json:"finish_reason"`
	FinData      string `json:"fin_data"`
}

type MetaInfo struct {
	Type MetaType `json:"type"`
	Info string   `json:"info"`
}

type InterruptInfo struct {
	InterruptType     EventType `json:"interrupt_type"`
	InterruptID       string    `json:"interrupt_id"`
	ToolCallID        string    `json:"tool_call_id,omitempty"`
	ChatflowInterrupt any       `json:"chatflow_interrupt,omitempty"`
}

type AgentRunMeta struct {
	SpaceID            int64                    `json:"space_id"`
	WorkflowID         int64                    `json:"workflow_id"`
	ConversationID     int64                    `json:"conversation_id"`
	SectionID          int64                    `json:"section_id"`
	CreatorID          int64                    `json:"creator_id"`
	ApiKeyID           int64                    `json:"api_key_id"`
	Scene              common.Scene             `json:"scene"`
	Name               string                   `json:"name"`
	ContentType        message.ContentType      `json:"content_type"`
	Content            []*message.InputMetaData `json:"content"`
	DisplayContent     string                   `json:"display_content"`
	Ext                map[string]string        `json:"ext"`
	AdditionalMessages []*AdditionalMessage     `json:"additional_messages"`
	ChatflowParameters map[string]any           `json:"chatflow_parameters"`
	HistoryRounds      int32                    `json:"history_rounds,omitempty"`
	IsDraft            bool                     `json:"is_draft"`
}

type AdditionalMessage struct {
	Role        schema.RoleType          `json:"role"`
	Type        message.MessageType      `json:"type"`
	Content     []*message.InputMetaData `json:"content"`
	ContentType message.ContentType      `json:"content_type"`
	Name        *string                  `json:"name"`
	Meta        map[string]string        `json:"meta"`
}

type UpdateMeta struct {
	Status      RunStatus
	LastError   *RunError
	Usage       *agentrun.Usage
	UpdatedAt   int64
	CompletedAt int64
	FailedAt    int64
}

type AgentRunResponse struct {
	Event            RunEvent          `json:"event"`
	ChunkRunItem     *ChunkRunItem     `json:"run_record_item"`
	ChunkMessageItem *ChunkMessageItem `json:"message_item"`
	Error            *RunError         `json:"error"`
}

type AgentRespEvent struct {
	EventType    message.MessageType
	ModelAnswer  *schema.StreamReader[*schema.Message]
	ToolsMessage []*schema.Message
	FuncCall     *schema.Message
	Suggest      *schema.Message
	Knowledge    []*schema.Document
	Interrupt    *InterruptInfo
	Err          error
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

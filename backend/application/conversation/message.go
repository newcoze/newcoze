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
	"encoding/json"
	"strconv"

	"github.com/newcoze/newcoze/backend/api/model/conversation/message"
	"github.com/newcoze/newcoze/backend/api/model/conversation/run"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	model "github.com/newcoze/newcoze/backend/crossdomain/message/model"
	convEntity "github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/conversation/message/entity"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func (c *ConversationApplicationService) GetMessageList(ctx context.Context, mr *message.GetMessageListRequest) (*message.GetMessageListResponse, error) {
	userID := ctxutil.GetUIDFromCtx(ctx)
	if userID == nil {
		return nil, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", "session required"))
	}

	if mr.ConversationID == "" {
		return nil, errorx.New(errno.ErrConversationInvalidParamCode, errorx.KV("msg", "conversation_id is required"))
	}
	convID, err := strconv.ParseInt(mr.ConversationID, 10, 64)
	if err != nil || convID <= 0 {
		return nil, errorx.New(errno.ErrConversationInvalidParamCode, errorx.KV("msg", "invalid conversation_id"))
	}

	currentConversation, err := c.ConversationDomainSVC.GetByID(ctx, convID)
	if err != nil {
		return nil, err
	}
	if currentConversation == nil {
		return nil, errorx.New(errno.ErrConversationNotFound)
	}
	if err = permission.RequireSpaceRole(ctx, currentConversation.SpaceID, *userID, permission.ActionRead); err != nil {
		return nil, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", err.Error()))
	}

	cursor, err := strconv.ParseInt(mr.Cursor, 10, 64)
	if err != nil {
		return nil, err
	}

	mListMessages, err := c.MessageDomainSVC.List(ctx, &entity.ListMeta{
		SpaceID:        currentConversation.SpaceID,
		WorkflowID:     currentConversation.WorkflowID,
		ConversationID: currentConversation.ID,
		Limit:          int(mr.Count),
		Cursor:         cursor,
		Direction:      loadDirectionToScrollDirection(mr.LoadDirection),
	})
	if err != nil {
		return nil, err
	}

	resp := c.buildMessageListResponse(ctx, mListMessages, currentConversation)
	resp.ParticipantInfoMap = map[string]*message.MsgParticipantInfo{}
	return resp, nil
}

func loadDirectionToScrollDirection(direction *message.LoadDirection) entity.ScrollPageDirection {
	if direction != nil && *direction == message.LoadDirection_Next {
		return entity.ScrollPageDirectionNext
	}
	return entity.ScrollPageDirectionPrev
}

func (c *ConversationApplicationService) buildMessageListResponse(ctx context.Context, mListMessages *entity.ListResult, currentConversation *convEntity.Conversation) *message.GetMessageListResponse {
	var messages []*message.ChatMessage
	runToQuestionIDMap := make(map[int64]int64)

	for _, mMessage := range mListMessages.Messages {
		if mMessage.MessageType == model.MessageTypeQuestion {
			runToQuestionIDMap[mMessage.RunID] = mMessage.ID
		}
	}

	for _, mMessage := range mListMessages.Messages {
		messages = append(messages, c.buildDomainMsg2VOMessage(ctx, mMessage, runToQuestionIDMap))
	}

	resp := &message.GetMessageListResponse{
		MessageList:             messages,
		Cursor:                  strconv.FormatInt(mListMessages.PrevCursor, 10),
		NextCursor:              strconv.FormatInt(mListMessages.NextCursor, 10),
		ConversationID:          strconv.FormatInt(currentConversation.ID, 10),
		LastSectionID:           ptr.Of(strconv.FormatInt(currentConversation.SectionID, 10)),
		ConnectorConversationID: strconv.FormatInt(currentConversation.ID, 10),
	}

	if mListMessages.Direction == entity.ScrollPageDirectionPrev {
		resp.Hasmore = mListMessages.HasMore
	} else {
		resp.NextHasMore = mListMessages.HasMore
	}

	return resp
}

func (c *ConversationApplicationService) buildDomainMsg2VOMessage(ctx context.Context, dm *entity.Message, runToQuestionIDMap map[int64]int64) *message.ChatMessage {
	cm := &message.ChatMessage{
		MessageID:        strconv.FormatInt(dm.ID, 10),
		Role:             string(dm.Role),
		Type:             string(dm.MessageType),
		Content:          dm.Content,
		ContentType:      string(dm.ContentType),
		ReplyID:          "0",
		SectionID:        strconv.FormatInt(dm.SectionID, 10),
		ExtraInfo:        buildDExt2ApiExt(dm.Ext),
		ContentTime:      dm.CreatedAt,
		Status:           "available",
		Source:           0,
		ReasoningContent: ptr.Of(dm.ReasoningContent),
	}

	if dm.Status == model.MessageStatusBroken {
		cm.BrokenPos = ptr.Of(dm.Position)
	}

	if dm.ContentType == model.ContentTypeMix && dm.DisplayContent != "" {
		cm.Content = c.buildParseMessageURI(ctx, dm.DisplayContent)
	}

	if dm.MessageType != model.MessageTypeQuestion {
		cm.ReplyID = strconv.FormatInt(runToQuestionIDMap[dm.RunID], 10)
		cm.SenderID = ptr.Of(strconv.FormatInt(dm.WorkflowID, 10))
	}
	return cm
}

func (c *ConversationApplicationService) buildParseMessageURI(ctx context.Context, msgContent string) string {
	if msgContent == "" {
		return msgContent
	}

	var mc *run.MixContentModel
	err := json.Unmarshal([]byte(msgContent), &mc)
	if err != nil {
		return msgContent
	}
	for k, item := range mc.ItemList {
		switch item.Type {
		case run.ContentTypeImage:
			url, pErr := c.appContext.ImageX.GetResourceURL(ctx, item.Image.Key)
			if pErr == nil {
				mc.ItemList[k].Image.ImageThumb.URL = url.URL
				mc.ItemList[k].Image.ImageOri.URL = url.URL
			}
		case run.ContentTypeFile, run.ContentTypeAudio, run.ContentTypeVideo:
			url, pErr := c.appContext.ImageX.GetResourceURL(ctx, item.File.FileKey)
			if pErr == nil {
				mc.ItemList[k].File.FileURL = url.URL
			}
		}
	}
	jsonMsg, err := json.Marshal(mc)
	if err != nil {
		return msgContent
	}
	return string(jsonMsg)
}

func buildDExt2ApiExt(extra map[string]string) *message.ExtraInfo {
	return &message.ExtraInfo{
		InputTokens:         extra["input_tokens"],
		OutputTokens:        extra["output_tokens"],
		Token:               extra["token"],
		PluginStatus:        extra["plugin_status"],
		TimeCost:            extra["time_cost"],
		WorkflowTokens:      extra["workflow_tokens"],
		BotState:            extra["bot_state"],
		PluginRequest:       extra["plugin_request"],
		ToolName:            extra["tool_name"],
		Plugin:              extra["plugin"],
		MockHitInfo:         extra["mock_hit_info"],
		MessageTitle:        extra["message_title"],
		StreamPluginRunning: extra["stream_plugin_running"],
		ExecuteDisplayName:  extra["execute_display_name"],
		TaskType:            extra["task_type"],
		ReferFormat:         extra["refer_format"],
	}
}

func (c *ConversationApplicationService) DeleteMessage(ctx context.Context, mr *message.DeleteMessageRequest) (*message.DeleteMessageResponse, error) {
	resp := new(message.DeleteMessageResponse)
	userID := ctxutil.GetUIDFromCtx(ctx)
	if userID == nil {
		return resp, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", "session required"))
	}

	messageInfo, err := c.MessageDomainSVC.GetByID(ctx, mr.MessageID)
	if err != nil {
		return resp, err
	}
	if messageInfo == nil {
		return resp, errorx.New(errno.ErrConversationMessageNotFound)
	}
	if err = permission.RequireSpaceRole(ctx, messageInfo.SpaceID, *userID, permission.ActionWrite); err != nil {
		return resp, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", err.Error()))
	}

	if err = c.AgentRunDomainSVC.Delete(ctx, []int64{messageInfo.RunID}); err != nil {
		return resp, err
	}
	if err = c.MessageDomainSVC.Delete(ctx, &entity.DeleteMeta{
		RunIDs: []int64{messageInfo.RunID},
	}); err != nil {
		return resp, nil
	}
	return resp, nil
}

func (c *ConversationApplicationService) BreakMessage(ctx context.Context, mr *message.BreakMessageRequest) (*message.BreakMessageResponse, error) {
	resp := new(message.BreakMessageResponse)
	userID := ctxutil.GetUIDFromCtx(ctx)
	if userID == nil {
		return resp, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", "session required"))
	}

	messageInfo, err := c.MessageDomainSVC.GetByID(ctx, mr.GetAnswerMessageID())
	if err != nil {
		return resp, err
	}
	if messageInfo == nil {
		return resp, errorx.New(errno.ErrConversationMessageNotFound)
	}
	if err = permission.RequireSpaceRole(ctx, messageInfo.SpaceID, *userID, permission.ActionWrite); err != nil {
		return resp, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", err.Error()))
	}
	if messageInfo.ConversationID != mr.ConversationID {
		return resp, errorx.New(errno.ErrConversationPermissionCode, errorx.KV("msg", "conversation not match"))
	}

	if err = c.MessageDomainSVC.Broken(ctx, &entity.BrokenMeta{
		ID:       *mr.AnswerMessageID,
		Position: mr.BrokenPos,
	}); err != nil {
		return resp, err
	}
	return resp, nil
}

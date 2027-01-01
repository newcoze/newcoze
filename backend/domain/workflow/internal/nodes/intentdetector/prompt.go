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

package intentdetector

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

type historyChatTemplate struct {
	basePrompt         prompt.ChatTemplate
	chatHistorySetting *vo.ChatHistorySetting
}

func newHistoryChatTemplate(basePrompt prompt.ChatTemplate, chatHistorySetting *vo.ChatHistorySetting) prompt.ChatTemplate {
	return &historyChatTemplate{
		basePrompt:         basePrompt,
		chatHistorySetting: chatHistorySetting,
	}
}

func (t *historyChatTemplate) Format(ctx context.Context, vs map[string]any, opts ...prompt.Option) ([]*schema.Message, error) {
	baseMessages, err := t.basePrompt.Format(ctx, vs, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to format base prompt: %w", err)
	}
	if len(baseMessages) == 0 {
		return nil, fmt.Errorf("base prompt returned no messages")
	}

	if t.chatHistorySetting == nil || !t.chatHistorySetting.EnableChatHistory {
		return baseMessages, nil
	}

	exeCtx := execute.GetExeCtx(ctx)
	if exeCtx == nil {
		logs.CtxWarnf(ctx, "execute context is nil, skipping chat history")
		return baseMessages, nil
	}

	if exeCtx.ExeCfg.WorkflowMode != workflow.WorkflowMode_ChatFlow {
		return baseMessages, nil
	}

	if isConversationHistoryCleared(exeCtx) {
		return baseMessages, nil
	}

	maxRounds := t.chatHistorySetting.ChatHistoryRound
	historyMessages := chatHistoryFromExeCfg(ctx, maxRounds)
	if len(historyMessages) == 0 {
		if cached, ok := ctxcache.Get[[]*schema.Message](ctx, chatHistoryKey); ok && len(cached) > 0 {
			historyMessages = cached
		}
	}
	if len(historyMessages) == 0 {
		logs.CtxWarnf(ctx, "conversation history is empty")
		return baseMessages, nil
	}

	finalMessages := make([]*schema.Message, 0, len(baseMessages)+len(historyMessages))
	finalMessages = append(finalMessages, baseMessages[0]) // System prompt
	finalMessages = append(finalMessages, handleHistoryMessages(historyMessages)...)
	if len(baseMessages) > 1 {
		finalMessages = append(finalMessages, baseMessages[1:]...) // User prompt and any others
	}

	return finalMessages, nil
}

func isConversationHistoryCleared(exeCtx *execute.Context) bool {
	return exeCtx != nil && exeCtx.ExeCfg.SectionID != nil &&
		len(exeCtx.ExeCfg.ConversationHistory) > 0 &&
		exeCtx.ExeCfg.ConversationHistory[0] != nil &&
		exeCtx.ExeCfg.ConversationHistory[0].SectionID != atomic.LoadInt64(exeCtx.ExeCfg.SectionID)
}

func chatHistoryFromExeCfg(ctx context.Context, maxRounds int64) []*schema.Message {
	exeCtx := execute.GetExeCtx(ctx)
	if exeCtx == nil {
		return nil
	}

	if isConversationHistoryCleared(exeCtx) {
		return nil
	}

	scMessages := exeCtx.ExeCfg.ConversationHistorySchemaMessages
	if len(scMessages) == 0 && len(exeCtx.ExeCfg.ConversationHistory) > 0 {
		var sectionIDVal int64
		if exeCtx.ExeCfg.SectionID != nil {
			sectionIDVal = atomic.LoadInt64(exeCtx.ExeCfg.SectionID)
		}
		built := make([]*schema.Message, 0, len(exeCtx.ExeCfg.ConversationHistory))
		for _, m := range exeCtx.ExeCfg.ConversationHistory {
			if m == nil {
				continue
			}
			if sectionIDVal != 0 && m.SectionID != 0 && m.SectionID != sectionIDVal {
				continue
			}
			content, err := nodes.ConvertMessageToString(ctx, m)
			if err != nil {
				logs.CtxWarnf(ctx, "failed to convert history message to string: %v", err)
				continue
			}
			built = append(built, &schema.Message{Role: m.Role, Content: content})
		}
		scMessages = built
	}

	if len(scMessages) == 0 {
		return nil
	}

	if exeCtx.ExeCfg.MaxHistoryRounds != nil && *exeCtx.ExeCfg.MaxHistoryRounds > 0 {
		if maxRounds <= 0 || int64(*exeCtx.ExeCfg.MaxHistoryRounds) < maxRounds {
			maxRounds = int64(*exeCtx.ExeCfg.MaxHistoryRounds)
		}
	}

	if maxRounds > 0 {
		count := 0
		startIdx := 0
		for i := len(scMessages) - 1; i >= 0; i-- {
			if scMessages[i] != nil && scMessages[i].Role == schema.User {
				count++
			}
			if count >= int(maxRounds) {
				startIdx = i
				break
			}
		}
		if startIdx < len(scMessages) {
			scMessages = scMessages[startIdx:]
		}
	}

	out := make([]*schema.Message, 0, len(scMessages))
	for _, m := range scMessages {
		if m != nil {
			cp := *m
			out = append(out, &cp)
		}
	}
	return out
}

func handleHistoryMessages(historyMessages []*schema.Message) []*schema.Message {
	result := make([]*schema.Message, 0, len(historyMessages))
	for _, src := range historyMessages {
		if src == nil {
			continue
		}
		msg := *src
		var sb strings.Builder
		if msg.Content != "" {
			sb.WriteString(msg.Content)
		}

		for _, part := range msg.MultiContent {
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			switch part.Type {
			case schema.ChatMessagePartTypeText:
				sb.WriteString(part.Text)
			case schema.ChatMessagePartTypeImageURL:
				sb.WriteString(part.ImageURL.URL)
			case schema.ChatMessagePartTypeAudioURL:
				sb.WriteString(part.AudioURL.URL)
			case schema.ChatMessagePartTypeVideoURL:
				sb.WriteString(part.VideoURL.URL)
			case schema.ChatMessagePartTypeFileURL:
				sb.WriteString(part.FileURL.URL)
			}
		}
		msg.Content = sb.String()
		msg.MultiContent = nil
		result = append(result, &msg)
	}
	return result
}

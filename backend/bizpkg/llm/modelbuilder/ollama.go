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

package modelbuilder

import (
	"context"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/ollama"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/ollama/api"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

type ollamaModelBuilder struct {
	cfg *config.Model
}

func newOllamaModelBuilder(cfg *config.Model) Service {
	return &ollamaModelBuilder{
		cfg: cfg,
	}
}

func (o *ollamaModelBuilder) getDefaultOllamaConfig() *ollama.ChatModelConfig {
	return &ollama.ChatModelConfig{
		Options: &api.Options{},
		BaseURL: "http://127.0.0.1:11434",
	}
}

func (o *ollamaModelBuilder) applyParamsToOllamaConfig(conf *ollama.ChatModelConfig, params *LLMParams) {
	if params == nil {
		return
	}

	if params.Temperature != nil {
		conf.Options.Temperature = *params.Temperature
	}

	if params.TopP != nil {
		conf.Options.TopP = *params.TopP
	}

	if params.TopK != nil {
		conf.Options.TopK = int(*params.TopK)
	}

	if params.FrequencyPenalty != 0 {
		conf.Options.FrequencyPenalty = params.FrequencyPenalty
	}

	if params.PresencePenalty != 0 {
		conf.Options.PresencePenalty = params.PresencePenalty
	}

	if params.MaxTokens != 0 {
		conf.Options.NumPredict = params.MaxTokens
	}

	if params.EnableThinking != nil {
		conf.Thinking = &api.ThinkValue{
			Value: ptr.From(params.EnableThinking),
		}
	}
}

func (o *ollamaModelBuilder) Build(ctx context.Context, params *LLMParams) (ToolCallingChatModel, error) {
	base := o.cfg.Connection.BaseConnInfo

	conf := o.getDefaultOllamaConfig()
	if base.BaseURL != "" {
		conf.BaseURL = base.BaseURL
	}
	conf.Model = base.Model

	switch base.ThinkingType {
	case config.ThinkingType_Enable:
		conf.Thinking = &api.ThinkValue{
			Value: ptr.Of(true),
		}
	case config.ThinkingType_Disable:
		conf.Thinking = &api.ThinkValue{
			Value: ptr.Of(false),
		}
	}

	conf.HTTPClient = newModelHTTPClient(o.cfg)
	o.applyParamsToOllamaConfig(conf, applyModelDefaultMaxTokens(o.cfg, params))

	cm, err := ollama.NewChatModel(ctx, conf)
	if err != nil {
		return nil, err
	}
	return &ollamaImageSanitizingModel{ToolCallingChatModel: cm}, nil
}

// ollamaImageSanitizingModel strips "data:<mime>;base64," prefixes from image
// payloads because eino-ext/components/model/ollama forwards ImageURL.URL as
// raw base64 bytes to Ollama (otherwise Ollama fails at byte 4 ':').
type ollamaImageSanitizingModel struct {
	ToolCallingChatModel
}

func (m *ollamaImageSanitizingModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return m.ToolCallingChatModel.Generate(ctx, stripDataURIPrefixes(input), opts...)
}

func (m *ollamaImageSanitizingModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return m.ToolCallingChatModel.Stream(ctx, stripDataURIPrefixes(input), opts...)
}

func stripDataURIPrefixes(msgs []*schema.Message) []*schema.Message {
	var out []*schema.Message
	for i, msg := range msgs {
		if msg == nil || (len(msg.MultiContent) == 0 && len(msg.UserInputMultiContent) == 0) {
			if out != nil {
				out[i] = msg
			}
			continue
		}

		changed := false
		var mc []schema.ChatMessagePart
		for j, part := range msg.MultiContent {
			if part.Type == schema.ChatMessagePartTypeImageURL && part.ImageURL != nil {
				if stripped, ok := stripBase64DataURI(part.ImageURL.URL); ok {
					if !changed {
						mc = make([]schema.ChatMessagePart, len(msg.MultiContent))
						copy(mc, msg.MultiContent)
						changed = true
					}
					imgCopy := *part.ImageURL
					imgCopy.URL = stripped
					mc[j].ImageURL = &imgCopy
				}
			}
		}

		var uimc []schema.MessageInputPart
		for j, part := range msg.UserInputMultiContent {
			if part.Type == schema.ChatMessagePartTypeImageURL && part.Image != nil && part.Image.Base64Data != nil {
				if stripped, ok := stripBase64DataURI(*part.Image.Base64Data); ok {
					if uimc == nil {
						uimc = make([]schema.MessageInputPart, len(msg.UserInputMultiContent))
						copy(uimc, msg.UserInputMultiContent)
						changed = true
					}
					imgCopy := *part.Image
					imgCopy.Base64Data = &stripped
					uimc[j].Image = &imgCopy
				}
			}
		}

		if changed {
			if out == nil {
				out = make([]*schema.Message, len(msgs))
				copy(out, msgs[:i])
			}
			msgCopy := *msg
			if mc != nil {
				msgCopy.MultiContent = mc
			}
			if uimc != nil {
				msgCopy.UserInputMultiContent = uimc
			}
			out[i] = &msgCopy
		} else if out != nil {
			out[i] = msg
		}
	}
	if out != nil {
		return out
	}
	return msgs
}

func stripBase64DataURI(s string) (string, bool) {
	if !strings.HasPrefix(s, "data:") {
		return s, false
	}
	marker := ";base64,"
	idx := strings.Index(s, marker)
	if idx < 0 {
		return s, false
	}
	return s[idx+len(marker):], true
}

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

package modelbuilder

import (
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOllamaApplyParamsMaxTokens(t *testing.T) {
	b := &ollamaModelBuilder{}
	conf := b.getDefaultOllamaConfig()
	b.applyParamsToOllamaConfig(conf, &LLMParams{MaxTokens: 8192})
	assert.Equal(t, 8192, conf.Options.NumPredict)
}

func TestStripDataURIPrefixes(t *testing.T) {
	raw := "iVBORw0KGgo="
	dataURI := "data:image/png;base64," + raw
	orig := []*schema.Message{
		{
			Role: schema.User,
			MultiContent: []schema.ChatMessagePart{
				{Type: schema.ChatMessagePartTypeText, Text: "describe"},
				{Type: schema.ChatMessagePartTypeImageURL, ImageURL: &schema.ChatMessageImageURL{URL: dataURI}},
			},
			UserInputMultiContent: []schema.MessageInputPart{
				{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{Base64Data: &dataURI},
					},
				},
			},
		},
	}

	got := stripDataURIPrefixes(orig)
	require.Len(t, got, 1)
	assert.Equal(t, raw, got[0].MultiContent[1].ImageURL.URL)
	assert.Equal(t, raw, *got[0].UserInputMultiContent[0].Image.Base64Data)
	// Original message must not be mutated.
	assert.Equal(t, dataURI, orig[0].MultiContent[1].ImageURL.URL)
	assert.Equal(t, dataURI, *orig[0].UserInputMultiContent[0].Image.Base64Data)
}

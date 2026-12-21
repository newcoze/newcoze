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

package llm

import (
	"context"
	"io"
	"testing"

	"github.com/bytedance/mockey"
	einoModel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/bizpkg/config/modelmgr"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/internal/testutil"
)

func TestModelForLLM(t *testing.T) {
	ctx := context.Background()
	primaryInfo := &modelmgr.Model{}
	fallbackInfo := &modelmgr.Model{}

	primary := &testutil.UTChatModel{
		InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
			return &schema.Message{Content: "from-primary"}, nil
		},
		StreamResultProvider: func(_ int, _ []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
			return schema.StreamReaderFromArray([]*schema.Message{{Content: "stream-primary"}}), nil
		},
	}
	fallback := &testutil.UTChatModel{
		InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
			return &schema.Message{Content: "from-fallback"}, nil
		},
		StreamResultProvider: func(_ int, _ []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
			return schema.StreamReaderFromArray([]*schema.Message{{Content: "stream-fallback"}}), nil
		},
	}

	t.Run("NewModel uses primary", func(t *testing.T) {
		m := NewModel(primary, primaryInfo)
		assert.True(t, m.IsCallbacksEnabled())
		assert.Equal(t, primaryInfo, m.Info(ctx))

		out, err := m.Generate(ctx, []*schema.Message{schema.UserMessage("hi")})
		require.NoError(t, err)
		assert.Equal(t, "from-primary", out.Content)

		sr, err := m.Stream(ctx, []*schema.Message{schema.UserMessage("hi")})
		require.NoError(t, err)
		defer sr.Close()
		ch, err := sr.Recv()
		require.NoError(t, err)
		assert.Equal(t, "stream-primary", ch.Content)
		_, err = sr.Recv()
		assert.Equal(t, io.EOF, err)
	})

	t.Run("NewModelWithFallback switches on retry", func(t *testing.T) {
		mockey.PatchConvey("retry uses fallback", t, func() {
			m := NewModelWithFallback(primary, fallback, primaryInfo, fallbackInfo)
			assert.Equal(t, primaryInfo, m.Info(ctx))

			mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
				NodeCtx: &execute.NodeCtx{CurrentRetryCount: 1},
			}).Build()
			assert.Equal(t, fallbackInfo, m.Info(ctx))

			out, err := m.Generate(ctx, []*schema.Message{schema.UserMessage("hi")})
			require.NoError(t, err)
			assert.Equal(t, "from-fallback", out.Content)

			sr, err := m.Stream(ctx, []*schema.Message{schema.UserMessage("hi")})
			require.NoError(t, err)
			defer sr.Close()
			ch, err := sr.Recv()
			require.NoError(t, err)
			assert.Equal(t, "stream-fallback", ch.Content)
		})
	})

	t.Run("WithTools fails on non-ToolCallingChatModel", func(t *testing.T) {
		m := NewModel(&nonToolChatModel{}, primaryInfo)
		_, err := m.WithTools(nil)
		assert.Error(t, err)
	})
}

type nonToolChatModel struct{}

func (n *nonToolChatModel) Generate(_ context.Context, _ []*schema.Message, _ ...einoModel.Option) (*schema.Message, error) {
	return &schema.Message{Content: "ok"}, nil
}

func (n *nonToolChatModel) Stream(_ context.Context, _ []*schema.Message, _ ...einoModel.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{{Content: "ok"}}), nil
}

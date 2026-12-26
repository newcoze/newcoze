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
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubToolCallingModel struct {
	name         string
	calls        *[]string
	genFn        func(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error)
	streamFn     func(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error)
	withToolsErr error
}

func (s *stubToolCallingModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if s.calls != nil {
		*s.calls = append(*s.calls, s.name)
	}
	if s.genFn != nil {
		return s.genFn(ctx, input, opts...)
	}
	return schema.AssistantMessage("ok:"+s.name, nil), nil
}

func (s *stubToolCallingModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if s.calls != nil {
		*s.calls = append(*s.calls, s.name)
	}
	if s.streamFn != nil {
		return s.streamFn(ctx, input, opts...)
	}
	sr, sw := schema.Pipe[*schema.Message](4)
	go func() {
		defer sw.Close()
		sw.Send(schema.AssistantMessage("chunk1:"+s.name, nil), nil)
		sw.Send(schema.AssistantMessage("chunk2:"+s.name, nil), nil)
	}()
	return sr, nil
}

func (s *stubToolCallingModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if s.withToolsErr != nil {
		return nil, s.withToolsErr
	}
	return s, nil
}

func TestFailoverChatModel_Generate_SequentialOrder(t *testing.T) {
	var calls []string
	m1 := &stubToolCallingModel{
		name:  "m1",
		calls: &calls,
		genFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
			return nil, errors.New("m1 timeout")
		},
	}
	m2 := &stubToolCallingModel{
		name:  "m2",
		calls: &calls,
		genFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
			return nil, errors.New("m2 rate limit")
		},
	}
	m3 := &stubToolCallingModel{
		name:  "m3",
		calls: &calls,
	}

	fm, err := NewFailoverChatModel(100000000, "default-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: m1},
		{ModelID: 2, ModelName: "m2", ChatModel: m2},
		{ModelID: 3, ModelName: "m3", ChatModel: m3},
	})
	require.NoError(t, err)

	resp, err := fm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	require.NoError(t, err)
	assert.Equal(t, "ok:m3", resp.Content)
	assert.Equal(t, []string{"m1", "m2", "m3"}, calls)
}

func TestFailoverChatModel_Generate_PrimarySuccessSkipsBackup(t *testing.T) {
	var calls []string
	m1 := &stubToolCallingModel{name: "m1", calls: &calls}
	m2 := &stubToolCallingModel{name: "m2", calls: &calls}

	fm, err := NewFailoverChatModel(100000000, "default-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: m1},
		{ModelID: 2, ModelName: "m2", ChatModel: m2},
	})
	require.NoError(t, err)

	resp, err := fm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	require.NoError(t, err)
	assert.Equal(t, "ok:m1", resp.Content)
	assert.Equal(t, []string{"m1"}, calls)
}

func TestFailoverChatModel_Generate_AllFail(t *testing.T) {
	errLast := errors.New("m2 503 unavailable")
	fm, err := NewFailoverChatModel(100000000, "default-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: &stubToolCallingModel{
			name:  "m1",
			genFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) { return nil, errors.New("m1 failed") },
		}},
		{ModelID: 2, ModelName: "m2", ChatModel: &stubToolCallingModel{
			name:  "m2",
			genFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) { return nil, errLast },
		}},
	})
	require.NoError(t, err)

	_, err = fm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	require.Error(t, err)
	assert.ErrorIs(t, err, errLast)
}

func TestFailoverChatModel_Generate_RespectsContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var calls []string
	fm, err := NewFailoverChatModel(100000000, "default-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: &stubToolCallingModel{name: "m1", calls: &calls}},
	})
	require.NoError(t, err)

	_, err = fm.Generate(ctx, []*schema.Message{schema.UserMessage("hi")})
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, calls)
}

func TestFailoverChatModel_Stream_ImmediateAndAsyncFirstChunkFailover(t *testing.T) {
	var calls []string
	// m1 fails immediately on Stream()
	m1 := &stubToolCallingModel{
		name:  "m1",
		calls: &calls,
		streamFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
			return nil, errors.New("m1 connect refused")
		},
	}
	// m2 returns a StreamReader that fails on first Recv() (lazy/async HTTP error)
	m2 := &stubToolCallingModel{
		name:  "m2",
		calls: &calls,
		streamFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
			sr, sw := schema.Pipe[*schema.Message](1)
			go func() {
				defer sw.Close()
				sw.Send(nil, errors.New("m2 HTTP 429 rate limited"))
			}()
			return sr, nil
		},
	}
	// m3 succeeds and streams two chunks
	m3 := &stubToolCallingModel{name: "m3", calls: &calls}

	fm, err := NewFailoverChatModel(100000000, "stream-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: m1},
		{ModelID: 2, ModelName: "m2", ChatModel: m2},
		{ModelID: 3, ModelName: "m3", ChatModel: m3},
	})
	require.NoError(t, err)

	sr, err := fm.Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	require.NoError(t, err)
	defer sr.Close()

	var chunks []string
	for {
		msg, err := sr.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		chunks = append(chunks, msg.Content)
	}
	assert.Equal(t, []string{"chunk1:m3", "chunk2:m3"}, chunks)
	assert.Equal(t, []string{"m1", "m2", "m3"}, calls)
}

func TestFailoverChatModel_WithTools_SkipsUnsupportedAndFailsOver(t *testing.T) {
	var calls []string
	m1 := &stubToolCallingModel{
		name:         "m1",
		calls:        &calls,
		withToolsErr: errors.New("tools not supported"),
	}
	m2 := &stubToolCallingModel{
		name:  "m2",
		calls: &calls,
		genFn: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
			return nil, errors.New("m2 transient failure")
		},
	}
	m3 := &stubToolCallingModel{name: "m3", calls: &calls}

	fm, err := NewFailoverChatModel(100000000, "tools-group", []FailoverCandidate{
		{ModelID: 1, ModelName: "m1", ChatModel: m1},
		{ModelID: 2, ModelName: "m2", ChatModel: m2},
		{ModelID: 3, ModelName: "m3", ChatModel: m3},
	})
	require.NoError(t, err)

	withToolsModel, err := fm.WithTools([]*schema.ToolInfo{{Name: "weather"}})
	require.NoError(t, err)

	resp, err := withToolsModel.Generate(context.Background(), []*schema.Message{schema.UserMessage("weather?")})
	require.NoError(t, err)
	assert.Equal(t, "ok:m3", resp.Content)
	assert.Equal(t, []string{"m2", "m3"}, calls)
}

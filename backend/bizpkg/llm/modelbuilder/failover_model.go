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
	"fmt"
	"io"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/pkg/logs"
)

// FailoverCandidate binds a concrete model's identity to its runnable ChatModel.
type FailoverCandidate struct {
	ModelID   int64
	ModelName string
	ChatModel model.ToolCallingChatModel
}

// FailoverChatModel wraps an ordered list of concrete ToolCallingChatModels and
// tries them sequentially on failure, providing interface-level failover for a model group.
type FailoverChatModel struct {
	groupID    int64
	groupName  string
	candidates []FailoverCandidate
}

var _ model.ToolCallingChatModel = (*FailoverChatModel)(nil)

func NewFailoverChatModel(groupID int64, groupName string, candidates []FailoverCandidate) (*FailoverChatModel, error) {
	if len(candidates) == 0 {
		return nil, fmt.Errorf("model group %s (%d) has no available models", groupName, groupID)
	}
	copied := make([]FailoverCandidate, len(candidates))
	copy(copied, candidates)
	return &FailoverChatModel{
		groupID:    groupID,
		groupName:  groupName,
		candidates: copied,
	}, nil
}

func (f *FailoverChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	var lastErr error
	total := len(f.candidates)
	for i, cand := range f.candidates {
		if ctxErr := ctx.Err(); ctxErr != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("model group %s (%d) aborted (%w); last model error: %v", f.groupName, f.groupID, ctxErr, lastErr)
			}
			return nil, ctxErr
		}

		resp, err := cand.ChatModel.Generate(ctx, input, opts...)
		if err == nil {
			if i > 0 {
				logs.CtxInfof(ctx, "model group %s (%d): failover succeeded on model %s (%d) [%d/%d]",
					f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total)
			}
			return resp, nil
		}

		lastErr = err
		if i+1 < total {
			logs.CtxWarnf(ctx, "model group %s (%d): model %s (%d) Generate failed [%d/%d], failing over to next model: %v",
				f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, err)
		} else {
			logs.CtxErrorf(ctx, "model group %s (%d): model %s (%d) Generate failed [%d/%d], no more fallback models: %v",
				f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, err)
		}
	}
	return nil, fmt.Errorf("model group %s (%d): all %d models failed; last error: %w", f.groupName, f.groupID, total, lastErr)
}

func (f *FailoverChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	var lastErr error
	total := len(f.candidates)
	for i, cand := range f.candidates {
		if ctxErr := ctx.Err(); ctxErr != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("model group %s (%d) stream aborted (%w); last model error: %v", f.groupName, f.groupID, ctxErr, lastErr)
			}
			return nil, ctxErr
		}

		sr, err := cand.ChatModel.Stream(ctx, input, opts...)
		if err != nil {
			lastErr = err
			if i+1 < total {
				logs.CtxWarnf(ctx, "model group %s (%d): model %s (%d) Stream failed [%d/%d], failing over to next model: %v",
					f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, err)
			} else {
				logs.CtxErrorf(ctx, "model group %s (%d): model %s (%d) Stream failed [%d/%d], no more fallback models: %v",
					f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, err)
			}
			continue
		}

		// Peek the first chunk so async/lazy streaming clients that only fail on
		// the first Recv() (e.g. HTTP 429/500/auth error) still trigger failover.
		firstMsg, recvErr := sr.Recv()
		if recvErr != nil && !errors.Is(recvErr, io.EOF) {
			sr.Close()
			lastErr = recvErr
			if i+1 < total {
				logs.CtxWarnf(ctx, "model group %s (%d): model %s (%d) Stream first chunk failed [%d/%d], failing over to next model: %v",
					f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, recvErr)
			} else {
				logs.CtxErrorf(ctx, "model group %s (%d): model %s (%d) Stream first chunk failed [%d/%d], no more fallback models: %v",
					f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total, recvErr)
			}
			continue
		}

		if i > 0 {
			logs.CtxInfof(ctx, "model group %s (%d): stream failover succeeded on model %s (%d) [%d/%d]",
				f.groupName, f.groupID, cand.ModelName, cand.ModelID, i+1, total)
		}

		outSR, outSW := schema.Pipe[*schema.Message](16)
		if errors.Is(recvErr, io.EOF) {
			sr.Close()
			outSW.Close()
			return outSR, nil
		}

		go func(first *schema.Message, src *schema.StreamReader[*schema.Message], dst *schema.StreamWriter[*schema.Message]) {
			defer src.Close()
			defer dst.Close()

			if closed := dst.Send(first, nil); closed {
				return
			}
			for {
				msg, err := src.Recv()
				if errors.Is(err, io.EOF) {
					return
				}
				if err != nil {
					dst.Send(nil, err)
					return
				}
				if closed := dst.Send(msg, nil); closed {
					return
				}
			}
		}(firstMsg, sr, outSW)

		return outSR, nil
	}
	return nil, fmt.Errorf("model group %s (%d): all %d models failed to stream; last error: %w", f.groupName, f.groupID, total, lastErr)
}

func (f *FailoverChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	bound := make([]FailoverCandidate, 0, len(f.candidates))
	var lastErr error
	for _, cand := range f.candidates {
		bm, err := cand.ChatModel.WithTools(tools)
		if err != nil {
			lastErr = err
			logs.Warnf("model group %s (%d): model %s (%d) WithTools failed, skipping candidate: %v",
				f.groupName, f.groupID, cand.ModelName, cand.ModelID, err)
			continue
		}
		bound = append(bound, FailoverCandidate{
			ModelID:   cand.ModelID,
			ModelName: cand.ModelName,
			ChatModel: bm,
		})
	}
	if len(bound) == 0 {
		return nil, fmt.Errorf("model group %s (%d): WithTools failed on all models; last error: %w", f.groupName, f.groupID, lastErr)
	}
	return &FailoverChatModel{
		groupID:    f.groupID,
		groupName:  f.groupName,
		candidates: bound,
	}, nil
}

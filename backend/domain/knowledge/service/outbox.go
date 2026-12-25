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

package service

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/infra/eventbus"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	OutboxEventIndexDocument = "index_document"
	OutboxEventEmbedSlices   = "embed_slices"
	OutboxEventReembedKB     = "reembed_kb"
)

type KnowledgeOutboxEvent struct {
	EventType       string  `json:"event_type"`
	KnowledgeID     int64   `json:"knowledge_id"`
	DocumentID      int64   `json:"document_id"`
	TargetDraftRev  int64   `json:"target_draft_rev"`
	TargetProfileID int64   `json:"target_profile_id"`
	SliceIDs        []int64 `json:"slice_ids,omitempty"`
	OperatorID      int64   `json:"operator_id,omitempty"`
}

// sendKnowledgeEventTx 在业务写事务内投递事件：sharding_key 恒为 knowledgeID，事务提交后事件才对消费者可见。
func (k *knowledgeSVC) sendKnowledgeEventTx(ctx context.Context, tx *gorm.DB, ev *KnowledgeOutboxEvent) error {
	if tx == nil || ev == nil || ev.KnowledgeID <= 0 {
		return errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid outbox event or missing tx"))
	}
	body, err := sonic.Marshal(ev)
	if err != nil {
		return err
	}
	return k.producer.SendTx(ctx, tx, body, eventbus.WithShardingKey(strconv.FormatInt(ev.KnowledgeID, 10)))
}

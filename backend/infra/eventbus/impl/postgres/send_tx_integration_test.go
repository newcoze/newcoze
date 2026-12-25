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

package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/infra/eventbus"
)

// TestPGProducerSendTxCommitAndRollback 验证 Outbox 消息与外层业务事务同生共死。
// 需要 PG_TEST_DSN 指向已执行 sys_event_queue 建表 DDL 的隔离临时 PostgreSQL（严禁业务库）。
func TestPGProducerSendTxCommitAndRollback(t *testing.T) {
	dsn := os.Getenv("PG_TEST_DSN")
	if dsn == "" {
		t.Skip("set PG_TEST_DSN to an isolated PostgreSQL DSN with sys_event_queue created")
	}
	db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	ctx := context.Background()
	topic := fmt.Sprintf("it_sendtx_%d", time.Now().UnixNano())
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)

	p, err := NewProducerWithRetries(db, topic, "it_sendtx_group", 5)
	require.NoError(t, err)

	// 1. 提交前外部连接不可见，提交后可见且字段正确
	body1 := []byte("commit-body-" + topic)
	tx1 := db.WithContext(ctx).Begin()
	require.NoError(t, tx1.Error)
	require.NoError(t, p.SendTx(ctx, tx1, body1, eventbus.WithShardingKey("kb-123")))

	var cntBefore int64
	require.NoError(t, db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND payload = ?", topic, body1).Scan(&cntBefore).Error)
	assert.Equal(t, int64(0), cntBefore, "uncommitted outbox row must be invisible to other connections")

	require.NoError(t, tx1.Commit().Error)
	var cntAfter int64
	var maxRetries int
	var shard string
	require.NoError(t, db.WithContext(ctx).Raw("SELECT COUNT(*), MAX(max_retries) FROM sys_event_queue WHERE topic = ? AND payload = ?", topic, body1).Row().Scan(&cntAfter, &maxRetries))
	// pg scan of count into int via row works alongside shard query below; query shard separately
	require.NoError(t, db.WithContext(ctx).Raw("SELECT sharding_key FROM sys_event_queue WHERE topic = ? AND payload = ?", topic, body1).Scan(&shard).Error)
	assert.Equal(t, int64(1), cntAfter)
	assert.Equal(t, 5, maxRetries)
	assert.Equal(t, "kb-123", shard)

	// 2. 回滚后队列行数为 0（原子回滚证明）
	body2 := []byte("rollback-body-" + topic)
	tx2 := db.WithContext(ctx).Begin()
	require.NoError(t, tx2.Error)
	require.NoError(t, p.SendTx(ctx, tx2, body2, eventbus.WithShardingKey("kb-123")))
	require.NoError(t, tx2.Rollback().Error)
	var cntRoll int64
	require.NoError(t, db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND payload = ?", topic, body2).Scan(&cntRoll).Error)
	assert.Equal(t, int64(0), cntRoll)

	// 3. nil tx 显式拒绝且不写入任何非事务行
	require.Error(t, p.SendTx(ctx, nil, []byte("nil-tx-body"), eventbus.WithShardingKey("kb-123")))
	var cntNil int64
	require.NoError(t, db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND payload = ?", topic, []byte("nil-tx-body")).Scan(&cntNil).Error)
	assert.Equal(t, int64(0), cntNil)
}

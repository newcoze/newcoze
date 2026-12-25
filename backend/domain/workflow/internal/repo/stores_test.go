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

package repo

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/cache"
	"github.com/newcoze/newcoze/backend/internal/testutil"
)

type fakeStatusCmd struct {
	val string
	err error
}

func (c fakeStatusCmd) Err() error              { return c.err }
func (c fakeStatusCmd) Result() (string, error) { return c.val, c.err }

type fakeStringCmd struct {
	val string
	err error
}

func (c fakeStringCmd) Err() error              { return c.err }
func (c fakeStringCmd) Result() (string, error) { return c.val, c.err }
func (c fakeStringCmd) Val() string             { return c.val }
func (c fakeStringCmd) Int64() (int64, error)   { return strconv.ParseInt(c.val, 10, 64) }
func (c fakeStringCmd) Bytes() ([]byte, error)  { return []byte(c.val), c.err }

type fakeIntCmd struct {
	val int64
	err error
}

func (c fakeIntCmd) Err() error             { return c.err }
func (c fakeIntCmd) Result() (int64, error) { return c.val, c.err }

type fakeBoolCmd struct {
	val bool
	err error
}

func (c fakeBoolCmd) Err() error            { return c.err }
func (c fakeBoolCmd) Result() (bool, error) { return c.val, c.err }

type fakeStringSliceCmd struct {
	val []string
	err error
}

func (c fakeStringSliceCmd) Err() error                { return c.err }
func (c fakeStringSliceCmd) Result() ([]string, error) { return c.val, c.err }

type fakeMapCmd struct {
	val map[string]string
	err error
}

func (c fakeMapCmd) Err() error                         { return c.err }
func (c fakeMapCmd) Result() (map[string]string, error) { return c.val, c.err }

type memCache struct {
	mu    sync.Mutex
	kv    map[string]string
	lists map[string][]string
	err   error
}

func newMemCache() *memCache {
	return &memCache{
		kv:    map[string]string{},
		lists: map[string][]string{},
	}
}

func (m *memCache) Pipeline() cache.Pipeliner { return &memPipeline{c: m} }

func (m *memCache) Set(_ context.Context, key string, value interface{}, _ time.Duration) cache.StatusCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStatusCmd{err: m.err}
	}
	switch v := value.(type) {
	case string:
		m.kv[key] = v
	case []byte:
		m.kv[key] = string(v)
	}
	return fakeStatusCmd{val: "OK"}
}

func (m *memCache) Get(_ context.Context, key string) cache.StringCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStringCmd{err: m.err}
	}
	v, ok := m.kv[key]
	if !ok {
		return fakeStringCmd{err: cache.Nil}
	}
	return fakeStringCmd{val: v}
}

func (m *memCache) IncrBy(context.Context, string, int64) cache.IntCmd { return fakeIntCmd{} }
func (m *memCache) Incr(context.Context, string) cache.IntCmd          { return fakeIntCmd{} }
func (m *memCache) HSet(context.Context, string, ...interface{}) cache.IntCmd {
	return fakeIntCmd{}
}
func (m *memCache) HGetAll(context.Context, string) cache.MapStringStringCmd {
	return fakeMapCmd{}
}

func (m *memCache) Del(_ context.Context, keys ...string) cache.IntCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, k := range keys {
		if _, ok := m.kv[k]; ok {
			delete(m.kv, k)
			n++
		}
		if _, ok := m.lists[k]; ok {
			delete(m.lists, k)
			n++
		}
	}
	return fakeIntCmd{val: n}
}

func (m *memCache) Exists(_ context.Context, keys ...string) cache.IntCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeIntCmd{err: m.err}
	}
	var n int64
	for _, k := range keys {
		if _, ok := m.kv[k]; ok {
			n++
		} else if _, ok := m.lists[k]; ok {
			n++
		}
	}
	return fakeIntCmd{val: n}
}

func (m *memCache) Expire(_ context.Context, _ string, _ time.Duration) cache.BoolCmd {
	return fakeBoolCmd{val: true}
}

func (m *memCache) LIndex(_ context.Context, key string, index int64) cache.StringCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStringCmd{err: m.err}
	}
	l := m.lists[key]
	if index < 0 || int(index) >= len(l) {
		return fakeStringCmd{err: cache.Nil}
	}
	return fakeStringCmd{val: l[index]}
}

func (m *memCache) LPush(_ context.Context, key string, values ...interface{}) cache.IntCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range values {
		m.lists[key] = append([]string{v.(string)}, m.lists[key]...)
	}
	return fakeIntCmd{val: int64(len(m.lists[key]))}
}

func (m *memCache) RPush(_ context.Context, key string, values ...interface{}) cache.IntCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range values {
		m.lists[key] = append(m.lists[key], v.(string))
	}
	return fakeIntCmd{val: int64(len(m.lists[key]))}
}

func (m *memCache) LSet(_ context.Context, key string, index int64, value interface{}) cache.StatusCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStatusCmd{err: m.err}
	}
	m.lists[key][index] = value.(string)
	return fakeStatusCmd{val: "OK"}
}

func (m *memCache) LPop(_ context.Context, key string) cache.StringCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStringCmd{err: m.err}
	}
	l := m.lists[key]
	if len(l) == 0 {
		return fakeStringCmd{err: cache.Nil}
	}
	first := l[0]
	m.lists[key] = l[1:]
	return fakeStringCmd{val: first}
}

func (m *memCache) LRange(_ context.Context, key string, _, _ int64) cache.StringSliceCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return fakeStringSliceCmd{err: m.err}
	}
	cp := make([]string, len(m.lists[key]))
	copy(cp, m.lists[key])
	return fakeStringSliceCmd{val: cp}
}

type memPipeline struct {
	c   *memCache
	ops []func()
}

func (p *memPipeline) Pipeline() cache.Pipeliner { return p }
func (p *memPipeline) Set(ctx context.Context, k string, v interface{}, d time.Duration) cache.StatusCmd {
	p.ops = append(p.ops, func() { p.c.Set(ctx, k, v, d) })
	return fakeStatusCmd{}
}
func (p *memPipeline) Get(context.Context, string) cache.StringCmd { return fakeStringCmd{} }
func (p *memPipeline) IncrBy(context.Context, string, int64) cache.IntCmd {
	return fakeIntCmd{}
}
func (p *memPipeline) Incr(context.Context, string) cache.IntCmd                 { return fakeIntCmd{} }
func (p *memPipeline) HSet(context.Context, string, ...interface{}) cache.IntCmd { return fakeIntCmd{} }
func (p *memPipeline) HGetAll(context.Context, string) cache.MapStringStringCmd  { return fakeMapCmd{} }
func (p *memPipeline) Del(context.Context, ...string) cache.IntCmd               { return fakeIntCmd{} }
func (p *memPipeline) Exists(context.Context, ...string) cache.IntCmd            { return fakeIntCmd{} }
func (p *memPipeline) Expire(context.Context, string, time.Duration) cache.BoolCmd {
	return fakeBoolCmd{val: true}
}
func (p *memPipeline) LIndex(context.Context, string, int64) cache.StringCmd { return fakeStringCmd{} }
func (p *memPipeline) LPush(ctx context.Context, k string, vals ...interface{}) cache.IntCmd {
	p.ops = append(p.ops, func() { p.c.LPush(ctx, k, vals...) })
	return fakeIntCmd{}
}
func (p *memPipeline) RPush(ctx context.Context, k string, vals ...interface{}) cache.IntCmd {
	p.ops = append(p.ops, func() { p.c.RPush(ctx, k, vals...) })
	return fakeIntCmd{}
}
func (p *memPipeline) LSet(context.Context, string, int64, interface{}) cache.StatusCmd {
	return fakeStatusCmd{}
}
func (p *memPipeline) LPop(context.Context, string) cache.StringCmd { return fakeStringCmd{} }
func (p *memPipeline) LRange(context.Context, string, int64, int64) cache.StringSliceCmd {
	return fakeStringSliceCmd{}
}
func (p *memPipeline) Exec(context.Context) ([]cache.Cmder, error) {
	if p.c.err != nil {
		return nil, p.c.err
	}
	for _, op := range p.ops {
		op()
	}
	return nil, nil
}

func TestCancelSignalStore(t *testing.T) {
	ctx := context.Background()
	mc := newMemCache()
	store := &cancelSignalStoreImpl{redis: mc}

	flagged, err := store.GetWorkflowCancelFlag(ctx, 10)
	require.NoError(t, err)
	assert.False(t, flagged)

	require.NoError(t, store.SetWorkflowCancelFlag(ctx, 10))
	flagged, err = store.GetWorkflowCancelFlag(ctx, 10)
	require.NoError(t, err)
	assert.True(t, flagged)

	mc.err = errors.New("redis down")
	assert.Error(t, store.SetWorkflowCancelFlag(ctx, 10))
	_, err = store.GetWorkflowCancelFlag(ctx, 10)
	assert.Error(t, err)
}

func TestInterruptEventStore(t *testing.T) {
	oldNil := cache.Nil
	cache.SetDefaultNilError(errors.New("cache: nil"))
	defer cache.SetDefaultNilError(oldNil)

	ctx := context.Background()
	mc := newMemCache()
	store := &interruptEventStoreImpl{redis: mc}

	// Empty list
	ev, found, err := store.GetFirstInterruptEvent(ctx, 1)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Nil(t, ev)

	// Save empty slice is no-op
	require.NoError(t, store.SaveInterruptEvents(ctx, 1, nil))

	// Save two events and deduplicate
	e1 := &entity.InterruptEvent{ID: 1, NodeKey: "n1", InterruptData: "d1"}
	e2 := &entity.InterruptEvent{ID: 2, NodeKey: "n2", InterruptData: "d2"}
	require.NoError(t, store.SaveInterruptEvents(ctx, 1, []*entity.InterruptEvent{e1, e2}))
	require.NoError(t, store.SaveInterruptEvents(ctx, 1, []*entity.InterruptEvent{e1}))

	listed, err := store.ListInterruptEvents(ctx, 1)
	require.NoError(t, err)
	require.Len(t, listed, 2)

	// UpdateFirst sets previous resumed event so next event with same NodeKey gets LPush priority
	e1Updated := &entity.InterruptEvent{ID: 1, NodeKey: "n1", InterruptData: "updated"}
	require.NoError(t, store.UpdateFirstInterruptEvent(ctx, 1, e1Updated))

	e3 := &entity.InterruptEvent{ID: 3, NodeKey: "n1", InterruptData: "priority"}
	require.NoError(t, store.SaveInterruptEvents(ctx, 1, []*entity.InterruptEvent{e3}))

	first, found, err := store.GetFirstInterruptEvent(ctx, 1)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, int64(3), first.ID)

	// PopFirst removes head
	popped, found, err := store.PopFirstInterruptEvent(ctx, 1)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, int64(3), popped.ID)

	// Bind and Get and unbind ConvRelatedInfo
	info := entity.ConvRelatedInfo{EventID: 99, ExecID: 88, NodeType: entity.NodeTypeQuestionAnswer}
	require.NoError(t, store.BindConvRelatedInfo(ctx, 500, info))
	got, found, unbind, err := store.GetConvRelatedInfo(ctx, 500)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, info, *got)
	require.NoError(t, unbind())
	_, found, _, err = store.GetConvRelatedInfo(ctx, 500)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestSuggester(t *testing.T) {
	ctx := context.Background()
	model := &testutil.UTChatModel{
		InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
			return &schema.Message{Content: `["Q1?", "Q2?", "Q3?"]`}, nil
		},
	}
	s, err := NewSuggester(model)
	require.NoError(t, err)

	persona := "friendly"
	got, err := s.Suggest(ctx, &vo.SuggestInfo{
		UserInput:    schema.UserMessage("hello"),
		AnswerInput:  schema.AssistantMessage("hi", nil),
		PersonaInput: &persona,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"Q1?", "Q2?", "Q3?"}, got)

	// No JSON array returns nil slice cleanly
	sEmpty, err := NewSuggester(&testutil.UTChatModel{
		InvokeResultProvider: func(_ int, _ []*schema.Message) (*schema.Message, error) {
			return &schema.Message{Content: "no suggestions here"}, nil
		},
	})
	require.NoError(t, err)
	got, err = sEmpty.Suggest(ctx, &vo.SuggestInfo{
		UserInput:   schema.UserMessage("hello"),
		AnswerInput: schema.AssistantMessage("hi", nil),
	})
	require.NoError(t, err)
	assert.Empty(t, got)

	// Invalid JSON returns error instead of silently succeeding
	sBad, err := NewSuggester(&testutil.UTChatModel{
		InvokeResultProvider: func(_ int, in []*schema.Message) (*schema.Message, error) {
			assert.Contains(t, in[0].Content, "friendly")
			return &schema.Message{Content: `[bad json]`}, nil
		},
	})
	require.NoError(t, err)
	_, err = sBad.Suggest(ctx, &vo.SuggestInfo{
		UserInput:    schema.UserMessage("hello"),
		AnswerInput:  schema.AssistantMessage("hi", nil),
		PersonaInput: &persona,
	})
	assert.Error(t, err)
}

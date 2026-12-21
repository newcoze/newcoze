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

package compose

import (
	"context"
	"errors"
	"testing"
	"time"

	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
)

func TestNodeRunner_LifecycleAndHelpers(t *testing.T) {
	ctx := context.Background()

	t.Run("invoke success, timeout cancellation, panic recovery, error policies", func(t *testing.T) {
		nc := &nodeRunConfig[any]{
			nodeKey:   "n1",
			nodeName:  "node1",
			timeoutMS: 500,
			preProcessors: []func(context.Context, map[string]any) (map[string]any, error){
				nil,
				func(_ context.Context, in map[string]any) (map[string]any, error) {
					in["pre"] = true
					return in, nil
				},
			},
			postProcessors: []func(context.Context, map[string]any) (map[string]any, error){
				nil,
				func(_ context.Context, out map[string]any) (map[string]any, error) {
					out["post"] = true
					return out, nil
				},
			},
			i: func(_ context.Context, in map[string]any, _ ...any) (map[string]any, error) {
				return map[string]any{"gotPre": in["pre"]}, nil
			},
		}
		out, err := nc.invoke()(ctx, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, true, out["gotPre"])
		assert.Equal(t, true, out["post"])

		// Timeout cancels ctx and returns NodeTimeoutErr
		ncTimeout := &nodeRunConfig[any]{
			nodeKey:   "n2",
			nodeName:  "slow",
			timeoutMS: 20,
			i: func(c context.Context, _ map[string]any, _ ...any) (map[string]any, error) {
				select {
				case <-time.After(2 * time.Second):
					return map[string]any{}, nil
				case <-c.Done():
					return nil, c.Err()
				}
			},
		}
		_, err = ncTimeout.invoke()(ctx, map[string]any{})
		assert.Error(t, err)

		// Panic recovery
		ncPanic := &nodeRunConfig[any]{
			nodeKey:  "n3",
			nodeName: "boom",
			i: func(_ context.Context, _ map[string]any, _ ...any) (map[string]any, error) {
				panic("kaboom")
			},
		}
		_, err = ncPanic.invoke()(ctx, map[string]any{})
		assert.ErrorContains(t, err, "kaboom")

		// ErrorProcessTypeReturnDefaultData
		ncDefault := &nodeRunConfig[any]{
			nodeKey:        "n4",
			nodeName:       "def",
			errProcessType: vo.ErrorProcessTypeReturnDefaultData,
			dataOnErr: func(_ context.Context) map[string]any {
				return map[string]any{"fallback": "yes"}
			},
			i: func(_ context.Context, _ map[string]any, _ ...any) (map[string]any, error) {
				return nil, errors.New("boom")
			},
		}
		out, err = ncDefault.invoke()(ctx, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, "yes", out["fallback"])
		assert.Equal(t, false, out["isSuccess"])
		assert.NotNil(t, out["errorBody"])

		// ErrorProcessTypeExceptionBranch
		ncExc := &nodeRunConfig[any]{
			nodeKey:        "n5",
			nodeName:       "exc",
			errProcessType: vo.ErrorProcessTypeExceptionBranch,
			i: func(_ context.Context, _ map[string]any, _ ...any) (map[string]any, error) {
				return nil, errors.New("exc fail")
			},
		}
		out, err = ncExc.invoke()(ctx, map[string]any{})
		require.NoError(t, err)
		assert.Equal(t, false, out["isSuccess"])
		assert.NotNil(t, out["errorBody"])
	})

	t.Run("stream error cancels context and returns fallback stream", func(t *testing.T) {
		ncStream := &nodeRunConfig[any]{
			nodeKey:        "s1",
			nodeName:       "streamErr",
			timeoutMS:      500,
			errProcessType: vo.ErrorProcessTypeExceptionBranch,
			s: func(_ context.Context, _ map[string]any, _ ...any) (*einoSchema.StreamReader[map[string]any], error) {
				return nil, errors.New("stream boom")
			},
		}
		sr, err := ncStream.stream()(ctx, map[string]any{})
		require.NoError(t, err)
		defer sr.Close()
		ch, err := sr.Recv()
		require.NoError(t, err)
		assert.Equal(t, false, ch["isSuccess"])
	})

	t.Run("parseDefaultOutputOrFallback and trimKeyFinishedMarker", func(t *testing.T) {
		tInfos := map[string]*vo.TypeInfo{
			"s": {Type: vo.DataTypeString},
			"i": {Type: vo.DataTypeInteger},
		}
		got := parseDefaultOutputOrFallback(ctx, `{"s":"ok","i":"9"}`, tInfos)
		assert.Equal(t, "ok", got["s"])
		assert.Equal(t, int64(9), got["i"])

		fb := parseDefaultOutputOrFallback(ctx, "not-json", tInfos)
		assert.Equal(t, "not-json", fb["s"])
		assert.Equal(t, int64(0), fb["i"])

		trimmed, changed, err := trimKeyFinishedMarker(ctx, map[string]any{
			"a": "hello" + nodes.KeyIsFinished,
			"b": map[string]any{"c": "plain" + nodes.KeyIsFinished},
		})
		require.NoError(t, err)
		assert.True(t, changed)
		assert.Equal(t, "hello", trimmed["a"])
		assert.Equal(t, "plain", trimmed["b"].(map[string]any)["c"])

		conv := preTypeConverter(map[string]*vo.TypeInfo{"i": {Type: vo.DataTypeInteger}})
		res, err := conv(ctx, map[string]any{"i": "12"})
		require.NoError(t, err)
		assert.Equal(t, int64(12), res["i"])
	})
}

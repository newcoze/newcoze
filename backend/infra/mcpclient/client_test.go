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

package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStreamableHTTP_ListAndCall(t *testing.T) {
	var gotAuth, gotEndUser string
	var gotSessionIDs []string
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotEndUser = r.Header.Get("X-End-User")
		if sid := r.Header.Get("Mcp-Session-Id"); sid != "" {
			gotSessionIDs = append(gotSessionIDs, sid)
		}
		mu.Unlock()

		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))

		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-123")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": ProtocolVersion,
					"serverInfo":      map[string]any{"name": "demo-mcp", "version": "0.1.0"},
				},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			// Return as SSE event-stream to verify SSE response parsing over Streamable HTTP.
			w.Header().Set("Content-Type", "text/event-stream")
			respBytes, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "get_order",
							"description": "Fetch order details",
							"inputSchema": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"order_id": map[string]any{"type": "string"},
								},
								"required": []string{"order_id"},
							},
							"outputSchema": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"status": map[string]any{"type": "string"},
									"amount": map[string]any{"type": "number"},
								},
							},
						},
					},
				},
			})
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(respBytes))
		case "tools/call":
			w.Header().Set("Content-Type", "application/json")
			args, _ := req.Params["arguments"].(map[string]any)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": fmt.Sprintf("order=%v", args["order_id"])},
					},
					"structuredContent": map[string]any{
						"status": "paid",
						"amount": 99.5,
					},
				},
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	cli := NewUnsafeClientForTest(srv.Client())
	cfg := ServerConfig{
		Endpoint:           srv.URL,
		Transport:          TransportStreamableHTTP,
		AuthType:           AuthTypeBearer,
		BearerToken:        "secret-tok",
		PassthroughHeaders: []string{"X-End-User"},
		TimeoutMs:          5000,
	}

	info, tools, err := cli.ListTools(context.Background(), cfg, map[string]string{
		"X-End-User": "u-42",
		"X-Ignored":  "blocked",
	})
	require.NoError(t, err)
	require.Equal(t, "demo-mcp", info.Name)
	require.Len(t, tools, 1)
	require.Equal(t, "get_order", tools[0].Name)
	require.NotEmpty(t, tools[0].OutputSchema)

	res, err := cli.CallTool(context.Background(), cfg, "get_order", map[string]any{"order_id": "ORD-1"}, map[string]string{"X-End-User": "u-42"})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, "order=ORD-1", res.Text)
	require.Equal(t, "paid", res.StructuredContent["status"])

	mu.Lock()
	require.Equal(t, "Bearer secret-tok", gotAuth)
	require.Equal(t, "u-42", gotEndUser)
	require.Contains(t, gotSessionIDs, "sess-123")
	mu.Unlock()
}

func TestLegacySSE_ListAndCall(t *testing.T) {
	var mu sync.Mutex
	sessions := map[string]chan []byte{}
	seq := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sse":
			flusher, ok := w.(http.Flusher)
			require.True(t, ok)
			mu.Lock()
			seq++
			sid := fmt.Sprintf("s%d", seq)
			ch := make(chan []byte, 16)
			sessions[sid] = ch
			mu.Unlock()
			defer func() {
				mu.Lock()
				delete(sessions, sid)
				mu.Unlock()
			}()

			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: endpoint\ndata: /messages?session=%s\n\n", sid)
			flusher.Flush()
			for {
				select {
				case <-r.Context().Done():
					return
				case payload := <-ch:
					_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(payload))
					flusher.Flush()
				}
			}
		case "/messages":
			sid := r.URL.Query().Get("session")
			mu.Lock()
			ch := sessions[sid]
			mu.Unlock()
			require.NotNil(t, ch)

			var req struct {
				ID     any            `json:"id"`
				Method string         `json:"method"`
				Params map[string]any `json:"params"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			w.WriteHeader(http.StatusAccepted)
			if req.Method == "notifications/initialized" {
				return
			}
			var result any
			switch req.Method {
			case "initialize":
				result = map[string]any{
					"protocolVersion": "2024-11-05",
					"serverInfo":      map[string]any{"name": "sse-mcp", "version": "1.0"},
				}
			case "tools/list":
				result = map[string]any{
					"tools": []map[string]any{
						{"name": "ping", "description": "Ping service", "inputSchema": map[string]any{"type": "object"}},
					},
				}
			case "tools/call":
				result = map[string]any{
					"content": []map[string]any{{"type": "text", "text": "pong"}},
				}
			}
			b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
			ch <- b
		}
	}))
	defer srv.Close()

	cli := NewUnsafeClientForTest(srv.Client())
	cfg := ServerConfig{
		Endpoint:  srv.URL + "/sse",
		Transport: TransportSSE,
		AuthType:  AuthTypeNone,
		TimeoutMs: 5000,
	}

	info, tools, err := cli.ListTools(context.Background(), cfg, nil)
	require.NoError(t, err)
	require.Equal(t, "sse-mcp", info.Name)
	require.Len(t, tools, 1)
	require.Equal(t, "ping", tools[0].Name)

	res, err := cli.CallTool(context.Background(), cfg, "ping", nil, nil)
	require.NoError(t, err)
	require.Equal(t, "pong", res.Text)
}

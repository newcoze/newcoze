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

package middleware

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/stretchr/testify/require"
)

func newCORSTestServer(raw string) *server.Hertz {
	h := server.Default()
	h.Use(buildCORSHandler(raw))
	h.GET("/ping", func(_ context.Context, c *app.RequestContext) {
		c.String(200, "pong")
	})
	return h
}

func TestBuildCORSHandlerSameOriginExplicitAndWildcard(t *testing.T) {
	// Empty config defaults to same-origin (no permissive Access-Control-Allow-Origin header).
	w := ut.PerformRequest(newCORSTestServer("").Engine, "GET", "/ping", nil, ut.Header{Key: "Origin", Value: "https://any.example.com"})
	require.Equal(t, 200, w.Code)
	require.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))

	// Explicit "*" enables wildcard CORS.
	wWild := ut.PerformRequest(newCORSTestServer("*").Engine, "GET", "/ping", nil, ut.Header{Key: "Origin", Value: "https://any.example.com"})
	require.Equal(t, 200, wWild.Code)
	require.Equal(t, "*", wWild.Header().Get("Access-Control-Allow-Origin"))

	// Explicit origins allow matching origin with credentials and block others.
	eng := newCORSTestServer("https://allowed.example.com,https://second.example.com").Engine
	wOK := ut.PerformRequest(eng, "GET", "/ping", nil, ut.Header{Key: "Origin", Value: "https://allowed.example.com"})
	require.Equal(t, 200, wOK.Code)
	require.Equal(t, "https://allowed.example.com", wOK.Header().Get("Access-Control-Allow-Origin"))
	require.Equal(t, "true", wOK.Header().Get("Access-Control-Allow-Credentials"))

	wBlocked := ut.PerformRequest(eng, "GET", "/ping", nil, ut.Header{Key: "Origin", Value: "https://evil.example.com"})
	require.Empty(t, wBlocked.Header().Get("Access-Control-Allow-Origin"))
}

func TestDynamicCORSMWDefaultsToSameOrigin(t *testing.T) {
	h := server.Default()
	h.Use(DynamicCORSMW())
	h.GET("/ping", func(_ context.Context, c *app.RequestContext) {
		c.String(200, "pong")
	})
	w := ut.PerformRequest(h.Engine, "GET", "/ping", nil, ut.Header{Key: "Origin", Value: "https://any.example.com"})
	require.Equal(t, 200, w.Code)
	require.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
}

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
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
)

func TestApplyModelDefaultMaxTokens(t *testing.T) {
	cfg := &config.Model{MaxTokens: 8192}

	assert.Nil(t, applyModelDefaultMaxTokens(nil, nil))
	assert.Nil(t, applyModelDefaultMaxTokens(&config.Model{MaxTokens: 0}, nil))

	got := applyModelDefaultMaxTokens(cfg, nil)
	require.NotNil(t, got)
	assert.Equal(t, 8192, got.MaxTokens)

	orig := &LLMParams{MaxTokens: 0}
	got = applyModelDefaultMaxTokens(cfg, orig)
	assert.Equal(t, 8192, got.MaxTokens)
	assert.Equal(t, 0, orig.MaxTokens, "caller LLMParams must not be mutated")

	override := &LLMParams{MaxTokens: 1024}
	got = applyModelDefaultMaxTokens(cfg, override)
	assert.Equal(t, 1024, got.MaxTokens)
}

func TestNewModelHTTPClient_TLSAndProxy(t *testing.T) {
	cDefault := newModelHTTPClient(&config.Model{})
	trDefault := cDefault.Transport.(*http.Transport)
	assert.NotNil(t, trDefault.Proxy)
	assert.True(t, trDefault.TLSClientConfig == nil || !trDefault.TLSClientConfig.InsecureSkipVerify)

	cSkip := newModelHTTPClient(&config.Model{SkipTLSVerify: true})
	trSkip := cSkip.Transport.(*http.Transport)
	require.NotNil(t, trSkip.TLSClientConfig)
	assert.True(t, trSkip.TLSClientConfig.InsecureSkipVerify)
	assert.NotNil(t, trSkip.Proxy)

	t.Setenv("HTTP_PROXY", "http://127.0.0.1:8080")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8443")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")
	t.Setenv("NO_PROXY", "localhost,.internal,10.0.0.0/8,exact.example.com:8443")
	t.Setenv("no_proxy", "")

	checkProxy := func(rawURL string, want string) {
		t.Helper()
		u, err := url.Parse(rawURL)
		require.NoError(t, err)
		got, err := modelProxyFromEnvironment(&http.Request{URL: u})
		require.NoError(t, err)
		if want == "" {
			assert.Nil(t, got, rawURL)
		} else {
			require.NotNil(t, got, rawURL)
			assert.Equal(t, want, got.String(), rawURL)
		}
	}

	checkProxy("http://api.openai.com/v1/chat", "http://127.0.0.1:8080")
	checkProxy("https://api.openai.com/v1/chat", "http://127.0.0.1:8443")
	checkProxy("https://localhost/v1", "")
	checkProxy("https://svc.internal/v1", "")
	checkProxy("http://10.1.2.3:11434/api/chat", "")
	checkProxy("https://exact.example.com:8443/v1", "")
	checkProxy("https://exact.example.com:9443/v1", "http://127.0.0.1:8443")
}

func TestModelProxyFromEnvironment_LowercaseAndWildcard(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", "")
	t.Setenv("https_proxy", "127.0.0.1:9999")
	t.Setenv("no_proxy", "")

	u, _ := url.Parse("https://api.anthropic.com/v1/messages")
	got, err := modelProxyFromEnvironment(&http.Request{URL: u})
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "http://127.0.0.1:9999", got.String())

	t.Setenv("no_proxy", "*")
	got, err = modelProxyFromEnvironment(&http.Request{URL: u})
	require.NoError(t, err)
	assert.Nil(t, got)
}

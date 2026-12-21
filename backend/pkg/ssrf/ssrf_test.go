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

package ssrf

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateURL(t *testing.T) {
	t.Setenv(envAllowPrivateNetwork, "")
	t.Setenv(envAllowHosts, "")
	t.Setenv(envAllowCIDRs, "")

	assert.NoError(t, ValidateURL("https://example.com/path"))
	assert.NoError(t, ValidateURL("http://8.8.8.8/api"))

	blocked := []string{
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO",
		"ftp://example.com/a",
		"http://127.0.0.1:8080/health",
		"http://[::1]:8080/",
		"http://[::ffff:127.0.0.1]:8080/",
		"http://10.0.0.1/",
		"http://172.16.0.5/",
		"http://192.168.1.1/",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://0.0.0.0/",
		"http:///nohost",
	}
	for _, u := range blocked {
		assert.Error(t, ValidateURL(u), "expected blocked: %s", u)
	}
}

func TestAllowPrivateNetworkStillBlocksMetadata(t *testing.T) {
	t.Setenv(envAllowPrivateNetwork, "true")
	t.Setenv(envAllowHosts, "")
	t.Setenv(envAllowCIDRs, "")

	assert.NoError(t, ValidateURL("http://127.0.0.1:11434/api/tags"))
	assert.NoError(t, ValidateURL("http://192.168.1.10/api"))
	assert.Error(t, ValidateURL("http://169.254.169.254/latest/meta-data/"))
	assert.Error(t, ValidateURL("http://100.100.100.200/latest/meta-data/"))
	assert.Error(t, ValidateURL("http://[::ffff:169.254.169.254]/"))
}

func TestAllowHostsAndCIDRs(t *testing.T) {
	t.Setenv(envAllowPrivateNetwork, "")
	t.Setenv(envAllowHosts, "ollama,*.internal.corp")
	t.Setenv(envAllowCIDRs, "10.20.0.0/16")

	assert.NoError(t, ValidateURL("http://ollama:11434/api/chat"))
	assert.NoError(t, ValidateURL("http://api.internal.corp/v1"))
	assert.NoError(t, ValidateURL("http://10.20.1.5/service"))
	assert.Error(t, ValidateURL("http://10.21.1.5/service"))
	assert.True(t, isHostAllowed("ollama"))
	assert.True(t, isHostAllowed("api.internal.corp"))
	assert.False(t, isHostAllowed("internal.corp"))
}

func TestNewSafeHTTPClientBlocksLoopback(t *testing.T) {
	t.Setenv(envAllowPrivateNetwork, "")
	t.Setenv(envAllowHosts, "")
	t.Setenv(envAllowCIDRs, "")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cli := NewSafeHTTPClient(0)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	_, err = cli.Do(req)
	assert.Error(t, err)

	// IPv4-mapped IPv6
	assert.True(t, IsBlockedIP(net.ParseIP("::ffff:127.0.0.1")))
	assert.False(t, IsBlockedIP(net.ParseIP("93.184.216.34")))
}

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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtDBPolicyIsolatedFromHTTPPolicy(t *testing.T) {
	t.Cleanup(func() {
		SetPolicyProvider(nil)
		SetExtDBPolicyProvider(nil)
	})

	// Allow all private networks for HTTP SSRF, keep ExtDB strictly locked down.
	SetPolicyProvider(func() SSRFPolicy {
		return SSRFPolicy{AllowPrivateNetwork: true}
	})
	SetExtDBPolicyProvider(func() SSRFPolicy {
		return SSRFPolicy{}
	})

	require.False(t, IsBlockedIP(net.ParseIP("10.0.0.5")))

	_, err := SafeDialExtDBContext(context.Background(), "tcp", "10.0.0.5:5432")
	require.Error(t, err)
	require.Contains(t, err.Error(), "blocked connection")
}

func TestExtDBAllowsExplicitPrivateCIDRAndBlocksMetadata(t *testing.T) {
	t.Cleanup(func() {
		SetExtDBPolicyProvider(nil)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()
	go func() {
		if c, aErr := ln.Accept(); aErr == nil {
			_ = c.Close()
		}
	}()

	SetExtDBPolicyProvider(func() SSRFPolicy {
		return SSRFPolicy{
			AllowPrivateNetwork: true,
			AllowCIDRs:          "169.254.169.254/32,127.0.0.1/32",
			AllowHosts:          "169.254.169.254,db.internal",
		}
	})

	// Cloud metadata endpoint is unconditionally blocked even if allowlisted.
	_, err = SafeDialExtDBContext(context.Background(), "tcp", "169.254.169.254:80")
	require.Error(t, err)
	require.Contains(t, err.Error(), "metadata")

	// Loopback listener succeeds under explicit allowlist.
	conn, err := SafeDialExtDBContext(context.Background(), "tcp", ln.Addr().String())
	require.NoError(t, err)
	_ = conn.Close()
}

func TestExtDBHostWildcardAndNewlineSeparators(t *testing.T) {
	p := SSRFPolicy{
		AllowHosts: "db.internal\n*.pg.local",
		AllowCIDRs: "10.10.0.0/16\n192.168.1.5",
	}
	require.True(t, isHostAllowedWithPolicy("db.internal", p))
	require.True(t, isHostAllowedWithPolicy("read.pg.local", p))
	require.False(t, isHostAllowedWithPolicy("pg.local", p))
	require.True(t, isIPInAllowedCIDRsWithPolicy(net.ParseIP("10.10.2.3"), p))
	require.True(t, isIPInAllowedCIDRsWithPolicy(net.ParseIP("192.168.1.5"), p))
	require.False(t, isIPInAllowedCIDRsWithPolicy(net.ParseIP("192.168.1.6"), p))
}

func TestValidateCIDRs(t *testing.T) {
	require.NoError(t, ValidateCIDRs(""))
	require.NoError(t, ValidateCIDRs("10.0.0.0/8, 192.168.1.1\n172.16.0.0/12"))
	require.Error(t, ValidateCIDRs("10.0.0.0/99"))
	require.Error(t, ValidateCIDRs("not-an-ip"))
}

func TestHTTPPolicyIgnoresEnvAndFailsClosed(t *testing.T) {
	t.Cleanup(func() { SetPolicyProvider(nil) })
	SetPolicyProvider(nil)
	t.Setenv("SSRF_ALLOW_PRIVATE_NETWORK", "true")
	t.Setenv("SSRF_ALLOW_HOSTS", "internal.local")
	t.Setenv("SSRF_ALLOW_CIDRS", "10.0.0.0/8")

	p := currentHTTPPolicy()
	require.False(t, p.AllowPrivateNetwork)
	require.Empty(t, p.AllowHosts)
	require.Empty(t, p.AllowCIDRs)
	require.True(t, IsBlockedIP(net.ParseIP("10.0.0.5")))
}

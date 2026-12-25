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
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	envAllowPrivateNetwork = "SSRF_ALLOW_PRIVATE_NETWORK"
	envAllowHosts          = "SSRF_ALLOW_HOSTS"
	envAllowCIDRs          = "SSRF_ALLOW_CIDRS"
	maxRedirects           = 10
)

var (
	metadataIPs = parseIPs(
		"169.254.169.254",
		"169.254.170.2",
		"100.100.100.200",
		"fd00:ec2::254",
	)
	privateCIDRs = parseCIDRs(
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"0.0.0.0/8",
		"fc00::/7",
		"fe80::/10",
		"::1/128",
	)
)

func parseIPs(values ...string) []net.IP {
	out := make([]net.IP, 0, len(values))
	for _, v := range values {
		if ip := net.ParseIP(v); ip != nil {
			out = append(out, normalizeIP(ip))
		}
	}
	return out
}

func parseCIDRs(values ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(values))
	for _, v := range values {
		if _, ipNet, err := net.ParseCIDR(strings.TrimSpace(v)); err == nil {
			out = append(out, ipNet)
		}
	}
	return out
}

func normalizeIP(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}

// SSRFPolicy overrides env-based SSRF settings when configured in Admin UI.
type SSRFPolicy struct {
	AllowPrivateNetwork bool
	AllowHosts          string
	AllowCIDRs          string
}

var (
	dynamicPolicyProvider      atomic.Pointer[func() SSRFPolicy]
	dynamicExtDBPolicyProvider atomic.Pointer[func() SSRFPolicy]
)

// SetPolicyProvider registers a lock-free dynamic SSRF policy provider for HTTP/plugin outbound calls.
func SetPolicyProvider(fn func() SSRFPolicy) {
	if fn == nil {
		dynamicPolicyProvider.Store(nil)
		return
	}
	dynamicPolicyProvider.Store(&fn)
}

// SetExtDBPolicyProvider registers a lock-free dynamic SSRF policy provider strictly
// for external relational database connections (isolated from HTTP/plugin SSRF settings).
func SetExtDBPolicyProvider(fn func() SSRFPolicy) {
	if fn == nil {
		dynamicExtDBPolicyProvider.Store(nil)
		return
	}
	dynamicExtDBPolicyProvider.Store(&fn)
}

func currentHTTPPolicy() SSRFPolicy {
	if p := dynamicPolicyProvider.Load(); p != nil && *p != nil {
		return (*p)()
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv(envAllowPrivateNetwork)))
	return SSRFPolicy{
		AllowPrivateNetwork: v == "true" || v == "1" || v == "yes",
		AllowHosts:          os.Getenv(envAllowHosts),
		AllowCIDRs:          os.Getenv(envAllowCIDRs),
	}
}

func currentExtDBPolicy() SSRFPolicy {
	if p := dynamicExtDBPolicyProvider.Load(); p != nil && *p != nil {
		return (*p)()
	}
	return SSRFPolicy{}
}

func splitAllowlistEntries(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", ",")
	raw = strings.ReplaceAll(raw, "\n", ",")
	raw = strings.ReplaceAll(raw, ";", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ValidateCIDRs checks that every comma/newline-separated entry is a valid IP or CIDR block.
func ValidateCIDRs(raw string) error {
	for _, entry := range splitAllowlistEntries(raw) {
		if !strings.Contains(entry, "/") {
			if net.ParseIP(entry) == nil {
				return fmt.Errorf("invalid ip or cidr entry: %q", entry)
			}
			continue
		}
		if _, _, err := net.ParseCIDR(entry); err != nil {
			return fmt.Errorf("invalid cidr entry %q: %w", entry, err)
		}
	}
	return nil
}

func isHostAllowedWithPolicy(host string, policy SSRFPolicy) bool {
	entries := splitAllowlistEntries(policy.AllowHosts)
	if len(entries) == 0 {
		return false
	}
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, entry := range entries {
		pattern := strings.ToLower(strings.TrimSuffix(entry, "."))
		if pattern == "" {
			continue
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := pattern[1:] // ".example.com"
			if strings.HasSuffix(h, suffix) && len(h) > len(suffix) {
				return true
			}
			continue
		}
		if h == pattern {
			return true
		}
	}
	return false
}

func isIPInAllowedCIDRsWithPolicy(ip net.IP, policy SSRFPolicy) bool {
	entries := splitAllowlistEntries(policy.AllowCIDRs)
	if len(entries) == 0 {
		return false
	}
	nip := normalizeIP(ip)
	for _, entry := range entries {
		if !strings.Contains(entry, "/") {
			if allowed := net.ParseIP(entry); allowed != nil && normalizeIP(allowed).Equal(nip) {
				return true
			}
			continue
		}
		if _, ipNet, err := net.ParseCIDR(entry); err == nil && ipNet.Contains(nip) {
			return true
		}
	}
	return false
}

func isHostAllowed(host string) bool {
	return isHostAllowedWithPolicy(host, currentHTTPPolicy())
}

func isIPInAllowedCIDRs(ip net.IP) bool {
	return isIPInAllowedCIDRsWithPolicy(ip, currentHTTPPolicy())
}

func isMetadataIP(ip net.IP) bool {
	nip := normalizeIP(ip)
	for _, m := range metadataIPs {
		if m.Equal(nip) {
			return true
		}
	}
	return false
}

func isBlockedIPWithPolicy(ip net.IP, policy SSRFPolicy, strictMetadata bool) bool {
	if ip == nil {
		return true
	}
	nip := normalizeIP(ip)
	if strictMetadata && isMetadataIP(nip) {
		return true
	}
	if isIPInAllowedCIDRsWithPolicy(nip, policy) {
		return false
	}
	// Cloud instance metadata endpoints are always blocked unless explicitly allowlisted via CIDR or host (HTTP policy only).
	if isMetadataIP(nip) {
		return true
	}
	if nip.IsUnspecified() || nip.IsMulticast() {
		return true
	}
	if policy.AllowPrivateNetwork {
		return false
	}
	if nip.IsLoopback() || nip.IsLinkLocalUnicast() || nip.IsLinkLocalMulticast() || nip.IsPrivate() {
		return true
	}
	for _, n := range privateCIDRs {
		if n.Contains(nip) {
			return true
		}
	}
	return false
}

// IsBlockedIP reports whether ip must be blocked for outbound HTTP requests under
// the current SSRF policy configuration.
func IsBlockedIP(ip net.IP) bool {
	return isBlockedIPWithPolicy(ip, currentHTTPPolicy(), false)
}

// SafeDialExtDBContext dials an external relational database TCP endpoint using the
// isolated ExtDB SSRF policy. Cloud metadata IPs are unconditionally blocked even if
// AllowPrivateNetwork, AllowHosts, or AllowCIDRs is configured.
func SafeDialExtDBContext(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	policy := currentExtDBPolicy()
	return safeDialWithPolicy(ctx, dialer, network, addr, policy, true, "external database")
}

func safeDialWithPolicy(
	ctx context.Context,
	dialer *net.Dialer,
	network, addr string,
	policy SSRFPolicy,
	strictMetadata bool,
	label string,
) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	hostAllowed := isHostAllowedWithPolicy(host, policy)

	if ip := net.ParseIP(host); ip != nil {
		if strictMetadata && isMetadataIP(ip) {
			return nil, fmt.Errorf("%s ssrf protection blocked metadata ip %s", label, ip.String())
		}
		if !hostAllowed && isBlockedIPWithPolicy(ip, policy, strictMetadata) {
			return nil, fmt.Errorf("%s ssrf protection blocked connection to %s", label, ip.String())
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(normalizeIP(ip).String(), port))
	}

	if hostAllowed && !strictMetadata {
		return dialer.DialContext(ctx, network, addr)
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no ip addresses resolved for host %s", host)
	}

	for _, ipAddr := range ips {
		if strictMetadata && isMetadataIP(ipAddr.IP) {
			return nil, fmt.Errorf("%s ssrf protection blocked metadata ip %s (%s)", label, host, ipAddr.IP.String())
		}
		if !hostAllowed && isBlockedIPWithPolicy(ipAddr.IP, policy, strictMetadata) {
			return nil, fmt.Errorf("%s ssrf protection blocked connection to %s (%s)", label, host, ipAddr.IP.String())
		}
	}

	var lastErr error
	for _, ipAddr := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(normalizeIP(ipAddr.IP).String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

// ValidateURL verifies that rawURL uses http or https and targets a valid host.
// For IP-literal hosts, it also enforces the IP blocklist immediately.
func ValidateURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("disallowed url scheme: %q (only http and https are allowed)", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("url host is empty")
	}
	if isHostAllowed(host) {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && IsBlockedIP(ip) {
		return fmt.Errorf("disallowed target ip address: %s", host)
	}
	return nil
}

// CheckRedirect validates every redirect hop against the SSRF policy and caps redirect depth.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if err := ValidateURL(req.URL.String()); err != nil {
		return err
	}
	return nil
}

// NewSafeTransport clones base (or http.DefaultTransport) and wraps DialContext
// so DNS resolution happens once and every resolved IP is verified before connecting.
func NewSafeTransport(base *http.Transport) *http.Transport {
	var tr *http.Transport
	if base != nil {
		tr = base.Clone()
	} else if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = dt.Clone()
	} else {
		tr = &http.Transport{}
	}

	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if isHostAllowed(host) {
			return dialer.DialContext(ctx, network, addr)
		}

		if ip := net.ParseIP(host); ip != nil {
			if IsBlockedIP(ip) {
				return nil, fmt.Errorf("ssrf protection blocked connection to %s", ip.String())
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(normalizeIP(ip).String(), port))
		}

		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no ip addresses resolved for host %s", host)
		}

		for _, ipAddr := range ips {
			if IsBlockedIP(ipAddr.IP) {
				return nil, fmt.Errorf("ssrf protection blocked connection to %s (%s)", host, ipAddr.IP.String())
			}
		}

		var lastErr error
		for _, ipAddr := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(normalizeIP(ipAddr.IP).String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}

	return tr
}

// NewSafeHTTPClient constructs an *http.Client protected against SSRF and unsafe redirects.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		Transport:     NewSafeTransport(nil),
		CheckRedirect: CheckRedirect,
	}
}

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
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
)

// newModelHTTPClient creates an HTTP client for LLM provider requests that
// honors HTTP_PROXY / HTTPS_PROXY / NO_PROXY (including lowercase variants)
// and optionally skips TLS certificate verification when cfg.SkipTLSVerify is set.
func newModelHTTPClient(cfg *config.Model) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = modelProxyFromEnvironment

	if cfg != nil && cfg.SkipTLSVerify {
		if transport.TLSClientConfig != nil {
			transport.TLSClientConfig = transport.TLSClientConfig.Clone()
			transport.TLSClientConfig.InsecureSkipVerify = true // #nosec G402 -- explicitly enabled per model in admin config
		} else {
			transport.TLSClientConfig = &tls.Config{
				InsecureSkipVerify: true, // #nosec G402 -- explicitly enabled per model in admin config
			}
		}
	}

	return &http.Client{Transport: transport}
}

// applyModelDefaultMaxTokens returns params with MaxTokens filled from
// cfg.MaxTokens when the caller did not specify a positive MaxTokens value.
// It never mutates the caller's LLMParams pointer.
func applyModelDefaultMaxTokens(cfg *config.Model, params *LLMParams) *LLMParams {
	if cfg == nil || cfg.MaxTokens <= 0 {
		return params
	}
	if params == nil {
		return &LLMParams{MaxTokens: int(cfg.MaxTokens)}
	}
	if params.MaxTokens > 0 {
		return params
	}
	copied := *params
	copied.MaxTokens = int(cfg.MaxTokens)
	return &copied
}

// modelProxyFromEnvironment resolves proxy settings dynamically from
// HTTP_PROXY/HTTPS_PROXY/NO_PROXY (and lowercase variants) without Go's
// process-wide sync.Once cache, falling back to direct connections.
func modelProxyFromEnvironment(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	scheme := strings.ToLower(req.URL.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, nil
	}

	if shouldBypassProxy(req.URL, firstNonEmptyEnv("NO_PROXY", "no_proxy")) {
		return nil, nil
	}

	var rawProxy string
	if scheme == "https" {
		rawProxy = firstNonEmptyEnv("HTTPS_PROXY", "https_proxy")
	} else {
		rawProxy = firstNonEmptyEnv("HTTP_PROXY", "http_proxy")
	}
	if rawProxy == "" {
		return nil, nil
	}
	if !strings.Contains(rawProxy, "://") {
		rawProxy = "http://" + rawProxy
	}
	return url.Parse(rawProxy)
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func shouldBypassProxy(target *url.URL, noProxy string) bool {
	if noProxy == "" {
		return false
	}
	host := strings.ToLower(target.Hostname())
	port := target.Port()
	if port == "" {
		if strings.EqualFold(target.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	targetIP := net.ParseIP(host)

	for _, entry := range strings.Split(noProxy, ",") {
		p := strings.ToLower(strings.TrimSpace(entry))
		if p == "" {
			continue
		}
		if p == "*" {
			return true
		}
		if targetIP != nil && strings.Contains(p, "/") {
			if _, cidr, err := net.ParseCIDR(p); err == nil && cidr.Contains(targetIP) {
				return true
			}
			continue
		}
		pHost, pPort := p, ""
		if h, pt, err := net.SplitHostPort(p); err == nil {
			pHost, pPort = h, pt
		}
		if pPort != "" && pPort != port {
			continue
		}
		if pHost == host {
			return true
		}
		if strings.HasPrefix(pHost, ".") {
			if strings.HasSuffix(host, pHost) || host == pHost[1:] {
				return true
			}
		} else if strings.HasSuffix(host, "."+pHost) {
			return true
		}
	}
	return false
}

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
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
)

// SecurityHeadersMW attaches baseline HTTP security headers to every response.
func SecurityHeadersMW() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Next(ctx)
	}
}

type ipRateWindow struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	requests map[string][]time.Time
}

func newIPRateWindow(limit int, window time.Duration) *ipRateWindow {
	return &ipRateWindow{
		limit:    limit,
		window:   window,
		requests: make(map[string][]time.Time),
	}
}

func (r *ipRateWindow) allow(ip string, now time.Time) (allowed bool, remaining int, resetSec int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cutoff := now.Add(-r.window)
	ts := r.requests[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.requests[ip] = kept
		retryAfter := int64(r.window.Seconds())
		if len(kept) > 0 {
			if delta := int64(kept[0].Add(r.window).Sub(now).Seconds()) + 1; delta > 0 {
				retryAfter = delta
			}
		}
		return false, 0, retryAfter
	}
	kept = append(kept, now)
	r.requests[ip] = kept
	// Opportunistic cleanup to keep memory bounded under high-cardinality IPs.
	if len(r.requests) > 4096 {
		for k, v := range r.requests {
			if len(v) == 0 || !v[len(v)-1].After(cutoff) {
				delete(r.requests, k)
			}
		}
	}
	return true, r.limit - len(kept), int64(r.window.Seconds())
}

// LoginRateLimitMW applies a lightweight per-IP sliding-window rate limit to login endpoints.
func LoginRateLimitMW(limit int, window time.Duration) app.HandlerFunc {
	if limit <= 0 {
		limit = 20
	}
	if window <= 0 {
		window = time.Minute
	}
	limiter := newIPRateWindow(limit, window)
	return func(ctx context.Context, c *app.RequestContext) {
		ip := c.ClientIP()
		if ip == "" {
			ip = "unknown"
		}
		allowed, remaining, retryAfter := limiter.allow(ip, time.Now())
		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			c.Header("Retry-After", strconv.FormatInt(retryAfter, 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, map[string]any{
				"code": http.StatusTooManyRequests,
				"msg":  "too many login attempts, please retry later",
			})
			return
		}
		c.Next(ctx)
	}
}

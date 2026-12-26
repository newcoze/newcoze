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

package cache

import (
	"os"
	"strings"
)

const defaultKeyPrefix = "newcoze"

// KeyPrefix returns the Redis key namespace prefix (REDIS_KEY_PREFIX, defaulting to "newcoze").
func KeyPrefix() string {
	if p := strings.Trim(strings.TrimSpace(os.Getenv("REDIS_KEY_PREFIX")), ":"); p != "" {
		return p
	}
	return defaultKeyPrefix
}

// FormatKey builds a standardized Redis key: "<prefix>:<domain>:<parts...>".
func FormatKey(domain string, parts ...string) string {
	segs := make([]string, 0, len(parts)+2)
	segs = append(segs, KeyPrefix(), domain)
	segs = append(segs, parts...)
	return strings.Join(segs, ":")
}

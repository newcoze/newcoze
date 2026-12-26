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

package coderunner

import (
	"os"
	"strings"
)

// allowedSubprocessEnvKeys restricts subprocess environments to safe runtime variables
// so server secrets (CONFIG_ENCRYPT_KEY, POSTGRES_PASSWORD, REDIS_PASSWORD, etc.)
// are never leaked to user-supplied code executions.
var allowedSubprocessEnvKeys = map[string]struct{}{
	"PATH":             {},
	"HOME":             {},
	"TMPDIR":           {},
	"TEMP":             {},
	"TMP":              {},
	"LANG":             {},
	"LC_ALL":           {},
	"LC_CTYPE":         {},
	"TZ":               {},
	"DENO_DIR":         {},
	"PYTHONUTF8":       {},
	"PYTHONIOENCODING": {},
	"VIRTUAL_ENV":      {},
	"SSL_CERT_FILE":    {},
	"SSL_CERT_DIR":     {},
}

// SafeSubprocessEnv returns a scrubbed copy of the process environment containing
// only allowlisted runtime variables.
func SafeSubprocessEnv() []string {
	raw := os.Environ()
	out := make([]string, 0, len(allowedSubprocessEnvKeys))
	for _, kv := range raw {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, allowed := allowedSubprocessEnvKeys[key]; allowed {
			out = append(out, kv)
		}
	}
	return out
}

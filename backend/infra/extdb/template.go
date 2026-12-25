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

package extdb

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// customSQLVarRegexp matches '{{var}}', `{{var}}`, or bare {{var}} (with optional dot/index paths).
// EVERY match is converted into a single parameterized placeholder with zero raw string interpolation.
var customSQLVarRegexp = regexp.MustCompile("(?:'\\{\\{\\s*([a-zA-Z_][a-zA-Z0-9_]*(?:\\.[a-zA-Z_][a-zA-Z0-9_]*|\\[\\d+\\])*)\\s*\\}\\}'|`\\{\\{\\s*([a-zA-Z_][a-zA-Z0-9_]*(?:\\.[a-zA-Z_][a-zA-Z0-9_]*|\\[\\d+\\])*)\\s*\\}\\}`|\\{\\{\\s*([a-zA-Z_][a-zA-Z0-9_]*(?:\\.[a-zA-Z_][a-zA-Z0-9_]*|\\[\\d+\\])*)\\s*\\}\\})")

// RenderCustomSQL parses all {{var}} placeholders (quoted or unquoted) in sqlTemplate
// and replaces every occurrence with the target dialect's positional parameter marker
// ($1 / ? / @p1 / :1) paired with its typed bound argument.
func RenderCustomSQL(dialect Dialect, sqlTemplate string, params map[string]any) (string, []any, error) {
	if strings.TrimSpace(sqlTemplate) == "" {
		return "", nil, fmt.Errorf("sql template is empty")
	}
	if dialect == nil {
		return "", nil, fmt.Errorf("dialect is required")
	}

	args := make([]any, 0)
	var renderErr error
	var sb strings.Builder
	last := 0

	matches := customSQLVarRegexp.FindAllStringSubmatchIndex(sqlTemplate, -1)
	for _, m := range matches {
		sb.WriteString(sqlTemplate[last:m[0]])
		var expr string
		for g := 1; g <= 3; g++ {
			if m[2*g] >= 0 {
				expr = sqlTemplate[m[2*g]:m[2*g+1]]
				break
			}
		}
		val, ok := resolveParamPath(params, expr)
		if !ok {
			renderErr = fmt.Errorf("missing sql parameter %q", expr)
			break
		}
		args = append(args, val)
		sb.WriteString(dialect.Placeholder(len(args)))
		last = m[1]
	}
	if renderErr != nil {
		return "", nil, renderErr
	}
	sb.WriteString(sqlTemplate[last:])
	return sb.String(), args, nil
}

func resolveParamPath(root map[string]any, path string) (any, bool) {
	if root == nil {
		return nil, false
	}
	// Fast path for flat keys.
	if v, ok := root[path]; ok {
		return v, true
	}

	var cur any = root
	rest := path
	for rest != "" {
		if strings.HasPrefix(rest, ".") {
			rest = rest[1:]
		}
		if strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end <= 1 {
				return nil, false
			}
			idx, err := strconv.Atoi(rest[1:end])
			if err != nil || idx < 0 {
				return nil, false
			}
			arr, ok := cur.([]any)
			if !ok || idx >= len(arr) {
				return nil, false
			}
			cur = arr[idx]
			rest = rest[end+1:]
			continue
		}
		// Read next identifier token up to '.' or '['.
		end := len(rest)
		for i := 0; i < len(rest); i++ {
			if rest[i] == '.' || rest[i] == '[' {
				end = i
				break
			}
		}
		key := rest[:end]
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		val, exists := m[key]
		if !exists {
			return nil, false
		}
		cur = val
		rest = rest[end:]
	}
	return cur, true
}

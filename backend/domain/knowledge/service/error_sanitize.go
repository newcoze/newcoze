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

package service

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	codeMsgWrapperRe     = regexp.MustCompile(`code=\d+\s+message=`)
	hitDropCmpRe         = regexp.MustCompile(`hit_drop=([0-9.]+)\s*>\s*([0-9.]+)`)
	legacyGatePrefixRe   = regexp.MustCompile(`(?:knowledge release gate failed:\s*){2,}`)
	legacyGateSinglePref = regexp.MustCompile(`knowledge release gate failed:\s*gate failed:\s*`)
)

// sanitizePublicErrorMessage strips Go stack traces, /src/ build paths, goroutine dumps and
// nested "code=... message=" wrappers so persisted last_error / API error summaries stay readable.
func sanitizePublicErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return sanitizePublicErrorText(err.Error())
}

func sanitizePublicErrorText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := raw
	for _, marker := range []string{"\nstack=", "\nstack:", " stack=", "goroutine ", "\ncause=", " cause="} {
		if idx := strings.Index(s, marker); idx >= 0 {
			s = s[:idx]
		}
	}
	if idx := strings.Index(s, "panic:"); idx >= 0 {
		s = strings.TrimSpace(s[idx+len("panic:"):])
	}
	for i := 0; i < 8; i++ {
		next := strings.TrimSpace(codeMsgWrapperRe.ReplaceAllString(s, ""))
		if next == s {
			break
		}
		s = next
	}
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.Contains(ln, "/src/") || strings.Contains(ln, ".go:") || strings.Contains(ln, "goroutine ") {
			continue
		}
		kept = append(kept, ln)
	}
	s = strings.Join(kept, "; ")
	s = strings.TrimSpace(s)
	s = legacyGateSinglePref.ReplaceAllString(s, "gate failed: ")
	s = legacyGatePrefixRe.ReplaceAllString(s, "knowledge release gate failed: ")
	// 历史门禁错误中可能把 hit_rate 与阈值直接写成 hit_drop=0.0000 > 0.0500，
	// 清洗为不违背数值事实的描述，避免对外暴露自相矛盾的不等式。
	s = hitDropCmpRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := hitDropCmpRe.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		left, err1 := strconv.ParseFloat(sub[1], 64)
		right, err2 := strconv.ParseFloat(sub[2], 64)
		if err1 == nil && err2 == nil && left <= right {
			return "hit_drop=" + sub[1] + "（未超过阈值 max_hit_rate_drop=" + sub[2] + "）"
		}
		return m
	})
	if s == "" {
		return "操作失败，请稍后重试"
	}
	return s
}

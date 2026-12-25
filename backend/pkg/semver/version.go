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

package semver

import (
	"fmt"
	"regexp"
	"strconv"
)

var versionRe = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// Parse 解析严格 vX.Y.Z（每段 0..999999999，禁止前导 0）。
func Parse(s string) (major, minor, patch int64, err error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, 0, fmt.Errorf("invalid semver %q, expect vX.Y.Z without leading zeros", s)
	}
	major, _ = strconv.ParseInt(m[1], 10, 64)
	minor, _ = strconv.ParseInt(m[2], 10, 64)
	patch, _ = strconv.ParseInt(m[3], 10, 64)
	return major, minor, patch, nil
}

// Compare 按 major->minor->patch 数值比较，返回 -1/0/1；任一输入非法返回 err。
func Compare(a, b string) (int, error) {
	a1, a2, a3, err := Parse(a)
	if err != nil {
		return 0, err
	}
	b1, b2, b3, err := Parse(b)
	if err != nil {
		return 0, err
	}
	if a1 != b1 {
		if a1 < b1 {
			return -1, nil
		}
		return 1, nil
	}
	if a2 != b2 {
		if a2 < b2 {
			return -1, nil
		}
		return 1, nil
	}
	if a3 != b3 {
		if a3 < b3 {
			return -1, nil
		}
		return 1, nil
	}
	return 0, nil
}

// NextPatch 若 latest 为空返回 v1.0.0，否则 patch+1；latest 非法时返回空字符串（调用方保证已校验或处理空结果）。
func NextPatch(latest string) string {
	if latest == "" {
		return "v1.0.0"
	}
	maj, min, p, err := Parse(latest)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("v%d.%d.%d", maj, min, p+1)
}

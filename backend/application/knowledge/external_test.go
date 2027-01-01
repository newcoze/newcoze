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

package knowledge

import "testing"

func TestMaskHeaderValue(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: "****"},
		{name: "4_char_secret_not_leaked", in: "abcd", want: "****"},
		{name: "8_char_secret_not_leaked", in: "12345678", want: "****"},
		{name: "9_char_secret_keeps_last_4", in: "123456789", want: "****6789"},
		{name: "multibyte_short", in: "密钥测试一二三四", want: "****"},
		{name: "multibyte_long", in: "密钥前缀测试一二三四", want: "****一二三四"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := maskHeaderValue(tc.in); got != tc.want {
				t.Fatalf("maskHeaderValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

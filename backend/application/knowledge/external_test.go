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

import (
	"reflect"
	"testing"

	"github.com/newcoze/newcoze/backend/infra/extknowledge"
)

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

func TestMergeExternalConfigUpdateReplaceHeaders(t *testing.T) {
	existingJSON := `{"protocol":"dify","endpoint":"https://example.com/retrieval","headers":{"X-Keep":"secret-keep-1234","X-Remove":"secret-remove-5678"}}`

	t.Run("replace_headers deletes omitted key and preserves masked value", func(t *testing.T) {
		req := &UpdateExternalKnowledgeReq{
			ReplaceHeaders: true,
			ExternalConfig: &extknowledge.ExternalConfig{
				Headers: map[string]string{
					"X-Keep": "****1234",
					"X-New":  "fresh-value",
				},
			},
		}
		got := mergeExternalConfigUpdate(req, existingJSON)
		if got == nil {
			t.Fatal("expected non-nil merged config")
		}
		want := map[string]string{
			"X-Keep": "secret-keep-1234",
			"X-New":  "fresh-value",
		}
		if !reflect.DeepEqual(got.Headers, want) {
			t.Fatalf("merged headers = %#v, want %#v", got.Headers, want)
		}
	})

	t.Run("replace_headers with empty map deletes all keys", func(t *testing.T) {
		req := &UpdateExternalKnowledgeReq{
			ReplaceHeaders: true,
			ExternalConfig: &extknowledge.ExternalConfig{
				Headers: map[string]string{},
			},
		}
		got := mergeExternalConfigUpdate(req, existingJSON)
		if got == nil {
			t.Fatal("expected non-nil merged config")
		}
		if got.Headers != nil {
			t.Fatalf("merged headers = %#v, want nil", got.Headers)
		}
	})

	t.Run("replace_headers with nil ExternalConfig deletes all keys", func(t *testing.T) {
		req := &UpdateExternalKnowledgeReq{
			ReplaceHeaders: true,
		}
		got := mergeExternalConfigUpdate(req, existingJSON)
		if got == nil {
			t.Fatal("expected non-nil merged config")
		}
		if got.Headers != nil {
			t.Fatalf("merged headers = %#v, want nil", got.Headers)
		}
	})

	t.Run("default merge preserves existing keys not in request", func(t *testing.T) {
		req := &UpdateExternalKnowledgeReq{
			ExternalConfig: &extknowledge.ExternalConfig{
				Headers: map[string]string{
					"X-Keep": "****1234",
					"X-New":  "fresh-value",
				},
			},
		}
		got := mergeExternalConfigUpdate(req, existingJSON)
		if got == nil {
			t.Fatal("expected non-nil merged config")
		}
		want := map[string]string{
			"X-Keep":   "secret-keep-1234",
			"X-Remove": "secret-remove-5678",
			"X-New":    "fresh-value",
		}
		if !reflect.DeepEqual(got.Headers, want) {
			t.Fatalf("merged headers = %#v, want %#v", got.Headers, want)
		}
	})
}

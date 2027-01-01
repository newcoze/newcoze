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

package vo

import (
	"encoding/json"
	"testing"
)

func TestBlockInputUnmarshalJSONNumericLiteralInference(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantType VariableType
	}{
		{
			name:     "integer_literal",
			raw:      `{"type":"literal","content":42}`,
			wantType: VariableTypeInteger,
		},
		{
			name:     "negative_integer_literal",
			raw:      `{"type":"literal","content":-7}`,
			wantType: VariableTypeInteger,
		},
		{
			name:     "float_literal",
			raw:      `{"type":"literal","content":3.14}`,
			wantType: VariableTypeFloat,
		},
		{
			name:     "small_float_literal",
			raw:      `{"type":"literal","content":0.5}`,
			wantType: VariableTypeFloat,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var bi BlockInput
			if err := json.Unmarshal([]byte(tc.raw), &bi); err != nil {
				t.Fatalf("Unmarshal failed: %v", err)
			}
			if bi.Type != tc.wantType {
				t.Fatalf("BlockInput.Type = %q, want %q", bi.Type, tc.wantType)
			}
			if bi.Value == nil || bi.Value.Type != BlockInputValueTypeLiteral {
				t.Fatalf("unexpected BlockInput.Value: %#v", bi.Value)
			}
		})
	}
}

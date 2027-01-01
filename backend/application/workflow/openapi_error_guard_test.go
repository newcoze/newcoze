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

package workflow

import (
	"strings"
	"testing"
)

func TestCleanParamMsgMultiByteRunes(t *testing.T) {
	// 150 Chinese characters = 450 bytes (>300 bytes) but 150 runes (<300 runes).
	// Previously panicked with slice bounds out of range [:300] with capacity 150.
	shortMultiByte := strings.Repeat("中", 150)
	if len(shortMultiByte) <= 300 {
		t.Fatalf("expected byte length > 300, got %d", len(shortMultiByte))
	}
	got := cleanParamMsg(shortMultiByte)
	if got != shortMultiByte {
		t.Fatalf("expected unchanged message of 150 runes, got %d runes", len([]rune(got)))
	}

	// 350 Chinese characters should be safely truncated to 300 runes without breaking UTF-8.
	longMultiByte := strings.Repeat("文", 350)
	gotLong := cleanParamMsg(longMultiByte)
	if runes := []rune(gotLong); len(runes) != 300 {
		t.Fatalf("expected 300 runes, got %d", len(runes))
	}
	if gotLong != strings.Repeat("文", 300) {
		t.Fatalf("unexpected truncated content")
	}
}

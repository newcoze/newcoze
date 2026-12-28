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
	"archive/zip"
	"bytes"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

func TestNormalizeFilePathAndSlug(t *testing.T) {
	validPaths := map[string]string{
		"a.csv":            "a.csv",
		"/reports/q1.csv":  "reports/q1.csv",
		"dir//sub/doc.md":  "dir/sub/doc.md",
	}
	for in, want := range validPaths {
		got, err := NormalizeFilePath(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeFilePath(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "../etc/passwd", "a/../../b", "a\\b.txt", "a\x00b"} {
		if _, err := NormalizeFilePath(bad); err == nil {
			t.Fatalf("expected NormalizeFilePath(%q) to fail", bad)
		}
	}

	if s, err := NormalizeSlug("Sales_Data-01", ""); err != nil || s != "sales_data-01" {
		t.Fatalf("unexpected slug: %q, %v", s, err)
	}
	if _, err := NormalizeSlug("../bad", ""); err == nil {
		t.Fatalf("expected invalid slug error")
	}
}

func TestExtractSafeZipRejectsSymlinksAndTraversal(t *testing.T) {
	// 1. Valid zip succeeds.
	var validBuf bytes.Buffer
	zw := zip.NewWriter(&validBuf)
	w, _ := zw.Create("docs/readme.md")
	_, _ = w.Write([]byte("# Hello"))
	_ = zw.Close()

	items, err := ExtractSafeZipEntries(validBuf.Bytes(), "imported")
	if err != nil {
		t.Fatalf("valid zip failed: %v", err)
	}
	if len(items) != 1 || items[0].Path != "imported/docs/readme.md" {
		t.Fatalf("unexpected items: %#v", items)
	}

	// 2. Zip with symlink MUST be rejected.
	var symBuf bytes.Buffer
	zw2 := zip.NewWriter(&symBuf)
	hdr := &zip.FileHeader{Name: "evil_link"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w2, _ := zw2.CreateHeader(hdr)
	_, _ = w2.Write([]byte("/etc/passwd"))
	_ = zw2.Close()

	if _, err := ExtractSafeZipEntries(symBuf.Bytes(), ""); err == nil {
		t.Fatalf("expected symlink zip to be rejected")
	}
}

func TestSandboxBlobSigningAndVerification(t *testing.T) {
	if err := secretbox.SetMasterKeyString("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatalf("set key: %v", err)
	}
	sha := strings.Repeat("a", 64)
	signedURL, err := SignSandboxBlobURL("http://newcoze-server:8888", sha, 5*time.Minute)
	if err != nil {
		t.Fatalf("SignSandboxBlobURL: %v", err)
	}
	u, err := url.Parse(signedURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	exp, _ := strconv.ParseInt(u.Query().Get("exp"), 10, 64)
	sig := u.Query().Get("sig")

	if !VerifySandboxBlobSignature(sha, exp, sig) {
		t.Fatalf("expected valid signature")
	}
	if VerifySandboxBlobSignature(strings.Repeat("b", 64), exp, sig) {
		t.Fatalf("expected tampered sha to fail verification")
	}
	if VerifySandboxBlobSignature(sha, time.Now().Add(-time.Minute).Unix(), sig) {
		t.Fatalf("expected expired signature to fail verification")
	}
}

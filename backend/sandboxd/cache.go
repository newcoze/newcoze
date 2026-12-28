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

package sandboxd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

const (
	defaultMaxCacheBytes = 2 << 30 // 2 GiB
	maxSingleBlobBytes   = 256 << 20
)

type cacheEntry struct {
	sha        string
	size       int64
	lastAccess int64
}

type inflightDownload struct {
	done chan struct{}
	err  error
}

// BlobCache stores immutable read-only workspace file blobs keyed by SHA-256 digest.
// Because workspace files are read-only and content-addressed, blobs can be safely
// cached across concurrent sandbox runs and linked read-only into /workspace/<slug>.
type BlobCache struct {
	dir        string
	maxBytes   int64
	httpClient *http.Client

	mu       sync.Mutex
	entries  map[string]*cacheEntry
	total    int64
	inflight map[string]*inflightDownload
}

// NewBlobCache initializes or reloads an on-disk SHA-256 read-only blob cache.
func NewBlobCache(dir string, maxBytes int64) (*BlobCache, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxCacheBytes
	}
	blobsDir := filepath.Join(dir, "blobs")
	if err := os.MkdirAll(blobsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create blob cache dir: %w", err)
	}
	c := &BlobCache{
		dir:      blobsDir,
		maxBytes: maxBytes,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		entries:  make(map[string]*cacheEntry),
		inflight: make(map[string]*inflightDownload),
	}
	// Scan existing cached blobs so restarts keep warm cache accounting.
	if dirents, err := os.ReadDir(blobsDir); err == nil {
		for _, de := range dirents {
			if de.IsDir() {
				continue
			}
			name := de.Name()
			if !isValidSHA256(name) {
				_ = os.Remove(filepath.Join(blobsDir, name))
				continue
			}
			if info, statErr := de.Info(); statErr == nil {
				c.entries[name] = &cacheEntry{
					sha:        name,
					size:       info.Size(),
					lastAccess: info.ModTime().UnixNano(),
				}
				c.total += info.Size()
			}
		}
		c.evictLocked()
	}
	return c, nil
}

// Stats returns the current cached blob count and total byte size.
func (c *BlobCache) Stats() (int, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.total
}

// EnsureBlob ensures the immutable blob for shaHex exists in cache and returns its path.
func (c *BlobCache) EnsureBlob(ctx context.Context, shaHex, downloadURL string) (string, error) {
	shaHex = strings.ToLower(strings.TrimSpace(shaHex))
	if !isValidSHA256(shaHex) {
		return "", fmt.Errorf("invalid sha256 digest: %q", shaHex)
	}
	blobPath := filepath.Join(c.dir, shaHex)

	c.mu.Lock()
	if ent, ok := c.entries[shaHex]; ok {
		if _, err := os.Stat(blobPath); err == nil {
			ent.lastAccess = time.Now().UnixNano()
			c.mu.Unlock()
			return blobPath, nil
		}
		c.total -= ent.size
		delete(c.entries, shaHex)
	}
	if call, waiting := c.inflight[shaHex]; waiting {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-call.done:
			if call.err != nil {
				return "", call.err
			}
			return blobPath, nil
		}
	}
	call := &inflightDownload{done: make(chan struct{})}
	c.inflight[shaHex] = call
	c.mu.Unlock()

	size, dlErr := c.downloadAndVerify(ctx, shaHex, downloadURL, blobPath)

	c.mu.Lock()
	delete(c.inflight, shaHex)
	if dlErr == nil {
		if old, exists := c.entries[shaHex]; exists {
			c.total -= old.size
		}
		c.entries[shaHex] = &cacheEntry{
			sha:        shaHex,
			size:       size,
			lastAccess: time.Now().UnixNano(),
		}
		c.total += size
		c.evictLocked()
	}
	call.err = dlErr
	close(call.done)
	c.mu.Unlock()

	if dlErr != nil {
		return "", dlErr
	}
	return blobPath, nil
}

func (c *BlobCache) downloadAndVerify(ctx context.Context, expectedSHA, downloadURL, destPath string) (int64, error) {
	if strings.TrimSpace(downloadURL) == "" {
		return 0, fmt.Errorf("missing download_url for blob %s", expectedSHA)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return 0, fmt.Errorf("build blob request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("fetch blob %s: %w", expectedSHA, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("fetch blob %s failed: HTTP %d", expectedSHA, resp.StatusCode)
	}

	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return 0, fmt.Errorf("create temp blob: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxSingleBlobBytes+1)
	n, err := io.Copy(io.MultiWriter(tmp, hasher), limited)
	if closeErr := tmp.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("write blob %s: %w", expectedSHA, err)
	}
	if n > maxSingleBlobBytes {
		return 0, fmt.Errorf("blob %s exceeds max size limit (%d bytes)", expectedSHA, maxSingleBlobBytes)
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if actualSHA != expectedSHA {
		return 0, fmt.Errorf("blob integrity mismatch: expected %s, got %s", expectedSHA, actualSHA)
	}
	if err := os.Chmod(tmpPath, 0o444); err != nil {
		return 0, fmt.Errorf("chmod blob: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return 0, fmt.Errorf("commit blob: %w", err)
	}
	cleanupTmp = false
	return n, nil
}

func (c *BlobCache) evictLocked() {
	if c.total <= c.maxBytes {
		return
	}
	list := make([]*cacheEntry, 0, len(c.entries))
	for _, ent := range c.entries {
		list = append(list, ent)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].lastAccess < list[j].lastAccess
	})
	for _, ent := range list {
		if c.total <= c.maxBytes {
			break
		}
		_ = os.Remove(filepath.Join(c.dir, ent.sha))
		c.total -= ent.size
		delete(c.entries, ent.sha)
	}
}

// MaterializeMount links all read-only files of a workspace filebox into targetDir.
// All materialized files are strictly non-executable (0444) and path-validated.
func (c *BlobCache) MaterializeMount(ctx context.Context, targetDir string, files []sandboxproto.RemoteBlobFile) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("create mount dir: %w", err)
	}
	for _, f := range files {
		rel, err := NormalizeSafeRelPath(f.Path)
		if err != nil {
			return fmt.Errorf("invalid mount file path %q: %w", f.Path, err)
		}
		blobPath, err := c.EnsureBlob(ctx, f.SHA256, f.DownloadURL)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", rel, err)
		}
		destPath := filepath.Join(targetDir, filepath.FromSlash(rel))
		if !strings.HasPrefix(destPath, targetDir+string(filepath.Separator)) {
			return fmt.Errorf("path escapes mount root: %s", rel)
		}
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}
		// Prefer instant zero-copy hardlink from immutable 0444 blob; fall back to copy if cross-device.
		if linkErr := os.Link(blobPath, destPath); linkErr != nil {
			if copyErr := copyReadOnlyFile(blobPath, destPath); copyErr != nil {
				return fmt.Errorf("materialize %s: %w", rel, copyErr)
			}
		}
	}
	return nil
}

func copyReadOnlyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o444)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// NormalizeSafeRelPath validates and cleans a relative POSIX path with no traversal.
func NormalizeSafeRelPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, "\\") {
		return "", fmt.Errorf("illegal character in path")
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("absolute path not allowed")
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("path traversal not allowed")
	}
	return cleaned, nil
}

// NormalizeSlug validates a directory slug (used for /workspace/<slug> or /skills/<slug>).
func NormalizeSlug(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 128 {
		return "", fmt.Errorf("invalid slug length")
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return "", fmt.Errorf("invalid character %q in slug", r)
		}
	}
	return s, nil
}

func isValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

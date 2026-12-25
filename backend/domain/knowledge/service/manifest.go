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
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
)

type SliceContentHash struct {
	SliceID     int64
	ContentHash string
}

// ComputeManifestHash 按 SliceID 升序排序后，逐行写入 8 字节大端 uint64 slice_id + 32 字节原始 hash。
// 不修改调用方传入切片（内部拷贝后排序）。空切片输入返回 SHA-256("") 的 hex。
func ComputeManifestHash(rows []SliceContentHash) (string, error) {
	sortedRows := make([]SliceContentHash, len(rows))
	copy(sortedRows, rows)
	sort.Slice(sortedRows, func(i, j int) bool { return sortedRows[i].SliceID < sortedRows[j].SliceID })

	h := sha256.New()
	var sidBuf [8]byte
	for _, r := range sortedRows {
		raw, err := hex.DecodeString(r.ContentHash)
		if err != nil {
			return "", err
		}
		if len(raw) != sha256.Size {
			return "", fmt.Errorf("content_hash length must be 64 hex chars (32 bytes), got %d", len(raw))
		}
		binary.BigEndian.PutUint64(sidBuf[:], uint64(r.SliceID))
		h.Write(sidBuf[:])
		h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

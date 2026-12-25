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
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

var (
	partNameRe  = regexp.MustCompile(`^knowledge_release_slice_p[1-9][0-9]{0,18}$`)
	indexNameRe = regexp.MustCompile(`^knowledge_release_slice_p[1-9][0-9]{0,18}_(bm25|hnsw|doc_idx)$`)
)

// PartitionName 返回白名单校验后的子分区表名（调用方用返回字符串拼接 SQL 标识符，releaseID 为数字）。
func PartitionName(releaseID int64) (string, error) {
	if releaseID <= 0 {
		return "", errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "invalid release_id for partition"))
	}
	name := fmt.Sprintf("knowledge_release_slice_p%d", releaseID)
	if !partNameRe.MatchString(name) {
		return "", fmt.Errorf("partition name failed whitelist: %s", name)
	}
	return name, nil
}

func parsePartitionReleaseID(part string) (int64, error) {
	if !partNameRe.MatchString(part) {
		return 0, fmt.Errorf("invalid partition name %q", part)
	}
	relID, err := strconv.ParseInt(strings.TrimPrefix(part, "knowledge_release_slice_p"), 10, 64)
	if err != nil || relID <= 0 {
		return 0, fmt.Errorf("invalid partition release id in %q", part)
	}
	return relID, nil
}

// buildPartitionDDL 返回建分区与 3 个索引语句（bm25 在 index_text，hnsw 为 halfvec(dim) 表达式，doc_idx 在 document_id）。
func buildPartitionDDL(part string, dim int) ([]string, error) {
	relID, err := parsePartitionReleaseID(part)
	if err != nil {
		return nil, err
	}
	if dim < 1 || dim > 4000 {
		return nil, fmt.Errorf("embedding dim %d out of [1,4000]", dim)
	}
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF knowledge_release_slice FOR VALUES IN (%d)`, part, relID),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_bm25 ON %s USING bm25 (index_text) WITH (text_config='public.nc_zh', k1=1.2, b=0.75)`, part, part),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_hnsw ON %s USING hnsw ((embedding::halfvec(%d)) halfvec_cosine_ops)`, part, part, dim),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_doc_idx ON %s (document_id)`, part, part),
	}, nil
}

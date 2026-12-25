/*
 * Copyright 2025 coze-dev Authors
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

package builtin

import (
	"context"
	"encoding/csv"
	"errors"
	"io"

	"github.com/cloudwego/eino/components/document/parser"
	"github.com/cloudwego/eino/schema"
	"github.com/dimchansky/utfbom"

	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// ParseCSV 将 CSV 解析为不可二次切分的 Markdown 表块（产原始文本行计数含表头，超 50000 行立即报错）。
func ParseCSV(config *contract.Config) ParseFn {
	return func(ctx context.Context, reader io.Reader, opts ...parser.Option) (docs []*schema.Document, err error) {
		cfg, err := normalizeBuiltinConfig(config)
		if err != nil {
			return nil, err
		}
		cr := csv.NewReader(utfbom.SkipOnly(reader))
		cr.FieldsPerRecord = -1
		rows := make([][]string, 0, 1024)
		for {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			rec, rerr := cr.Read()
			if rerr != nil {
				if errors.Is(rerr, io.EOF) {
					break
				}
				return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "csv read failed: "+rerr.Error()))
			}
			rows = append(rows, rec)
			if len(rows) > MaxTableRowsPerDoc {
				return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "table rows exceed 50000 limit"))
			}
		}
		if len(rows) == 0 {
			return []*schema.Document{}, nil
		}
		hLine := cfg.ParsingStrategy.HeaderLine
		dStart := cfg.ParsingStrategy.DataStartLine
		if hLine >= len(rows) {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "header_line out of range for csv rows"))
		}
		if dStart > len(rows) {
			dStart = len(rows)
		}
		maxBlock := int(cfg.ChunkingStrategy.ChunkSize)
		options := parser.GetCommonOptions(&parser.Options{ExtraMeta: map[string]any{}}, opts...)
		docs = make([]*schema.Document, 0)
		for _, blk := range buildTableBlocks(rows[hLine], rows[dStart:], maxBlock, "") {
			meta := map[string]any{
				"block_type":      "table",
				"is_atomic_block": true,
				"context_text":    blk.Content,
				"plain_text":      blk.PlainText,
			}
			for k, v := range options.ExtraMeta {
				meta[k] = v
			}
			docs = append(docs, &schema.Document{Content: blk.Content, MetaData: meta})
		}
		return docs, nil
	}
}

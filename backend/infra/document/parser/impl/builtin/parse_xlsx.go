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
	"io"

	"github.com/cloudwego/eino/components/document/parser"
	"github.com/cloudwego/eino/schema"
	"github.com/xuri/excelize/v2"

	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// ParseXLSX 将 XLSX 解析为 Markdown 表块。
// SheetID 非 nil 时校验 0 <= *SheetID < len(sheetNames)，越界报 105000000；为 nil 时遍历全部 sheet（含隐藏 sheet，确定性行为）。
// 每个 sheet 独立按 50000 行（含表头）上限校验。
func ParseXLSX(config *contract.Config) ParseFn {
	return func(ctx context.Context, reader io.Reader, opts ...parser.Option) (docs []*schema.Document, err error) {
		cfg, err := normalizeBuiltinConfig(config)
		if err != nil {
			return nil, err
		}
		f, err := excelize.OpenReader(reader)
		if err != nil {
			return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "xlsx open failed: "+err.Error()))
		}
		defer func() { _ = f.Close() }()

		sheetNames := f.GetSheetList()
		targets := make([]string, 0, len(sheetNames))
		if sid := cfg.ParsingStrategy.SheetID; sid != nil {
			if *sid < 0 || *sid >= len(sheetNames) {
				return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "sheet_id out of range"))
			}
			targets = append(targets, sheetNames[*sid])
		} else {
			targets = append(targets, sheetNames...)
		}

		hLine := cfg.ParsingStrategy.HeaderLine
		dStart := cfg.ParsingStrategy.DataStartLine
		maxBlock := int(cfg.ChunkingStrategy.ChunkSize)
		options := parser.GetCommonOptions(&parser.Options{ExtraMeta: map[string]any{}}, opts...)
		docs = make([]*schema.Document, 0)

		for _, name := range targets {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			rowsIt, rerr := f.Rows(name)
			if rerr != nil {
				return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "xlsx rows failed: "+rerr.Error()))
			}
			rows := make([][]string, 0, 1024)
			for rowsIt.Next() {
				cols, cerr := rowsIt.Columns()
				if cerr != nil {
					_ = rowsIt.Close()
					return nil, errorx.New(errno.ErrKnowledgeParserParseFailCode, errorx.KV("msg", "xlsx columns failed: "+cerr.Error()))
				}
				rows = append(rows, cols)
				if len(rows) > MaxTableRowsPerDoc {
					_ = rowsIt.Close()
					return nil, errorx.New(errno.ErrKnowledgeDocOversizeCode, errorx.KV("msg", "sheet "+name+" rows exceed 50000 limit"))
				}
			}
			_ = rowsIt.Close()
			if len(rows) == 0 || hLine >= len(rows) {
				continue
			}
			ds := dStart
			if ds > len(rows) {
				ds = len(rows)
			}
			for _, blk := range buildTableBlocks(rows[hLine], rows[ds:], maxBlock, "# Sheet: "+name) {
				meta := map[string]any{
					"block_type":      "table",
					"is_atomic_block": true,
					"context_text":    blk.Content,
					"plain_text":      blk.PlainText,
					"sheet_name":      name,
				}
				for k, v := range options.ExtraMeta {
					meta[k] = v
				}
				docs = append(docs, &schema.Document{Content: blk.Content, MetaData: meta})
			}
		}
		return docs, nil
	}
}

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

package builtin

import (
	"fmt"
	"strings"
)

const (
	// MaxTableRowsPerDoc 单个 CSV/XLSX 表 sheet 或内嵌表允许的最大行数（含表头）。
	MaxTableRowsPerDoc = 50000
	// MaxImagesPerDocument 单个 PDF/DOCX 允许提取的最大图片数量。
	MaxImagesPerDocument = 2000
)

// TableBlock 一个不可被二次切分的 Markdown 原子表块。
// Content 为落库与展示的 Markdown 表文本；PlainText 为喂给 BM25 与 embedding 的纯文本（含重复表头词）。
type TableBlock struct {
	Content   string
	PlainText string
}

func escapeCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", "<br>")
	return s
}

func plainCellsText(rows [][]string) string {
	parts := make([]string, 0)
	for _, row := range rows {
		for _, cell := range row {
			c := strings.TrimSpace(cell)
			if c != "" {
				parts = append(parts, c)
			}
		}
	}
	return strings.Join(parts, " ")
}

// buildTableBlocks 将二维表按 maxBlockChars 贪心装箱成多个完整 Markdown 表块（重复表头，绝不截断单元格）。
// 若 dataRows 为空则返回空 slice；maxBlockChars <= 0 时按 800 处理。
func buildTableBlocks(header []string, dataRows [][]string, maxBlockChars int, titlePrefix string) []TableBlock {
	if len(dataRows) == 0 {
		return nil
	}
	if maxBlockChars <= 0 {
		maxBlockChars = 800
	}
	cols := len(header)
	for _, r := range dataRows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return nil
	}
	escHeader := make([]string, cols)
	for j := 0; j < cols; j++ {
		raw := ""
		if j < len(header) {
			raw = header[j]
		}
		esc := escapeCell(raw)
		if esc == "" {
			esc = fmt.Sprintf("col_%d", j+1)
		}
		escHeader[j] = esc
	}
	hdrLine := "| " + strings.Join(escHeader, " | ") + " |"
	sepLine := "|" + strings.Repeat("---|", cols)
	prefix := ""
	if titlePrefix != "" {
		prefix = titlePrefix + "\n"
	}
	renderBlock := func(rows [][]string) TableBlock {
		lines := make([]string, 0, len(rows)+3)
		if prefix != "" {
			lines = append(lines, strings.TrimSuffix(prefix, "\n"))
		}
		lines = append(lines, hdrLine, sepLine)
		plainRows := [][]string{header}
		for _, r := range rows {
			cells := make([]string, cols)
			for j := 0; j < cols; j++ {
				if j < len(r) {
					cells[j] = escapeCell(r[j])
				}
			}
			lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
			plainRow := make([]string, cols)
			for j := 0; j < cols; j++ {
				if j < len(r) {
					plainRow[j] = r[j]
				}
			}
			plainRows = append(plainRows, plainRow)
		}
		pt := plainCellsText(plainRows)
		if titlePrefix != "" {
			pt = titlePrefix + "\n" + pt
		}
		return TableBlock{Content: strings.Join(lines, "\n"), PlainText: pt}
	}

	blocks := make([]TableBlock, 0)
	cur := make([][]string, 0)
	curLen := len(prefix) + len(hdrLine) + len(sepLine) + 4
	for _, r := range dataRows {
		estLineLen := 0
		for j := 0; j < cols; j++ {
			v := ""
			if j < len(r) {
				v = escapeCell(r[j])
			}
			estLineLen += len(v) + 3
		}
		estLineLen += 2
		if len(cur) > 0 && curLen+1+estLineLen > maxBlockChars {
			blocks = append(blocks, renderBlock(cur))
			cur = make([][]string, 0)
			curLen = len(prefix) + len(hdrLine) + len(sepLine) + 4
		}
		cur = append(cur, r)
		curLen += estLineLen + 1
	}
	if len(cur) > 0 {
		blocks = append(blocks, renderBlock(cur))
	}
	return blocks
}

func renderMarkdownTableBlocks(header []string, dataRows [][]string, maxBlockChars int, titlePrefix string) []string {
	blks := buildTableBlocks(header, dataRows, maxBlockChars, titlePrefix)
	out := make([]string, 0, len(blks))
	for _, b := range blks {
		out = append(out, b.Content)
	}
	return out
}

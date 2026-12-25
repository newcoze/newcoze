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
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/infra/document"
	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// assertSheet 保留原测试辅助函数签名与逻辑，供 parse_json_test.go / parse_json_maps_test.go 继续调用。
func assertSheet(t *testing.T, i int, doc *schema.Document) {
	fmt.Printf("sheet[%d]:\n", i)
	assert.NotNil(t, doc.MetaData)
	assert.NotNil(t, doc.MetaData[document.MetaDataKeyColumns])
	cols, ok := doc.MetaData[document.MetaDataKeyColumns].([]*document.Column)
	assert.True(t, ok)
	assert.NotNil(t, doc.MetaData[document.MetaDataKeyColumnData])
	row, ok := doc.MetaData[document.MetaDataKeyColumnData].([]*document.ColumnData)
	assert.True(t, ok)
	assert.Equal(t, int64(123), doc.MetaData["document_id"].(int64))
	assert.Equal(t, int64(456), doc.MetaData["knowledge_id"].(int64))
	for j := range row {
		col := cols[j]
		val := row[j]
		fmt.Printf("row[%d]: %v=%v\n", j, col.Name, val.GetStringValue())
	}
}

func TestParseCSVProducesMarkdownTableBlocks(t *testing.T) {
	csvText := "name,desc\nfoo,\"a|b\\c\"\nbar,hello\n"
	p := ParseCSV(&contract.Config{
		FileExtension:    contract.FileExtensionCSV,
		ChunkingStrategy: &contract.ChunkingStrategy{ChunkType: contract.ChunkTypeDefault},
	})
	docs, err := p(context.Background(), strings.NewReader(csvText))
	require.NoError(t, err)
	require.NotEmpty(t, docs)
	joined := ""
	for _, d := range docs {
		require.Equal(t, "table", d.MetaData["block_type"])
		require.Equal(t, true, d.MetaData["is_atomic_block"])
		require.NotEmpty(t, d.MetaData["plain_text"])
		require.Contains(t, d.Content, "| name | desc |")
		joined += d.Content + "\n"
	}
	require.Contains(t, joined, `a\|b\\c`)

	// 原子块不会被 ChunkCustom 二次切分；超窄块宽也保持单行不截断。
	narrow := &contract.Config{
		FileExtension:    contract.FileExtensionCSV,
		ChunkingStrategy: &contract.ChunkingStrategy{ChunkType: contract.ChunkTypeCustom, ChunkSize: 20, Separator: "\n"},
	}
	nd, err := ParseCSV(narrow)(context.Background(), strings.NewReader(csvText))
	require.NoError(t, err)
	require.Len(t, nd, 2)
	for _, d := range nd {
		require.Equal(t, 3, len(strings.Split(d.Content, "\n")))
	}
}

func TestParseCSVEmptyAndOversize(t *testing.T) {
	p := ParseCSV(&contract.Config{FileExtension: contract.FileExtensionCSV})
	docs, err := p(context.Background(), strings.NewReader(""))
	require.NoError(t, err)
	require.Len(t, docs, 0)

	var sb strings.Builder
	sb.WriteString("h\n")
	for i := 0; i < MaxTableRowsPerDoc; i++ {
		sb.WriteString("v\n")
	}
	_, err = p(context.Background(), strings.NewReader(sb.String()))
	require.Error(t, err)
	var se errorx.StatusError
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgeDocOversizeCode, se.Code())
}

func TestEscapeCellOrder(t *testing.T) {
	require.Equal(t, `a\|b\\c<br>d`, escapeCell(" a|b\\c\r\nd "))
}

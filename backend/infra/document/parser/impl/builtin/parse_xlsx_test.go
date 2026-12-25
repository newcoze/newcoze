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
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	contract "github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

func buildTestXLSX(t *testing.T) *bytes.Reader {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet1 := f.GetSheetName(0)
	require.NoError(t, f.SetCellValue(sheet1, "A1", "col_a"))
	require.NoError(t, f.SetCellValue(sheet1, "B1", "col_b"))
	require.NoError(t, f.SetCellValue(sheet1, "A2", "v1"))
	require.NoError(t, f.SetCellValue(sheet1, "B2", "v2"))
	sheet2, err := f.NewSheet("Second")
	require.NoError(t, err)
	require.NoError(t, f.SetCellValue("Second", "A1", "s2_h"))
	require.NoError(t, f.SetCellValue("Second", "A2", "s2_v"))
	require.NoError(t, f.SetSheetVisible(sheet1, false))
	var buf bytes.Buffer
	require.NoError(t, f.Write(&buf))
	_ = sheet2
	return bytes.NewReader(buf.Bytes())
}

func TestParseXLSXAllSheetsIncludingHiddenAndSheetID(t *testing.T) {
	p := ParseXLSX(&contract.Config{FileExtension: contract.FileExtensionXLSX})
	docs, err := p(context.Background(), buildTestXLSX(t))
	require.NoError(t, err)
	require.NotEmpty(t, docs)
	all := ""
	for _, d := range docs {
		all += d.Content + "\n"
	}
	// 定稿行为：不传 SheetID 时遍历全部 sheet（含隐藏 sheet）。
	require.Contains(t, all, "# Sheet: ")
	require.Contains(t, all, "s2_v")

	// SheetID 越界报错 105000000。
	badID := 99
	_, err = ParseXLSX(&contract.Config{
		FileExtension:   contract.FileExtensionXLSX,
		ParsingStrategy: &contract.ParsingStrategy{SheetID: &badID},
	})(context.Background(), buildTestXLSX(t))
	require.Error(t, err)
	var se errorx.StatusError
	require.ErrorAs(t, err, &se)
	require.EqualValues(t, errno.ErrKnowledgeInvalidParamCode, se.Code())

	// 指定第 2 个 sheet。
	idx := 1
	d2, err := ParseXLSX(&contract.Config{
		FileExtension:   contract.FileExtensionXLSX,
		ParsingStrategy: &contract.ParsingStrategy{SheetID: &idx},
	})(context.Background(), buildTestXLSX(t))
	require.NoError(t, err)
	require.Len(t, d2, 1)
	require.Equal(t, "Second", d2[0].MetaData["sheet_name"])
	require.True(t, strings.Contains(d2[0].Content, "# Sheet: Second"))
}

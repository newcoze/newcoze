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

package entity

import (
	table "github.com/newcoze/newcoze/backend/api/model/data/database/table"
	"github.com/xuri/excelize/v2"

	model "github.com/newcoze/newcoze/backend/crossdomain/database/model"
)

type Database = model.Database

// DatabaseFilter Database filter criteria
type DatabaseFilter struct {
	CreatorID *int64
	SpaceID   *int64
	TableName *string
	AppID     *int64
}

// Pagination pagination
type Pagination struct {
	Total int64

	Limit  int
	Offset int
}

type TableSheet struct {
	SheetID       int64
	HeaderLineIdx int64
	StartLineIdx  int64
}

type TableReaderMeta struct {
	TosMaxLine    int64
	SheetId       int64
	HeaderLineIdx int64
	StartLineIdx  int64
	ReaderMethod  model.TableReadDataMethod
	ReadLineCnt   int64
	Schema        []*table.TableSchemaColumn
}

type TableReaderSheetData struct {
	Columns    []*table.TableSchemaColumn
	SampleData [][]string
}

type ExcelExtraInfo struct {
	Sheets        []*table.TableSchemaSheet
	ExtensionName string // extension
	FileSize      int64  // file size
	SourceFileID  int64
	TosURI        string
}

type LocalTableMeta struct {
	ExcelFile      *excelize.File // XLSX format file
	RawLines       [][]string     // All content of csv | xls
	SheetsNameList []string
	SheetsRowCount []int
	ExtensionName  string // extension
	FileSize       int64  // file size
}

type ColumnInfo struct {
	ColumnType         table.ColumnType
	ContainsEmptyValue bool
}

type SelectFieldList struct {
	FieldID    []string
	IsDistinct bool
}

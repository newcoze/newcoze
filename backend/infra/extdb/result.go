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

package extdb

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ScanRows streams sql.Rows with strict row count and byte budget limits.
// Reaching either limit stops reading cleanly and sets Truncated = true.
func ScanRows(rows *sql.Rows, maxRows, maxBytes int) (*QueryResult, error) {
	if maxRows <= 0 {
		maxRows = DefaultMaxRows
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}

	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	cols := make([]string, len(colTypes))
	dbTypes := make([]string, len(colTypes))
	for i, ct := range colTypes {
		cols[i] = ct.Name()
		dbTypes[i] = strings.ToLower(ct.DatabaseTypeName())
	}

	result := &QueryResult{
		Rows: make([]map[string]any, 0),
	}
	totalBytes := 0
	rawVals := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range rawVals {
		scanPtrs[i] = &rawVals[i]
	}

	for rows.Next() {
		if len(result.Rows) >= maxRows {
			result.Truncated = true
			break
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			return nil, err
		}
		rowMap := make(map[string]any, len(cols))
		for i, col := range cols {
			rowMap[col] = normalizeValue(rawVals[i], dbTypes[i])
		}
		rowBytes, err := json.Marshal(rowMap)
		if err == nil {
			if totalBytes+len(rowBytes) > maxBytes && len(result.Rows) > 0 {
				result.Truncated = true
				break
			}
			totalBytes += len(rowBytes)
		}
		result.Rows = append(result.Rows, rowMap)
		if totalBytes >= maxBytes {
			// Check if more rows exist before declaring truncation.
			if rows.Next() {
				result.Truncated = true
			}
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result.RowNum = int64(len(result.Rows))
	return result, nil
}

func normalizeValue(v any, dbType string) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case bool:
		return val
	case int64:
		if isBoolDBType(dbType) {
			return val != 0
		}
		return val
	case int32:
		if isBoolDBType(dbType) {
			return val != 0
		}
		return int64(val)
	case int:
		return int64(val)
	case uint64:
		if val <= math.MaxInt64 {
			return int64(val)
		}
		return strconv.FormatUint(val, 10)
	case uint8:
		if isBoolDBType(dbType) {
			return val != 0
		}
		return int64(val)
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil
		}
		return val
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return f
	case time.Time:
		return val.Format(time.RFC3339)
	case []byte:
		return normalizeBytes(val, dbType)
	case string:
		if isJSONDBType(dbType) {
			return parseJSONOrString(val)
		}
		if isDecimalDBType(dbType) {
			return normalizeDecimalString(val)
		}
		return val
	default:
		if b, err := json.Marshal(val); err == nil {
			var decoded any
			if json.Unmarshal(b, &decoded) == nil {
				return decoded
			}
		}
		return ""
	}
}

func normalizeBytes(b []byte, dbType string) any {
	if isBinaryDBType(dbType) {
		return base64.StdEncoding.EncodeToString(b)
	}
	if isBoolDBType(dbType) && len(b) == 1 {
		return b[0] != 0
	}
	if isJSONDBType(dbType) {
		return parseJSONOrString(string(b))
	}
	if isDecimalDBType(dbType) {
		return normalizeDecimalString(string(b))
	}
	if !utf8.Valid(b) {
		return base64.StdEncoding.EncodeToString(b)
	}
	return string(b)
}

func parseJSONOrString(s string) any {
	var parsed any
	if err := json.Unmarshal([]byte(s), &parsed); err == nil {
		return parsed
	}
	return s
}

// normalizeDecimalString converts decimal text to float64 only when round-trip
// precision is preserved; otherwise it keeps the exact string representation.
func normalizeDecimalString(s string) any {
	trimmed := strings.TrimSpace(s)
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return trimmed
	}
	// Strip trailing fractional zeros for significant-digit comparison.
	digits := 0
	for _, ch := range trimmed {
		if ch >= '0' && ch <= '9' {
			digits++
		}
	}
	if digits > 15 {
		return trimmed
	}
	return f
}

func isBinaryDBType(t string) bool {
	return strings.Contains(t, "bytea") ||
		strings.Contains(t, "blob") ||
		strings.Contains(t, "binary") ||
		strings.Contains(t, "raw") ||
		strings.Contains(t, "image")
}

func isJSONDBType(t string) bool {
	return strings.Contains(t, "json")
}

func isBoolDBType(t string) bool {
	return strings.Contains(t, "bool") || t == "bit" || t == "tinyint(1)"
}

func isDecimalDBType(t string) bool {
	return strings.Contains(t, "decimal") || strings.Contains(t, "numeric") || t == "number"
}

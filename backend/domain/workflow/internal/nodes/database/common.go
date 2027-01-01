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

package database

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/compose"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

const (
	rowNumKey     = "rowNum"
	outputListKey = "outputList"
	truncatedKey  = "truncated"
	TimeFormat    = time.RFC3339
)

func toString(in any) (any, error) {
	switch v := in.(type) {
	case []byte:
		return string(v), nil
	case string:
		return v, nil
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	case time.Time:
		return v.Format(TimeFormat), nil
	case bool:
		return strconv.FormatBool(v), nil
	case map[string]any, []any:
		return sonic.MarshalString(v)
	default:
		return fmt.Sprintf("%v", v), nil
	}
}

func toInteger(in any) (any, error) {
	switch v := in.(type) {
	case []byte:
		return strconv.ParseInt(string(v), 10, 64)
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case float64:
		return int64(v), nil
	default:
		return nil, fmt.Errorf("type %T can't convert to int64", in)
	}
}

func toNumber(in any) (any, error) {
	switch v := in.(type) {
	case []byte:
		return strconv.ParseFloat(string(v), 64)
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case float64:
		return v, nil
	default:
		return nil, fmt.Errorf("type %T can't convert to float64", in)
	}
}

func toBool(in any) (any, error) {
	switch v := in.(type) {
	case bool:
		return v, nil
	case []byte:
		return strconv.ParseBool(string(v))
	case string:
		return strconv.ParseBool(strings.TrimSpace(v))
	case int:
		return v != 0, nil
	case int64:
		return v != 0, nil
	case float64:
		return v != 0, nil
	default:
		return nil, fmt.Errorf("type %T can't convert to bool", in)
	}
}

func formatted(in any, ty *vo.TypeInfo) any {
	if in == nil || ty == nil {
		return nil
	}
	switch ty.Type {
	case vo.DataTypeString, vo.DataTypeTime:
		r, err := toString(in)
		if err != nil {
			logs.Warnf("formatted string/time error: %v", err)
			return nil
		}
		return r
	case vo.DataTypeNumber:
		r, err := toNumber(in)
		if err != nil {
			logs.Warnf("formatted number error: %v", err)
			return nil
		}
		return r
	case vo.DataTypeInteger:
		r, err := toInteger(in)
		if err != nil {
			logs.Warnf("formatted integer error: %v", err)
			return nil
		}
		return r
	case vo.DataTypeBoolean:
		r, err := toBool(in)
		if err != nil {
			logs.Warnf("formatted boolean error: %v", err)
			return nil
		}
		return r
	case vo.DataTypeObject:
		if m, ok := in.(map[string]any); ok {
			return objectFormatted(ty.Properties, m)
		}
		return in
	case vo.DataTypeArray:
		if arr, ok := in.([]any); ok {
			return arr
		}
		inStr, err := toString(in)
		if err != nil {
			return []any{}
		}
		var arr []any
		if err := sonic.UnmarshalString(inStr.(string), &arr); err != nil {
			return []any{}
		}
		return arr
	default:
		return in
	}
}

func objectFormatted(props map[string]*vo.TypeInfo, obj map[string]any) map[string]any {
	ret := make(map[string]any)
	if len(props) == 0 {
		for k, v := range obj {
			ret[k] = v
		}
		return ret
	}
	for k, v := range props {
		if r, ok := obj[k]; ok && r != nil {
			ret[k] = formatted(r, v)
		} else {
			ret[k] = nil
		}
	}
	return ret
}

func responseFormatted(configOutput map[string]*vo.TypeInfo, result *extdb.QueryResult) (map[string]any, error) {
	ret := make(map[string]any)
	if result == nil {
		result = &extdb.QueryResult{}
	}
	if outputListTypeInfo, ok := configOutput[outputListKey]; ok && outputListTypeInfo != nil {
		if outputListTypeInfo.Type != vo.DataTypeArray || outputListTypeInfo.ElemTypeInfo == nil || outputListTypeInfo.ElemTypeInfo.Type != vo.DataTypeObject {
			return nil, fmt.Errorf("outputList must be an array of objects")
		}
		props := outputListTypeInfo.ElemTypeInfo.Properties
		list := make([]any, 0, len(result.Rows))
		for _, row := range result.Rows {
			list = append(list, objectFormatted(props, row))
		}
		ret[outputListKey] = list
	} else {
		ret[outputListKey] = make([]any, 0)
	}
	ret[rowNumKey] = result.RowNum
	if _, hasTruncated := configOutput[truncatedKey]; hasTruncated {
		ret[truncatedKey] = result.Truncated
	}
	return ret, nil
}

const (
	allowFullTableKey = "allow_full_table"
	allowDDLKey       = "allow_ddl"
)

func isAllowFlagEnabled(in map[string]any, key string) bool {
	if in == nil {
		return false
	}
	v, ok := in[key]
	if !ok || v == nil {
		return false
	}
	b, err := toBool(v)
	if err != nil {
		if s, isStr := v.(string); isStr {
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "yes", "y", "on", "allow":
				return true
			}
		}
		return false
	}
	bv, ok := b.(bool)
	return ok && bv
}

var (
	sqlDDLKeywordRegexp = regexp.MustCompile(`(?i)\b(DROP|TRUNCATE|ALTER)\b`)
)

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isASCIIWordChar(c byte) bool {
	return isASCIIAlpha(c) || (c >= '0' && c <= '9') || c == '_'
}

func matchDollarQuoteTag(sql string, pos int) (string, bool) {
	if pos >= len(sql) || sql[pos] != '$' {
		return "", false
	}
	j := pos + 1
	if j < len(sql) && sql[j] == '$' {
		return "$$", true
	}
	if j < len(sql) && (isASCIIAlpha(sql[j]) || sql[j] == '_') {
		j++
		for j < len(sql) && isASCIIWordChar(sql[j]) {
			j++
		}
		if j < len(sql) && sql[j] == '$' {
			return sql[pos : j+1], true
		}
	}
	return "", false
}

func stripSQLLiteralsAndComments(sql string) string {
	var sb strings.Builder
	sb.Grow(len(sql))
	inExecComment := false
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == '\'' || c == '"':
			quote := c
			i++
			for i < len(sql) {
				if sql[i] == '\\' && i+1 < len(sql) {
					i += 2
					continue
				}
				if sql[i] == quote {
					if i+1 < len(sql) && sql[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			sb.WriteString(" '' ")
		case c == '`':
			i++
			for i < len(sql) {
				if sql[i] == '`' {
					if i+1 < len(sql) && sql[i+1] == '`' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			sb.WriteString(" '' ")
		case c == '$':
			if tag, ok := matchDollarQuoteTag(sql, i); ok {
				i += len(tag)
				if end := strings.Index(sql[i:], tag); end >= 0 {
					i += end + len(tag)
				} else {
					i = len(sql)
				}
				sb.WriteString(" '' ")
				continue
			}
			sb.WriteByte(c)
			i++
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			i += 2
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			sb.WriteByte(' ')
		case c == '#':
			i++
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			sb.WriteByte(' ')
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			if i+2 < len(sql) && sql[i+2] == '!' {
				i += 3
				for i < len(sql) && sql[i] >= '0' && sql[i] <= '9' {
					i++
				}
				inExecComment = true
				sb.WriteByte(' ')
				continue
			}
			i += 2
			for i+1 < len(sql) && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			if i+1 < len(sql) {
				i += 2
			} else {
				i = len(sql)
			}
			sb.WriteByte(' ')
		case inExecComment && c == '*' && i+1 < len(sql) && sql[i+1] == '/':
			inExecComment = false
			i += 2
			sb.WriteByte(' ')
		default:
			sb.WriteByte(c)
			i++
		}
	}
	return sb.String()
}

func hasUnconditionalTopLevelUpdateOrDelete(stmt string) bool {
	depth := 0
	foundMutation := false
	for i := 0; i < len(stmt); {
		c := stmt[i]
		if c == '(' {
			depth++
			i++
			continue
		}
		if c == ')' {
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if isASCIIWordChar(c) {
			start := i
			for i < len(stmt) && isASCIIWordChar(stmt[i]) {
				i++
			}
			if depth == 0 {
				word := strings.ToUpper(stmt[start:i])
				if !foundMutation {
					if word == "UPDATE" || word == "DELETE" {
						foundMutation = true
					}
				} else if word == "WHERE" {
					return false
				}
			}
			continue
		}
		i++
	}
	return foundMutation
}

func validateCustomSQLSafety(sqlTemplate string, allowDDL, allowFullTable bool) error {
	cleaned := stripSQLLiteralsAndComments(sqlTemplate)
	if !allowDDL {
		if m := sqlDDLKeywordRegexp.FindString(cleaned); m != "" {
			return fmt.Errorf("自定义SQL节点默认禁止执行高危 DDL 语句（检测到 %s，禁止 DROP/TRUNCATE/ALTER）；如确需执行请显式开启 allow_ddl: true", strings.ToUpper(m))
		}
	}
	if !allowFullTable {
		for _, stmt := range strings.Split(cleaned, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if hasUnconditionalTopLevelUpdateOrDelete(stmt) {
				return errors.New("自定义SQL节点默认禁止不带 WHERE 条件的 UPDATE/DELETE 操作；如确需全表执行请显式开启 allow_full_table: true")
			}
		}
	}
	return nil
}

func notNeedTakeMapValue(op extdb.Operator) bool {
	return op == extdb.OpIsNull || op == extdb.OpIsNotNull
}

func convertClauseGroupToConditionGroup(clauseGroup *ClauseGroup, input map[string]any) (*extdb.ConditionGroup, error) {
	cg := &extdb.ConditionGroup{
		Relation:   extdb.RelationAND,
		Conditions: make([]extdb.Condition, 0),
	}
	if clauseGroup == nil || len(clauseGroup.Clauses) == 0 {
		return cg, nil
	}
	cg.Relation = clauseGroup.Relation
	for idx, c := range clauseGroup.Clauses {
		var rightVal any
		if !notNeedTakeMapValue(c.Operator) {
			var ok bool
			rightVal, ok = nodes.TakeMapValue(input, compose.FieldPath{fmt.Sprintf("__condition_right_%d", idx)})
			if !ok {
				return nil, fmt.Errorf("cannot take condition value for index %d", idx)
			}
		}
		cg.Conditions = append(cg.Conditions, extdb.Condition{
			Field:    c.Field,
			Operator: c.Operator,
			Value:    rightVal,
		})
	}
	return cg, nil
}

func parseToInput(input map[string]any) map[string]any {
	result := make(map[string]any)
	for key, value := range input {
		if strings.HasPrefix(key, "__setting_field_") {
			result[strings.TrimPrefix(key, "__setting_field_")] = value
		}
	}
	return result
}

func getExecSpaceID(ctx context.Context) int64 {
	execCtx := execute.GetExeCtx(ctx)
	if execCtx == nil {
		return 0
	}
	return execCtx.RootCtx.ExeCfg.SpaceID
}

func toCallbackCondition(cg *extdb.ConditionGroup) map[string]any {
	items := make([]map[string]any, 0, len(cg.Conditions))
	for _, c := range cg.Conditions {
		items = append(items, map[string]any{
			"left":      c.Field,
			"operation": string(c.Operator),
			"right":     c.Value,
		})
	}
	return map[string]any{
		"conditionList": items,
		"logic":         string(cg.Relation),
	}
}

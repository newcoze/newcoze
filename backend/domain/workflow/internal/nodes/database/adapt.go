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
	"fmt"
	"strconv"
	"strings"

	einoCompose "github.com/cloudwego/eino/compose"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

func parseDatasourceRef(n *vo.Node, requireTable bool) (connID, tableID int64, err error) {
	if n == nil || n.Data == nil || n.Data.Inputs == nil || n.Data.Inputs.DatasourceRef == nil {
		return 0, 0, fmt.Errorf("datasourceRef is required")
	}
	ref := n.Data.Inputs.DatasourceRef
	connID, err = strconv.ParseInt(strings.TrimSpace(ref.ConnectionID), 10, 64)
	if err != nil || connID <= 0 {
		return 0, 0, fmt.Errorf("valid datasourceRef.connectionID is required")
	}
	if requireTable {
		tableID, err = strconv.ParseInt(strings.TrimSpace(ref.TableID), 10, 64)
		if err != nil || tableID <= 0 {
			return 0, 0, fmt.Errorf("valid datasourceRef.tableID is required")
		}
	} else if strings.TrimSpace(ref.TableID) != "" {
		tableID, _ = strconv.ParseInt(strings.TrimSpace(ref.TableID), 10, 64)
	}
	return connID, tableID, nil
}

func setDatabaseInputsForNodeSchema(n *vo.Node, ns *schema.NodeSchema) (err error) {
	if selectParam := n.Data.Inputs.SelectParam; selectParam != nil {
		if err = applyDBConditionToSchema(ns, selectParam.Condition, n.Parent()); err != nil {
			return err
		}
	}
	if insertParam := n.Data.Inputs.InsertParam; insertParam != nil {
		if err = applySetFieldInfoToSchema(ns, insertParam.FieldInfo, n.Parent()); err != nil {
			return err
		}
	}
	if deleteParam := n.Data.Inputs.DeleteParam; deleteParam != nil {
		if err = applyDBConditionToSchema(ns, &deleteParam.Condition, n.Parent()); err != nil {
			return err
		}
	}
	if updateParam := n.Data.Inputs.UpdateParam; updateParam != nil {
		if err = applyDBConditionToSchema(ns, &updateParam.Condition, n.Parent()); err != nil {
			return err
		}
		if err = applySetFieldInfoToSchema(ns, updateParam.FieldInfo, n.Parent()); err != nil {
			return err
		}
	}
	return nil
}

// parseStaticAllowFlag parses a static literal boolean flag from node inputParameters.
// Dynamic ref inputs are intentionally ignored so untrusted runtime values cannot bypass safety checks.
func parseStaticAllowFlag(params []*vo.Param, key string) bool {
	for _, param := range params {
		if param == nil || param.Name != key || param.Input == nil || param.Input.Value == nil {
			continue
		}
		if param.Input.Value.Type != vo.BlockInputValueTypeLiteral {
			return false
		}
		return isAllowFlagValueEnabled(param.Input.Value.Content)
	}
	return false
}

func applyDBConditionToSchema(ns *schema.NodeSchema, condition *vo.DBCondition, parentNode *vo.Node) error {
	if condition == nil || condition.ConditionList == nil {
		return nil
	}
	for idx, params := range condition.ConditionList {
		var right *vo.Param
		for _, param := range params {
			if param != nil && param.Name == "right" {
				right = param
				break
			}
		}
		if right == nil {
			continue
		}
		name := fmt.Sprintf("__condition_right_%d", idx)
		tInfo, err := convert.CanvasBlockInputToTypeInfo(right.Input)
		if err != nil {
			return err
		}
		ns.SetInputType(name, tInfo)
		sources, err := convert.CanvasBlockInputToFieldInfo(right.Input, einoCompose.FieldPath{name}, parentNode)
		if err != nil {
			return err
		}
		ns.AddInputSource(sources...)
	}
	return nil
}

func applySetFieldInfoToSchema(ns *schema.NodeSchema, fieldInfo [][]*vo.Param, parentNode *vo.Node) error {
	for _, params := range fieldInfo {
		if len(params) < 2 || params[0] == nil || params[1] == nil {
			continue
		}
		fieldName, ok := params[0].Input.Value.Content.(string)
		if !ok || strings.TrimSpace(fieldName) == "" {
			return fmt.Errorf("fieldName must be a non-empty string")
		}
		tInfo, err := convert.CanvasBlockInputToTypeInfo(params[1].Input)
		if err != nil {
			return err
		}
		key := "__setting_field_" + fieldName
		ns.SetInputType(key, tInfo)
		sources, err := convert.CanvasBlockInputToFieldInfo(params[1].Input, einoCompose.FieldPath{key}, parentNode)
		if err != nil {
			return err
		}
		ns.AddInputSource(sources...)
	}
	return nil
}

// ClauseItem stores the static left column name and operator parsed from canvas.
type ClauseItem struct {
	Field    string
	Operator extdb.Operator
}

// ClauseGroup stores structured conditions parsed from canvas before runtime binding.
type ClauseGroup struct {
	Relation extdb.ClauseRelation
	Clauses  []ClauseItem
}

func buildClauseGroupFromCondition(condition *vo.DBCondition) (*ClauseGroup, error) {
	cg := &ClauseGroup{
		Relation: extdb.RelationAND,
		Clauses:  make([]ClauseItem, 0),
	}
	if condition == nil || len(condition.ConditionList) == 0 {
		return cg, nil
	}
	if len(condition.ConditionList) > 1 {
		rel, err := convertLogicTypeToRelation(condition.Logic)
		if err != nil {
			return nil, err
		}
		cg.Relation = rel
	}
	for _, params := range condition.ConditionList {
		clause, err := buildClauseFromParams(params)
		if err != nil {
			return nil, err
		}
		cg.Clauses = append(cg.Clauses, clause)
	}
	return cg, nil
}

func buildClauseFromParams(params []*vo.Param) (ClauseItem, error) {
	var left, operation *vo.Param
	for _, p := range params {
		if p == nil {
			continue
		}
		if p.Name == "left" {
			left = p
		} else if p.Name == "operation" {
			operation = p
		}
	}
	if left == nil || left.Input == nil || left.Input.Value == nil {
		return ClauseItem{}, fmt.Errorf("left clause is required")
	}
	if operation == nil || operation.Input == nil || operation.Input.Value == nil {
		return ClauseItem{}, fmt.Errorf("operation clause is required")
	}
	leftStr, ok := left.Input.Value.Content.(string)
	if !ok || strings.TrimSpace(leftStr) == "" {
		return ClauseItem{}, fmt.Errorf("left column name must be a non-empty string")
	}
	opStr, ok := operation.Input.Value.Content.(string)
	if !ok {
		return ClauseItem{}, fmt.Errorf("operation must be a string")
	}
	operator, err := operationToOperator(opStr)
	if err != nil {
		return ClauseItem{}, err
	}
	return ClauseItem{Field: leftStr, Operator: operator}, nil
}

func convertLogicTypeToRelation(logicType vo.DatabaseLogicType) (extdb.ClauseRelation, error) {
	switch logicType {
	case vo.DatabaseLogicAnd, "":
		return extdb.RelationAND, nil
	case vo.DatabaseLogicOr:
		return extdb.RelationOR, nil
	default:
		return "", fmt.Errorf("logic type %v is invalid", logicType)
	}
}

func operationToOperator(s string) (extdb.Operator, error) {
	switch s {
	case "EQUAL":
		return extdb.OpEqual, nil
	case "NOT_EQUAL":
		return extdb.OpNotEqual, nil
	case "GREATER_THAN":
		return extdb.OpGreater, nil
	case "LESS_THAN":
		return extdb.OpLess, nil
	case "GREATER_EQUAL":
		return extdb.OpGreaterOrEqual, nil
	case "LESS_EQUAL":
		return extdb.OpLessOrEqual, nil
	case "IN":
		return extdb.OpIn, nil
	case "NOT_IN":
		return extdb.OpNotIn, nil
	case "IS_NULL":
		return extdb.OpIsNull, nil
	case "IS_NOT_NULL":
		return extdb.OpIsNotNull, nil
	case "LIKE":
		return extdb.OpLike, nil
	case "NOT_LIKE":
		return extdb.OpNotLike, nil
	default:
		return "", fmt.Errorf("not a valid Operation string: %q", s)
	}
}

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
	"strconv"

	crossdatasource "github.com/newcoze/newcoze/backend/crossdomain/datasource"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

type QueryConfig struct {
	ConnectionID   int64
	TableID        int64
	QueryFields    []string
	DistinctFields []string
	OrderClauses   []extdb.OrderBy
	ClauseGroup    *ClauseGroup
	Limit          int64
}

func (q *QueryConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeDatabaseQuery,
		Name:    n.Data.Meta.Title,
		Configs: q,
	}

	connID, tableID, err := parseDatasourceRef(n, true)
	if err != nil {
		return nil, err
	}
	q.ConnectionID = connID
	q.TableID = tableID

	selectParam := n.Data.Inputs.SelectParam
	if selectParam == nil {
		return nil, errors.New("selectParam is required")
	}
	q.Limit = selectParam.Limit

	q.QueryFields = make([]string, 0, len(selectParam.FieldList))
	q.DistinctFields = make([]string, 0)
	for _, v := range selectParam.FieldList {
		q.QueryFields = append(q.QueryFields, v.FieldName)
		if v.IsDistinct {
			q.DistinctFields = append(q.DistinctFields, v.FieldName)
		}
	}

	q.OrderClauses = make([]extdb.OrderBy, 0, len(selectParam.OrderByList))
	for _, o := range selectParam.OrderByList {
		q.OrderClauses = append(q.OrderClauses, extdb.OrderBy{
			Field: o.FieldName,
			IsAsc: o.IsAsc,
		})
	}

	q.ClauseGroup, err = buildClauseGroupFromCondition(selectParam.Condition)
	if err != nil {
		return nil, err
	}

	if err = setDatabaseInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (q *QueryConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if q.ConnectionID <= 0 || q.TableID <= 0 {
		return nil, errors.New("datasource connectionID and tableID are required")
	}
	if q.Limit <= 0 {
		return nil, errors.New("limit must be greater than 0")
	}
	return &Query{
		connectionID:   q.ConnectionID,
		tableID:        q.TableID,
		queryFields:    q.QueryFields,
		distinctFields: q.DistinctFields,
		orderClauses:   q.OrderClauses,
		clauseGroup:    q.ClauseGroup,
		limit:          int(q.Limit),
		outputTypes:    ns.OutputTypes,
	}, nil
}

type Query struct {
	connectionID   int64
	tableID        int64
	queryFields    []string
	distinctFields []string
	orderClauses   []extdb.OrderBy
	clauseGroup    *ClauseGroup
	limit          int
	outputTypes    map[string]*vo.TypeInfo
}

func (q *Query) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	cg, err := convertClauseGroupToConditionGroup(q.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	res, err := crossdatasource.DefaultSVC().Query(ctx, &crossdatasource.QueryRequest{
		SpaceID:      getExecSpaceID(ctx),
		ConnectionID: q.connectionID,
		TableID:      q.tableID,
		Fields:       q.queryFields,
		Distinct:     q.distinctFields,
		Conditions:   cg,
		OrderBy:      q.orderClauses,
		Limit:        q.limit,
	})
	if err != nil {
		return nil, err
	}
	return responseFormatted(q.outputTypes, res)
}

func (q *Query) ToCallbackInput(_ context.Context, in map[string]any) (*nodes.StructuredCallbackInput, error) {
	cg, err := convertClauseGroupToConditionGroup(q.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	fields := make([]map[string]any, 0, len(q.queryFields))
	for _, f := range q.queryFields {
		fields = append(fields, map[string]any{"fieldName": f})
	}
	orders := make([]map[string]any, 0, len(q.orderClauses))
	for _, o := range q.orderClauses {
		orders = append(orders, map[string]any{"fieldName": o.Field, "isAsc": o.IsAsc})
	}
	return &nodes.StructuredCallbackInput{
		Input: map[string]any{
			"datasourceRef": map[string]any{
				"connectionID": strconv.FormatInt(q.connectionID, 10),
				"tableID":      strconv.FormatInt(q.tableID, 10),
			},
			"selectParam": map[string]any{
				"condition":   toCallbackCondition(cg),
				"fieldList":   fields,
				"limit":       q.limit,
				"orderByList": orders,
			},
		},
	}, nil
}

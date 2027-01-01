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
)

type UpdateConfig struct {
	ConnectionID   int64
	TableID        int64
	ClauseGroup    *ClauseGroup
	AllowFullTable bool
}

func (u *UpdateConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeDatabaseUpdate,
		Name:    n.Data.Meta.Title,
		Configs: u,
	}

	connID, tableID, err := parseDatasourceRef(n, true)
	if err != nil {
		return nil, err
	}
	u.ConnectionID = connID
	u.TableID = tableID

	updateParam := n.Data.Inputs.UpdateParam
	if updateParam == nil {
		return nil, errors.New("updateParam is required")
	}
	u.ClauseGroup, err = buildClauseGroupFromCondition(&updateParam.Condition)
	if err != nil {
		return nil, err
	}
	u.AllowFullTable = parseStaticAllowFlag(n.Data.Inputs.InputParameters, allowFullTableKey)

	if err = setDatabaseInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (u *UpdateConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if u.ConnectionID <= 0 || u.TableID <= 0 {
		return nil, errors.New("datasource connectionID and tableID are required")
	}
	if u.ClauseGroup == nil {
		return nil, errors.New("clauseGroup is required")
	}
	return &Update{
		connectionID:   u.ConnectionID,
		tableID:        u.TableID,
		clauseGroup:    u.ClauseGroup,
		allowFullTable: u.AllowFullTable,
		outputTypes:    ns.OutputTypes,
	}, nil
}

type Update struct {
	connectionID   int64
	tableID        int64
	clauseGroup    *ClauseGroup
	allowFullTable bool
	outputTypes    map[string]*vo.TypeInfo
}

func (u *Update) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	cg, err := convertClauseGroupToConditionGroup(u.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	if (cg == nil || len(cg.Conditions) == 0) && !u.allowFullTable {
		return nil, errors.New("删除/更新数据节点必须配置非空过滤条件（禁止全表无条件操作）；如确需全表执行请显式开启 allow_full_table")
	}
	res, err := crossdatasource.DefaultSVC().Update(ctx, &crossdatasource.UpdateRequest{
		SpaceID:      getExecSpaceID(ctx),
		ConnectionID: u.connectionID,
		TableID:      u.tableID,
		Fields:       parseToInput(in),
		Conditions:   cg,
	})
	if err != nil {
		return nil, err
	}
	return responseFormatted(u.outputTypes, res)
}

func (u *Update) ToCallbackInput(_ context.Context, in map[string]any) (*nodes.StructuredCallbackInput, error) {
	cg, err := convertClauseGroupToConditionGroup(u.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	fs := parseToInput(in)
	fieldInfo := make([]map[string]any, 0, len(fs))
	for k, v := range fs {
		fieldInfo = append(fieldInfo, map[string]any{"fieldName": k, "fieldValue": v})
	}
	return &nodes.StructuredCallbackInput{
		Input: map[string]any{
			"datasourceRef": map[string]any{
				"connectionID": strconv.FormatInt(u.connectionID, 10),
				"tableID":      strconv.FormatInt(u.tableID, 10),
			},
			"updateParam": map[string]any{
				"condition": toCallbackCondition(cg),
				"fieldInfo": fieldInfo,
			},
		},
	}, nil
}

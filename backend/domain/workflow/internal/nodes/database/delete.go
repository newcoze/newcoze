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

type DeleteConfig struct {
	ConnectionID   int64
	TableID        int64
	ClauseGroup    *ClauseGroup
	AllowFullTable bool
}

func (d *DeleteConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeDatabaseDelete,
		Name:    n.Data.Meta.Title,
		Configs: d,
	}

	connID, tableID, err := parseDatasourceRef(n, true)
	if err != nil {
		return nil, err
	}
	d.ConnectionID = connID
	d.TableID = tableID

	deleteParam := n.Data.Inputs.DeleteParam
	if deleteParam == nil {
		return nil, errors.New("deleteParam is required")
	}
	d.ClauseGroup, err = buildClauseGroupFromCondition(&deleteParam.Condition)
	if err != nil {
		return nil, err
	}
	d.AllowFullTable = parseStaticAllowFlag(n.Data.Inputs.InputParameters, allowFullTableKey)

	if err = setDatabaseInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (d *DeleteConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if d.ConnectionID <= 0 || d.TableID <= 0 {
		return nil, errors.New("datasource connectionID and tableID are required")
	}
	if d.ClauseGroup == nil {
		return nil, errors.New("clauseGroup is required")
	}
	return &Delete{
		connectionID:   d.ConnectionID,
		tableID:        d.TableID,
		clauseGroup:    d.ClauseGroup,
		allowFullTable: d.AllowFullTable,
		outputTypes:    ns.OutputTypes,
	}, nil
}

type Delete struct {
	connectionID   int64
	tableID        int64
	clauseGroup    *ClauseGroup
	allowFullTable bool
	outputTypes    map[string]*vo.TypeInfo
}

func (d *Delete) Invoke(ctx context.Context, in map[string]any) (map[string]any, error) {
	cg, err := convertClauseGroupToConditionGroup(d.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	if (cg == nil || len(cg.Conditions) == 0) && !d.allowFullTable {
		return nil, errors.New("删除/更新数据节点必须配置非空过滤条件（禁止全表无条件操作）；如确需全表执行请显式开启 allow_full_table")
	}
	res, err := crossdatasource.DefaultSVC().Delete(ctx, &crossdatasource.DeleteRequest{
		SpaceID:      getExecSpaceID(ctx),
		ConnectionID: d.connectionID,
		TableID:      d.tableID,
		Conditions:   cg,
	})
	if err != nil {
		return nil, err
	}
	return responseFormatted(d.outputTypes, res)
}

func (d *Delete) ToCallbackInput(_ context.Context, in map[string]any) (*nodes.StructuredCallbackInput, error) {
	cg, err := convertClauseGroupToConditionGroup(d.clauseGroup, in)
	if err != nil {
		return nil, err
	}
	return &nodes.StructuredCallbackInput{
		Input: map[string]any{
			"datasourceRef": map[string]any{
				"connectionID": strconv.FormatInt(d.connectionID, 10),
				"tableID":      strconv.FormatInt(d.tableID, 10),
			},
			"deleteParam": map[string]any{
				"condition": toCallbackCondition(cg),
			},
		},
	}, nil
}

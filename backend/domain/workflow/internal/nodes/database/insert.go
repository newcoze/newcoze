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

type InsertConfig struct {
	ConnectionID int64
	TableID      int64
}

func (i *InsertConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeDatabaseInsert,
		Name:    n.Data.Meta.Title,
		Configs: i,
	}

	connID, tableID, err := parseDatasourceRef(n, true)
	if err != nil {
		return nil, err
	}
	i.ConnectionID = connID
	i.TableID = tableID

	if err = setDatabaseInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (i *InsertConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if i.ConnectionID <= 0 || i.TableID <= 0 {
		return nil, errors.New("datasource connectionID and tableID are required")
	}
	return &Insert{
		connectionID: i.ConnectionID,
		tableID:      i.TableID,
		outputTypes:  ns.OutputTypes,
	}, nil
}

type Insert struct {
	connectionID int64
	tableID      int64
	outputTypes  map[string]*vo.TypeInfo
}

func (is *Insert) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	res, err := crossdatasource.DefaultSVC().Insert(ctx, &crossdatasource.InsertRequest{
		SpaceID:      getExecSpaceID(ctx),
		ConnectionID: is.connectionID,
		TableID:      is.tableID,
		Fields:       parseToInput(input),
	})
	if err != nil {
		return nil, err
	}
	return responseFormatted(is.outputTypes, res)
}

func (is *Insert) ToCallbackInput(_ context.Context, input map[string]any) (*nodes.StructuredCallbackInput, error) {
	fs := parseToInput(input)
	fieldInfo := make([]map[string]any, 0, len(fs))
	for k, v := range fs {
		fieldInfo = append(fieldInfo, map[string]any{"fieldName": k, "fieldValue": v})
	}
	return &nodes.StructuredCallbackInput{
		Input: map[string]any{
			"datasourceRef": map[string]any{
				"connectionID": strconv.FormatInt(is.connectionID, 10),
				"tableID":      strconv.FormatInt(is.tableID, 10),
			},
			"insertParam": map[string]any{"fieldInfo": fieldInfo},
		},
	}, nil
}

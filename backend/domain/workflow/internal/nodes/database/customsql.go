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

	crossdatasource "github.com/newcoze/newcoze/backend/crossdomain/datasource"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
)

type CustomSQLConfig struct {
	ConnectionID   int64
	SQLTemplate    string
	AllowDDL       bool
	AllowFullTable bool
}

func (c *CustomSQLConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeDatabaseCustomSQL,
		Name:    n.Data.Meta.Title,
		Configs: c,
	}

	connID, _, err := parseDatasourceRef(n, false)
	if err != nil {
		return nil, err
	}
	c.ConnectionID = connID

	if n.Data.Inputs.SQL == "" {
		return nil, errors.New("sql is required")
	}
	c.SQLTemplate = n.Data.Inputs.SQL
	c.AllowDDL = parseStaticAllowFlag(n.Data.Inputs.InputParameters, allowDDLKey)
	c.AllowFullTable = parseStaticAllowFlag(n.Data.Inputs.InputParameters, allowFullTableKey)

	// Exclude static safety flags (allow_ddl / allow_full_table) from the runtime input schema
	// so they are not wired as dynamic runtime inputs or forwarded as SQL query parameters.
	filteredNode := *n
	filteredData := *n.Data
	filteredInputs := *n.Data.Inputs
	filteredParams := make([]*vo.Param, 0, len(n.Data.Inputs.InputParameters))
	for _, p := range n.Data.Inputs.InputParameters {
		if p != nil && (p.Name == allowDDLKey || p.Name == allowFullTableKey) {
			continue
		}
		filteredParams = append(filteredParams, p)
	}
	filteredInputs.InputParameters = filteredParams
	filteredData.Inputs = &filteredInputs
	filteredNode.Data = &filteredData

	if err = convert.SetInputsForNodeSchema(&filteredNode, ns); err != nil {
		return nil, err
	}
	if err = convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (c *CustomSQLConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if c.ConnectionID <= 0 {
		return nil, errors.New("datasource connectionID is required")
	}
	if c.SQLTemplate == "" {
		return nil, errors.New("sql template is required")
	}
	return &CustomSQL{
		connectionID:   c.ConnectionID,
		sqlTemplate:    c.SQLTemplate,
		allowDDL:       c.AllowDDL,
		allowFullTable: c.AllowFullTable,
		outputTypes:    ns.OutputTypes,
	}, nil
}

type CustomSQL struct {
	connectionID   int64
	sqlTemplate    string
	allowDDL       bool
	allowFullTable bool
	outputTypes    map[string]*vo.TypeInfo
}

func (c *CustomSQL) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	if err := validateCustomSQLSafety(c.sqlTemplate, c.allowDDL, c.allowFullTable); err != nil {
		return nil, err
	}
	res, err := crossdatasource.DefaultSVC().CustomSQL(ctx, &crossdatasource.CustomSQLRequest{
		SpaceID:      getExecSpaceID(ctx),
		ConnectionID: c.connectionID,
		SQLTemplate:  c.sqlTemplate,
		Params:       input,
	})
	if err != nil {
		return nil, err
	}
	return responseFormatted(c.outputTypes, res)
}

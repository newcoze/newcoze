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

package datasource

import (
	"context"

	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

// QueryRequest describes a structured SELECT execution against a selected external table.
type QueryRequest struct {
	SpaceID      int64
	ConnectionID int64
	TableID      int64
	Fields       []string
	Distinct     []string
	Conditions   *extdb.ConditionGroup
	OrderBy      []extdb.OrderBy
	Limit        int
	Offset       int
}

// InsertRequest describes a structured INSERT execution against a selected external table.
type InsertRequest struct {
	SpaceID      int64
	ConnectionID int64
	TableID      int64
	Fields       map[string]any
}

// UpdateRequest describes a structured UPDATE execution against a selected external table.
type UpdateRequest struct {
	SpaceID      int64
	ConnectionID int64
	TableID      int64
	Fields       map[string]any
	Conditions   *extdb.ConditionGroup
}

// DeleteRequest describes a structured DELETE execution against a selected external table.
type DeleteRequest struct {
	SpaceID      int64
	ConnectionID int64
	TableID      int64
	Conditions   *extdb.ConditionGroup
}

// CustomSQLRequest describes a parameterized custom SQL execution against an external connection.
// Table access is intentionally governed by the external DB account permissions.
type CustomSQLRequest struct {
	SpaceID      int64
	ConnectionID int64
	SQLTemplate  string
	Params       map[string]any
}

// Executor is the cross-domain contract used by workflow nodes and permission checkers.
type Executor interface {
	Query(ctx context.Context, req *QueryRequest) (*extdb.QueryResult, error)
	Insert(ctx context.Context, req *InsertRequest) (*extdb.QueryResult, error)
	Update(ctx context.Context, req *UpdateRequest) (*extdb.QueryResult, error)
	Delete(ctx context.Context, req *DeleteRequest) (*extdb.QueryResult, error)
	CustomSQL(ctx context.Context, req *CustomSQLRequest) (*extdb.QueryResult, error)

	MGetConnections(ctx context.Context, ids []int64) ([]*entity.Connection, error)
	MGetTables(ctx context.Context, tableIDs []int64) ([]*entity.SelectedTable, error)
}

var defaultSVC Executor

func DefaultSVC() Executor {
	return defaultSVC
}

func SetDefaultSVC(svc Executor) {
	defaultSVC = svc
}

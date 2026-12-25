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

package entity

import (
	"fmt"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

// Connection represents a space-scoped external relational database connection.
type Connection struct {
	ID             int64
	SpaceID        int64
	Name           string
	Description    string
	IconURI        string
	DBType         extdb.DBType
	Host           string
	Port           int
	DatabaseName   string
	Username       string
	PasswordCipher string
	Options        extdb.ConnOptions
	CreatorID      int64
	CreatedAt      int64
	UpdatedAt      int64
	TableCount     int64
}

// SelectedTable represents a table explicitly allowed for workflow structured CRUD nodes.
// Column schemas are NEVER persisted; they are always introspected in real time.
type SelectedTable struct {
	ID           int64
	ConnectionID int64
	SpaceID      int64
	SchemaName   string
	TableName    string
	Description  string
	CreatedAt    int64
	UpdatedAt    int64
}

// BrowseTableView enriches a live external table listing with local selection state.
type BrowseTableView struct {
	Schema     string `json:"schema_name"`
	Name       string `json:"table_name"`
	TableType  string `json:"table_type"`
	Comment    string `json:"comment,omitempty"`
	IsSelected bool   `json:"is_selected"`
	TableID    int64  `json:"table_id,string,omitempty"`
}

// ResourceInUseError is returned when deleting a connection or unselecting a table
// that is still referenced by at least one workflow draft or published version.
type ResourceInUseError struct {
	Message              string
	ReferencingWorkflows []*crossworkflow.ReferencingWorkflow
}

func (e *ResourceInUseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("resource is still referenced by %d workflow(s)", len(e.ReferencingWorkflows))
}

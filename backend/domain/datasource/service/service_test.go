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

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/domain/datasource/repository"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	wfEntity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/extdb"
)

type stubIDGen struct{ v atomic.Int64 }

func (g *stubIDGen) GenID(context.Context) (int64, error) { return g.v.Add(1), nil }
func (g *stubIDGen) GenMultiIDs(_ context.Context, n int) ([]int64, error) {
	out := make([]int64, n)
	for i := range n {
		out[i] = g.v.Add(1)
	}
	return out, nil
}

type stubWorkflowRefSvc struct {
	direct   map[int64][]*crossworkflow.ReferencingWorkflow
	byParent map[int64][]*crossworkflow.ReferencingWorkflow
}

func (s *stubWorkflowRefSvc) WorkflowAsModelTool(context.Context, []*vo.GetPolicy) ([]workflow.ToolFromWorkflow, error) {
	return nil, nil
}
func (s *stubWorkflowRefSvc) WithResumeToolWorkflow(*wfEntity.ToolInterruptEvent, string, map[string]*wfEntity.ToolInterruptEvent) compose.Option {
	return compose.Option{}
}
func (s *stubWorkflowRefSvc) SyncExecuteWorkflow(context.Context, workflowModel.ExecuteConfig, map[string]any) (*wfEntity.WorkflowExecution, vo.TerminatePlan, error) {
	return nil, vo.ReturnVariables, nil
}
func (s *stubWorkflowRefSvc) StreamExecute(context.Context, workflowModel.ExecuteConfig, map[string]any) (*schema.StreamReader[*wfEntity.Message], error) {
	return nil, nil
}
func (s *stubWorkflowRefSvc) WithExecuteConfig(workflowModel.ExecuteConfig) compose.Option {
	return compose.Option{}
}
func (s *stubWorkflowRefSvc) WithMessagePipe() (compose.Option, *schema.StreamReader[*wfEntity.Message], func()) {
	return compose.Option{}, nil, nil
}
func (s *stubWorkflowRefSvc) StreamResume(context.Context, *wfEntity.ResumeRequest, workflowModel.ExecuteConfig) (*schema.StreamReader[*wfEntity.Message], error) {
	return nil, nil
}
func (s *stubWorkflowRefSvc) MGet(context.Context, *vo.MGetPolicy) ([]*wfEntity.Workflow, int64, error) {
	return nil, 0, nil
}
func (s *stubWorkflowRefSvc) ListReferencingWorkflows(_ context.Context, _ crossworkflow.ResourceRefType, resID int64) ([]*crossworkflow.ReferencingWorkflow, error) {
	return s.direct[resID], nil
}
func (s *stubWorkflowRefSvc) ListReferencingWorkflowsByParent(_ context.Context, _ crossworkflow.ResourceRefType, parentID int64) ([]*crossworkflow.ReferencingWorkflow, error) {
	return s.byParent[parentID], nil
}

func setupDatasourceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE datasource_connection (
			id INTEGER PRIMARY KEY,
			space_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			icon_uri TEXT NOT NULL DEFAULT '',
			db_type TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			database_name TEXT NOT NULL,
			username TEXT NOT NULL,
			password_cipher TEXT NOT NULL DEFAULT '',
			options TEXT NOT NULL DEFAULT '{}',
			creator_id INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0,
			deleted_at DATETIME
		);
		CREATE TABLE datasource_table (
			id INTEGER PRIMARY KEY,
			connection_id INTEGER NOT NULL,
			space_id INTEGER NOT NULL,
			schema_name TEXT NOT NULL DEFAULT '',
			table_name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0,
			deleted_at DATETIME
		);
	`).Error)
	return db
}

func TestDeleteConnectionAndUnselectTableRefProtection(t *testing.T) {
	db := setupDatasourceTestDB(t)
	gen := &stubIDGen{}
	repo := repository.NewRepository(db, gen)
	svc := NewService(db, gen, extdb.NewManager())
	ctx := context.Background()

	conn, err := repo.CreateConnection(ctx, &entity.Connection{
		SpaceID: 10, Name: "Prod PG", DBType: extdb.DBTypePostgres,
		Host: "db.example.com", Port: 5432, DatabaseName: "app", Username: "ro",
	})
	require.NoError(t, err)

	tables, err := repo.SelectTables(ctx, conn.ID, conn.SpaceID, []entity.SelectedTable{
		{SchemaName: "public", TableName: "orders"},
	})
	require.NoError(t, err)
	require.Len(t, tables, 1)
	tbl := tables[0]

	stubWF := &stubWorkflowRefSvc{
		direct:   map[int64][]*crossworkflow.ReferencingWorkflow{},
		byParent: map[int64][]*crossworkflow.ReferencingWorkflow{},
	}
	prev := crossworkflow.DefaultSVC()
	crossworkflow.SetDefaultSVC(stubWF)
	t.Cleanup(func() { crossworkflow.SetDefaultSVC(prev) })

	// 1. Direct table ref blocks unselect AND parent connection delete.
	ref := &crossworkflow.ReferencingWorkflow{WorkflowID: 99, WorkflowName: "Orders Sync", SpaceID: 10, Stages: []string{"published"}}
	stubWF.direct[tbl.ID] = []*crossworkflow.ReferencingWorkflow{ref}
	stubWF.byParent[conn.ID] = []*crossworkflow.ReferencingWorkflow{ref}

	var inUse *entity.ResourceInUseError
	err = svc.UnselectTable(ctx, tbl.ID)
	require.True(t, errors.As(err, &inUse))
	require.Len(t, inUse.ReferencingWorkflows, 1)
	require.Equal(t, int64(99), inUse.ReferencingWorkflows[0].WorkflowID)

	inUse = nil
	err = svc.DeleteConnection(ctx, conn.ID)
	require.True(t, errors.As(err, &inUse))
	require.Len(t, inUse.ReferencingWorkflows, 1)

	// 2. Direct connection ref (e.g. CustomSQL) also blocks delete.
	delete(stubWF.direct, tbl.ID)
	delete(stubWF.byParent, conn.ID)
	stubWF.direct[conn.ID] = []*crossworkflow.ReferencingWorkflow{
		{WorkflowID: 100, WorkflowName: "Adhoc Report", SpaceID: 10, Stages: []string{"draft"}},
	}

	require.NoError(t, svc.UnselectTable(ctx, tbl.ID))

	inUse = nil
	err = svc.DeleteConnection(ctx, conn.ID)
	require.True(t, errors.As(err, &inUse))
	require.Equal(t, int64(100), inUse.ReferencingWorkflows[0].WorkflowID)

	// 3. Clearing references allows deleting connection cleanly.
	delete(stubWF.direct, conn.ID)
	require.NoError(t, svc.DeleteConnection(ctx, conn.ID))

	got, err := svc.GetConnection(ctx, conn.ID)
	require.NoError(t, err)
	require.Nil(t, got)
}

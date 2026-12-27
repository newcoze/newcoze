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

package repo

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

type resRefSeqIDGen struct{ v atomic.Int64 }

func (g *resRefSeqIDGen) GenID(context.Context) (int64, error) {
	return g.v.Add(1), nil
}

func (g *resRefSeqIDGen) GenMultiIDs(_ context.Context, counts int) ([]int64, error) {
	out := make([]int64, counts)
	for i := range counts {
		out[i] = g.v.Add(1)
	}
	return out, nil
}

func TestExtractWorkflowResourceRefs(t *testing.T) {
	canvas := `{
		"nodes": [
			{
				"id": "n1",
				"type": "43",
				"data": { "inputs": { "datasourceRef": { "connectionID": "100", "tableID": "200" } } }
			},
			{
				"id": "n2",
				"type": "12",
				"data": { "inputs": { "datasourceRef": { "connectionID": "101" } } }
			},
			{
				"id": "loop1",
				"type": "21",
				"blocks": [
					{
						"id": "n3",
						"type": "46",
						"data": { "inputs": { "datasourceRef": { "connectionID": "100", "tableID": "201" } } }
					},
					{
						"id": "n4",
						"type": "9",
						"data": { "inputs": { "workflowId": "300" } }
					},
					{
						"id": "n5",
						"type": "4",
						"data": { "inputs": { "apiParam": [
							{ "name": "pluginID", "input": { "value": { "content": "400" } } },
							{ "name": "apiID", "input": { "value": { "content": "401" } } }
						] } }
					},
					{
						"id": "n6",
						"type": "6",
						"data": { "inputs": { "datasetParam": [
							{ "name": "datasetList", "input": { "value": { "content": [ { "id": "500" } ] } } }
						] } }
					},
					{
						"id": "n7",
						"type": "3",
						"data": { "inputs": { "llmParam": [
							{ "name": "modelType", "input": { "value": { "content": "600" } } }
						] } }
					}
				]
			}
		]
	}`

	refs := ExtractWorkflowResourceRefs(canvas)
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefDatasourceConn, ResourceID: 100})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefDatasourceConn, ResourceID: 101})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefDatasourceTable, ResourceID: 200, ParentID: 100})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefDatasourceTable, ResourceID: 201, ParentID: 100})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefSubWorkflow, ResourceID: 300})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefMCPServer, ResourceID: 400})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefMCPTool, ResourceID: 401, ParentID: 400})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefKnowledge, ResourceID: 500})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefModel, ResourceID: 600})
}

func TestSyncAndQueryWorkflowResourceRefsLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE workflow_meta (
			id INTEGER PRIMARY KEY,
			space_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			deleted_at DATETIME
		);
		CREATE TABLE workflow_resource_ref (
			id INTEGER PRIMARY KEY,
			workflow_id INTEGER NOT NULL,
			ref_stage INTEGER NOT NULL,
			resource_type INTEGER NOT NULL,
			resource_id INTEGER NOT NULL,
			parent_id INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL DEFAULT 0
		);
	`).Error)
	require.NoError(t, db.Exec(`INSERT INTO workflow_meta (id, space_id, name) VALUES (1, 10, 'Order Flow')`).Error)

	gen := &resRefSeqIDGen{}
	r := &RepositoryImpl{db: db, IDGenerator: gen}
	ctx := context.Background()

	// 1. Draft references table 200 (parent conn 100)
	err = syncWorkflowResourceRefs(ctx, db, gen, 1, vo.ResourceRefStageDraft, []ResourceRefItem{
		{ResourceType: vo.ResourceRefDatasourceConn, ResourceID: 100},
		{ResourceType: vo.ResourceRefDatasourceTable, ResourceID: 200, ParentID: 100},
	})
	require.NoError(t, err)

	got, err := r.ListReferencingWorkflows(ctx, vo.ResourceRefDatasourceTable, 200)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, []string{"draft"}, got[0].Stages)

	// 2. Publish workflow -> both draft & published
	err = syncWorkflowResourceRefs(ctx, db, gen, 1, vo.ResourceRefStagePublished, []ResourceRefItem{
		{ResourceType: vo.ResourceRefDatasourceConn, ResourceID: 100},
		{ResourceType: vo.ResourceRefDatasourceTable, ResourceID: 200, ParentID: 100},
	})
	require.NoError(t, err)

	got, err = r.ListReferencingWorkflows(ctx, vo.ResourceRefDatasourceTable, 200)
	require.NoError(t, err)
	require.Equal(t, []string{"draft", "published"}, got[0].Stages)

	// 3. Remove from draft WITHOUT republishing -> still blocked by published!
	err = syncWorkflowResourceRefs(ctx, db, gen, 1, vo.ResourceRefStageDraft, nil)
	require.NoError(t, err)

	got, err = r.ListReferencingWorkflows(ctx, vo.ResourceRefDatasourceTable, 200)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, []string{"published"}, got[0].Stages)

	// 4. Parent cascade lookup hits conn 100 via table 200
	byParent, err := r.ListReferencingWorkflowsByParent(ctx, vo.ResourceRefDatasourceTable, 100)
	require.NoError(t, err)
	require.Len(t, byParent, 1)

	// 5. Republish without ref -> allowed
	err = syncWorkflowResourceRefs(ctx, db, gen, 1, vo.ResourceRefStagePublished, nil)
	require.NoError(t, err)

	got, err = r.ListReferencingWorkflows(ctx, vo.ResourceRefDatasourceTable, 200)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestExtractWorkflowResourceRefsAgentNode(t *testing.T) {
	canvas := `{
		"nodes": [
			{
				"id": "agent-1",
				"type": "68",
				"data": {
					"inputs": {
						"llmParam": [
							{"name": "modelType", "input": {"type": "integer", "value": {"type": "literal", "content": "777"}}}
						],
						"agentParam": {
							"skills": [{"skill_id": "9001", "version": "1.0.0"}],
							"mcp_tools": [{"server_id": "8001", "tool_id": "8002"}],
							"workflows": [{"workflow_id": "7001"}],
							"knowledge_list": [{"knowledge_id": "6001", "version": "latest"}]
						}
					}
				}
			}
		]
	}`
	refs := ExtractWorkflowResourceRefs(canvas)
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefModel, ResourceID: 777})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefSkill, ResourceID: 9001})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefMCPServer, ResourceID: 8001})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefMCPTool, ResourceID: 8002, ParentID: 8001})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefSubWorkflow, ResourceID: 7001})
	require.Contains(t, refs, ResourceRefItem{ResourceType: vo.ResourceRefKnowledge, ResourceID: 6001})
}

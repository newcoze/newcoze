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
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
)

// WorkflowResourceRefModel maps to the workflow_resource_ref table.
type WorkflowResourceRefModel struct {
	ID           int64 `gorm:"column:id;primaryKey"`
	WorkflowID   int64 `gorm:"column:workflow_id;not null"`
	RefStage     int16 `gorm:"column:ref_stage;not null"`
	ResourceType int16 `gorm:"column:resource_type;not null"`
	ResourceID   int64 `gorm:"column:resource_id;not null"`
	ParentID     int64 `gorm:"column:parent_id;not null"`
	CreatedAt    int64 `gorm:"column:created_at;not null"`
}

func (*WorkflowResourceRefModel) TableName() string { return "workflow_resource_ref" }

// ResourceRefItem is a deduplicated resource reference extracted from a workflow canvas.
type ResourceRefItem struct {
	ResourceType int16
	ResourceID   int64
	ParentID     int64
}

type refKey struct {
	resType int16
	resID   int64
}

// ExtractWorkflowResourceRefs scans a workflow canvas JSON (recursively traversing
// Loop/Batch sub-blocks) and returns all unique external resource references.
func ExtractWorkflowResourceRefs(canvasJSON string) []ResourceRefItem {
	if strings.TrimSpace(canvasJSON) == "" {
		return nil
	}
	var parsed struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := sonic.UnmarshalString(canvasJSON, &parsed); err != nil {
		return nil
	}

	seen := make(map[refKey]ResourceRefItem)
	add := func(resType int16, resID, parentID int64) {
		if resID <= 0 {
			return
		}
		k := refKey{resType: resType, resID: resID}
		if existing, ok := seen[k]; ok {
			if existing.ParentID == 0 && parentID > 0 {
				existing.ParentID = parentID
				seen[k] = existing
			}
			return
		}
		seen[k] = ResourceRefItem{
			ResourceType: resType,
			ResourceID:   resID,
			ParentID:     parentID,
		}
	}

	var walkNodes func(nodes []map[string]any)
	walkNodes = func(nodes []map[string]any) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			nTypeStr, _ := n["type"].(string)
			nType := entity.IDStrToNodeType(nTypeStr)
			data, _ := n["data"].(map[string]any)
			inputs, _ := data["inputs"].(map[string]any)

			if inputs != nil {
				// 1. External database nodes (all 5 types).
				if isDatabaseNodeType(nType) {
					extractDatasourceRef(inputs, nType != entity.NodeTypeDatabaseCustomSQL, add)
				}

				// 2. Sub-workflow node.
				if nType == entity.NodeTypeSubWorkflow {
					if wfID := parseAnyInt64(inputs["workflowId"]); wfID > 0 {
						add(vo.ResourceRefSubWorkflow, wfID, 0)
					} else if wfID := parseAnyInt64(inputs["workflowID"]); wfID > 0 {
						add(vo.ResourceRefSubWorkflow, wfID, 0)
					}
				}

				// 3. Plugin / API node.
				if nType == entity.NodeTypePlugin {
					var pID, tID int64
					if apiParams, ok := inputs["apiParam"].([]any); ok {
						for _, raw := range apiParams {
							pm, ok := raw.(map[string]any)
							if !ok {
								continue
							}
							name, _ := pm["name"].(string)
							switch name {
							case "pluginID", "pluginId", "plugin_id":
								pID = parseParamContentInt64(pm)
							case "apiID", "apiId", "api_id":
								tID = parseParamContentInt64(pm)
							}
						}
					}
					if pID > 0 {
						add(vo.ResourceRefMCPServer, pID, 0)
						if tID > 0 {
							add(vo.ResourceRefMCPTool, tID, pID)
						}
					}
				}

				// 4. Knowledge retrieval node.
				if nType == entity.NodeTypeKnowledgeRetriever {
					extractKnowledgeParamRefs(inputs, add)
				}

				// 5. LLM / Intent / QA model references.
				extractModelRefs(inputs, add)

				// 6. LLM fcParam references (sub-workflows, plugins, knowledge).
				if fcParam, ok := inputs["fcParam"].(map[string]any); ok {
					extractFCParamRefs(fcParam, add)
				}

				// 7. Agent node agentParam references (skills, MCP tools, workflows, knowledge).
				if agentParam, ok := inputs["agentParam"].(map[string]any); ok {
					extractAgentParamRefs(agentParam, add)
				}
			}

			// Recurse into nested blocks (Loop / Batch).
			if rawBlocks, ok := n["blocks"].([]any); ok {
				nested := make([]map[string]any, 0, len(rawBlocks))
				for _, rb := range rawBlocks {
					if m, ok := rb.(map[string]any); ok {
						nested = append(nested, m)
					}
				}
				if len(nested) > 0 {
					walkNodes(nested)
				}
			}
		}
	}

	walkNodes(parsed.Nodes)

	out := make([]ResourceRefItem, 0, len(seen))
	for _, item := range seen {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResourceType != out[j].ResourceType {
			return out[i].ResourceType < out[j].ResourceType
		}
		return out[i].ResourceID < out[j].ResourceID
	})
	return out
}

func isDatabaseNodeType(t entity.NodeType) bool {
	switch t {
	case entity.NodeTypeDatabaseCustomSQL,
		entity.NodeTypeDatabaseQuery,
		entity.NodeTypeDatabaseInsert,
		entity.NodeTypeDatabaseUpdate,
		entity.NodeTypeDatabaseDelete:
		return true
	default:
		return false
	}
}

func extractDatasourceRef(inputs map[string]any, includeTable bool, add func(int16, int64, int64)) {
	ref, ok := inputs["datasourceRef"].(map[string]any)
	if !ok {
		return
	}
	connID := parseAnyInt64(ref["connectionID"])
	if connID == 0 {
		connID = parseAnyInt64(ref["connection_id"])
	}
	if connID > 0 {
		add(vo.ResourceRefDatasourceConn, connID, 0)
	}
	if includeTable {
		tableID := parseAnyInt64(ref["tableID"])
		if tableID == 0 {
			tableID = parseAnyInt64(ref["table_id"])
		}
		if tableID > 0 {
			add(vo.ResourceRefDatasourceTable, tableID, connID)
		}
	}
}

func extractKnowledgeParamRefs(inputs map[string]any, add func(int16, int64, int64)) {
	rawParams, ok := inputs["datasetParam"].([]any)
	if !ok {
		return
	}
	for _, rp := range rawParams {
		pm, ok := rp.(map[string]any)
		if !ok {
			continue
		}
		name, _ := pm["name"].(string)
		ln := strings.ToLower(strings.TrimSpace(name))
		if ln != "datasetlist" && ln != "knowledgelist" {
			continue
		}
		in, _ := pm["input"].(map[string]any)
		val, _ := in["value"].(map[string]any)
		content := val["content"]
		items, ok := content.([]any)
		if !ok {
			continue
		}
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if id := parseAnyInt64(m["id"]); id > 0 {
					add(vo.ResourceRefKnowledge, id, 0)
				}
			} else if id := parseAnyInt64(it); id > 0 {
				add(vo.ResourceRefKnowledge, id, 0)
			}
		}
	}
}

func extractModelRefs(inputs map[string]any, add func(int16, int64, int64)) {
	if llmParam, ok := inputs["llmParam"].([]any); ok {
		for _, raw := range llmParam {
			pm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name, _ := pm["name"].(string)
			if name == "modelType" {
				if mid := parseParamContentInt64(pm); mid > 0 {
					add(vo.ResourceRefModel, mid, 0)
				}
			}
		}
	}
	if llmCfg, ok := inputs["llmParam"].(map[string]any); ok {
		if mid := parseAnyInt64(llmCfg["modelType"]); mid > 0 {
			add(vo.ResourceRefModel, mid, 0)
		}
	}
}

func extractFCParamRefs(fcParam map[string]any, add func(int16, int64, int64)) {
	if wfFC, ok := fcParam["workflowFCParam"].(map[string]any); ok {
		if list, ok := wfFC["workflowList"].([]any); ok {
			for _, raw := range list {
				if m, ok := raw.(map[string]any); ok {
					if id := parseAnyInt64(m["workflow_id"]); id > 0 {
						add(vo.ResourceRefSubWorkflow, id, 0)
					}
				}
			}
		}
	}
	if pFC, ok := fcParam["pluginFCParam"].(map[string]any); ok {
		if list, ok := pFC["pluginList"].([]any); ok {
			for _, raw := range list {
				if m, ok := raw.(map[string]any); ok {
					pID := parseAnyInt64(m["plugin_id"])
					tID := parseAnyInt64(m["api_id"])
					if pID > 0 {
						add(vo.ResourceRefMCPServer, pID, 0)
						if tID > 0 {
							add(vo.ResourceRefMCPTool, tID, pID)
						}
					}
				}
			}
		}
	}
	if kFC, ok := fcParam["knowledgeFCParam"].(map[string]any); ok {
		if list, ok := kFC["knowledgeList"].([]any); ok {
			for _, raw := range list {
				if m, ok := raw.(map[string]any); ok {
					if id := parseAnyInt64(m["id"]); id > 0 {
						add(vo.ResourceRefKnowledge, id, 0)
					}
				}
			}
		}
	}
}

func parseParamContentInt64(param map[string]any) int64 {
	in, _ := param["input"].(map[string]any)
	val, _ := in["value"].(map[string]any)
	return parseAnyInt64(val["content"])
}

func parseAnyInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		if x == float64(int64(x)) && x > 0 {
			return int64(x)
		}
	case string:
		if id, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return 0
}

// syncWorkflowResourceRefs performs a transactional diff sync for (workflowID, stage).
func syncWorkflowResourceRefs(ctx context.Context, tx *gorm.DB, gen idgen.IDGenerator, workflowID int64, stage int16, desired []ResourceRefItem) error {
	var existing []WorkflowResourceRefModel
	if err := tx.WithContext(ctx).
		Where("workflow_id = ? AND ref_stage = ?", workflowID, stage).
		Find(&existing).Error; err != nil {
		return err
	}

	desiredMap := make(map[refKey]ResourceRefItem, len(desired))
	for _, d := range desired {
		desiredMap[refKey{resType: d.ResourceType, resID: d.ResourceID}] = d
	}

	existingMap := make(map[refKey]WorkflowResourceRefModel, len(existing))
	var deleteIDs []int64
	for _, e := range existing {
		k := refKey{resType: e.ResourceType, resID: e.ResourceID}
		existingMap[k] = e
		if d, ok := desiredMap[k]; !ok || d.ParentID != e.ParentID {
			deleteIDs = append(deleteIDs, e.ID)
		}
	}
	if len(deleteIDs) > 0 {
		if err := tx.WithContext(ctx).Where("id IN ?", deleteIDs).Delete(&WorkflowResourceRefModel{}).Error; err != nil {
			return err
		}
	}

	var toInsert []ResourceRefItem
	for k, d := range desiredMap {
		if e, ok := existingMap[k]; !ok || e.ParentID != d.ParentID {
			toInsert = append(toInsert, d)
		}
	}
	if len(toInsert) == 0 {
		return nil
	}

	ids, err := gen.GenMultiIDs(ctx, len(toInsert))
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	rows := make([]WorkflowResourceRefModel, 0, len(toInsert))
	for i, item := range toInsert {
		rows = append(rows, WorkflowResourceRefModel{
			ID:           ids[i],
			WorkflowID:   workflowID,
			RefStage:     stage,
			ResourceType: item.ResourceType,
			ResourceID:   item.ResourceID,
			ParentID:     item.ParentID,
			CreatedAt:    now,
		})
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

func deleteWorkflowResourceRefs(ctx context.Context, tx *gorm.DB, workflowIDs ...int64) error {
	if len(workflowIDs) == 0 {
		return nil
	}
	return tx.WithContext(ctx).
		Where("workflow_id IN ?", workflowIDs).
		Delete(&WorkflowResourceRefModel{}).Error
}

type refQueryRow struct {
	WorkflowID   int64  `gorm:"column:workflow_id"`
	WorkflowName string `gorm:"column:workflow_name"`
	SpaceID      int64  `gorm:"column:space_id"`
	RefStage     int16  `gorm:"column:ref_stage"`
}

func aggregateRefRows(rows []refQueryRow) []*vo.ReferencingWorkflow {
	if len(rows) == 0 {
		return nil
	}
	type agg struct {
		wf        *vo.ReferencingWorkflow
		draft     bool
		published bool
	}
	byID := make(map[int64]*agg, len(rows))
	order := make([]int64, 0, len(rows))
	for _, r := range rows {
		a, ok := byID[r.WorkflowID]
		if !ok {
			a = &agg{
				wf: &vo.ReferencingWorkflow{
					WorkflowID:   r.WorkflowID,
					WorkflowName: r.WorkflowName,
					SpaceID:      r.SpaceID,
				},
			}
			byID[r.WorkflowID] = a
			order = append(order, r.WorkflowID)
		}
		switch r.RefStage {
		case vo.ResourceRefStageDraft:
			a.draft = true
		case vo.ResourceRefStagePublished:
			a.published = true
		}
	}
	out := make([]*vo.ReferencingWorkflow, 0, len(order))
	for _, id := range order {
		a := byID[id]
		stages := make([]string, 0, 2)
		if a.draft {
			stages = append(stages, "draft")
		}
		if a.published {
			stages = append(stages, "published")
		}
		a.wf.Stages = stages
		out = append(out, a.wf)
	}
	return out
}

func (r *RepositoryImpl) ListReferencingWorkflows(ctx context.Context, resType int16, resourceID int64) ([]*vo.ReferencingWorkflow, error) {
	var rows []refQueryRow
	err := r.db.WithContext(ctx).Raw(`
		SELECT r.workflow_id, COALESCE(w.name, '') AS workflow_name, COALESCE(w.space_id, 0) AS space_id, r.ref_stage
		FROM workflow_resource_ref r
		INNER JOIN workflow_meta w ON w.id = r.workflow_id AND w.deleted_at IS NULL
		WHERE r.resource_type = ? AND r.resource_id = ?
		ORDER BY r.workflow_id ASC, r.ref_stage ASC`, resType, resourceID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return aggregateRefRows(rows), nil
}

func (r *RepositoryImpl) ListReferencingWorkflowsByParent(ctx context.Context, resType int16, parentID int64) ([]*vo.ReferencingWorkflow, error) {
	var rows []refQueryRow
	err := r.db.WithContext(ctx).Raw(`
		SELECT r.workflow_id, COALESCE(w.name, '') AS workflow_name, COALESCE(w.space_id, 0) AS space_id, r.ref_stage
		FROM workflow_resource_ref r
		INNER JOIN workflow_meta w ON w.id = r.workflow_id AND w.deleted_at IS NULL
		WHERE r.resource_type = ? AND r.parent_id = ?
		ORDER BY r.workflow_id ASC, r.ref_stage ASC`, resType, parentID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return aggregateRefRows(rows), nil
}

func extractAgentParamRefs(agentParam map[string]any, add func(int16, int64, int64)) {
	if rawSkills, ok := agentParam["skills"].([]any); ok {
		for _, rs := range rawSkills {
			m, ok := rs.(map[string]any)
			if !ok {
				continue
			}
			sid := parseAnyInt64(m["skill_id"])
			if sid == 0 {
				sid = parseAnyInt64(m["skillId"])
			}
			if sid > 0 {
				add(vo.ResourceRefSkill, sid, 0)
			}
		}
	}
	if rawTools, ok := agentParam["mcp_tools"].([]any); ok {
		for _, rt := range rawTools {
			m, ok := rt.(map[string]any)
			if !ok {
				continue
			}
			srvID := parseAnyInt64(m["server_id"])
			if srvID == 0 {
				srvID = parseAnyInt64(m["serverId"])
			}
			toolID := parseAnyInt64(m["tool_id"])
			if toolID == 0 {
				toolID = parseAnyInt64(m["toolId"])
			}
			if srvID > 0 {
				add(vo.ResourceRefMCPServer, srvID, 0)
				if toolID > 0 {
					add(vo.ResourceRefMCPTool, toolID, srvID)
				}
			}
		}
	}
	if rawKBs, ok := agentParam["knowledge_list"].([]any); ok {
		for _, rk := range rawKBs {
			m, ok := rk.(map[string]any)
			if !ok {
				continue
			}
			kbID := parseAnyInt64(m["knowledge_id"])
			if kbID == 0 {
				kbID = parseAnyInt64(m["knowledgeId"])
			}
			if kbID == 0 {
				kbID = parseAnyInt64(m["id"])
			}
			if kbID > 0 {
				add(vo.ResourceRefKnowledge, kbID, 0)
			}
		}
	}
	if rawBoxes, ok := agentParam["fileboxes"].([]any); ok {
		for _, rb := range rawBoxes {
			m, ok := rb.(map[string]any)
			if !ok {
				continue
			}
			boxID := parseAnyInt64(m["filebox_id"])
			if boxID == 0 {
				boxID = parseAnyInt64(m["fileboxId"])
			}
			if boxID == 0 {
				boxID = parseAnyInt64(m["id"])
			}
			if boxID > 0 {
				add(vo.ResourceRefFileBox, boxID, 0)
			}
		}
	}
}

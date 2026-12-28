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

package workflow

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/sonic"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// validateCanvasSpaceReferences ensures every sub-workflow, knowledge dataset, plugin,
// and database referenced inside a workflow canvas JSON belongs strictly to spaceID.
// Prevents cross-space data exfiltration via forged canvas JSON.
func validateCanvasSpaceReferences(ctx context.Context, spaceID int64, canvasJSON string) error {
	if strings.TrimSpace(canvasJSON) == "" || spaceID <= 0 {
		return nil
	}
	deps := appinfra.ActiveDeps()
	if deps == nil || deps.DB == nil {
		return nil
	}

	var parsed struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := sonic.UnmarshalString(canvasJSON, &parsed); err != nil {
		return nil // structural validation is handled separately by ValidateTree
	}

	wfIDs, dsIDs, pluginIDs, connIDs, tableIDs, skillIDs, fileboxIDs := collectCanvasSpaceRefIDs(parsed.Nodes)

	checkTable := func(table, label string, idSet map[int64]struct{}) error {
		if len(idSet) == 0 {
			return nil
		}
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		var rows []struct {
			ID      int64 `gorm:"column:id"`
			SpaceID int64 `gorm:"column:space_id"`
		}
		if err := deps.DB.WithContext(ctx).Raw(
			fmt.Sprintf("SELECT id, space_id FROM %s WHERE id IN ?", table),
			ids,
		).Scan(&rows).Error; err != nil {
			return err
		}
		found := make(map[int64]bool, len(rows))
		for _, r := range rows {
			found[r.ID] = true
			if r.SpaceID != spaceID {
				if label == "knowledge" {
					return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", "referenced knowledge dataset not found in this space"))
				}
				return fmt.Errorf("%w: referenced %s %d belongs to another space", permission.ErrSpaceMismatch, label, r.ID)
			}
		}
		for _, id := range ids {
			if found[id] {
				continue
			}
			if label == "knowledge" {
				return errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", fmt.Sprintf("referenced knowledge dataset %d not found in this space", id)))
			}
			return fmt.Errorf("referenced %s %d not found in this space", label, id)
		}
		return nil
	}

	if err := checkTable("workflow_meta", "workflow", wfIDs); err != nil {
		return err
	}
	if err := checkTable("knowledge", "knowledge", dsIDs); err != nil {
		return err
	}
	if err := checkTable("mcp_server", "mcp_server", pluginIDs); err != nil {
		return err
	}
	if err := checkTable("datasource_connection", "datasource_connection", connIDs); err != nil {
		return err
	}
	if err := checkTable("datasource_table", "datasource_table", tableIDs); err != nil {
		return err
	}
	if err := checkTable("skill", "skill", skillIDs); err != nil {
		return err
	}
	if err := checkTable("file_box", "file_box", fileboxIDs); err != nil {
		return err
	}
	return nil
}

// requireWorkflowAccess checks caller space role AND asserts the workflow belongs to spaceID.
func requireWorkflowAccess(ctx context.Context, userID, spaceID, workflowID int64, action permission.Action) error {
	if err := permission.RequireSpaceRole(ctx, spaceID, userID, action); err != nil {
		return err
	}
	if workflowID <= 0 {
		return nil
	}
	deps := appinfra.ActiveDeps()
	if deps == nil || deps.DB == nil {
		return nil
	}
	var wfSpaceID int64
	err := deps.DB.WithContext(ctx).Raw(
		"SELECT space_id FROM workflow_meta WHERE id = ? AND deleted_at IS NULL",
		workflowID,
	).Scan(&wfSpaceID).Error
	if err != nil {
		return err
	}
	if wfSpaceID == 0 {
		return vo.WrapError(errno.ErrWorkflowNotFound, fmt.Errorf("workflow %d not found", workflowID), errorx.KV("id", strconv.FormatInt(workflowID, 10)))
	}
	return permission.AssertResourceInSpace(wfSpaceID, spaceID)
}

func collectCanvasSpaceRefIDs(nodes []map[string]any) (wfIDs, dsIDs, pluginIDs, connIDs, tableIDs, skillIDs, fileboxIDs map[int64]struct{}) {
	wfIDs = map[int64]struct{}{}
	dsIDs = map[int64]struct{}{}
	pluginIDs = map[int64]struct{}{}
	connIDs = map[int64]struct{}{}
	tableIDs = map[int64]struct{}{}
	skillIDs = map[int64]struct{}{}
	fileboxIDs = map[int64]struct{}{}
	var walk func(v any, keyHint string, kbCtx bool)
	walk = func(v any, keyHint string, kbCtx bool) {
		addInt := func(id int64) {
			if id <= 0 {
				return
			}
			switch keyHint {
			case "workflowid", "workflow_id":
				wfIDs[id] = struct{}{}
			case "datasetid", "dataset_id", "knowledgeid", "knowledge_id", "datasetlist", "knowledgelist":
				dsIDs[id] = struct{}{}
			case "id":
				if kbCtx {
					dsIDs[id] = struct{}{}
				}
			case "pluginid", "plugin_id", "mcpserverid", "mcp_server_id", "server_id":
				pluginIDs[id] = struct{}{}
			case "connectionid", "connection_id":
				connIDs[id] = struct{}{}
			case "tableid", "table_id":
				tableIDs[id] = struct{}{}
			case "skillid", "skill_id":
				skillIDs[id] = struct{}{}
			case "fileboxid", "filebox_id", "box_id":
				fileboxIDs[id] = struct{}{}
			}
		}
		switch x := v.(type) {
		case map[string]any:
			// 参数列表元素（datasetParam 项）的 name 为 datasetList / knowledgeList 时，其整个 input.value.content 子树都是知识库引用。
			paramIsKBList := false
			if nv, ok := x["name"].(string); ok {
				lnv := strings.ToLower(strings.TrimSpace(nv))
				if lnv == "datasetlist" || lnv == "knowledgelist" {
					paramIsKBList = true
				}
			}
			for k, val := range x {
				lk := strings.ToLower(k)
				nextKB := kbCtx || paramIsKBList || lk == "datasetlist" || lk == "knowledgelist"
				walk(val, lk, nextKB)
			}
		case []any:
			for _, elem := range x {
				walk(elem, keyHint, kbCtx)
			}
		case string:
			if id, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
				if kbCtx {
					if id > 0 {
						dsIDs[id] = struct{}{}
					}
					return
				}
				addInt(id)
			}
		case float64:
			if x == float64(int64(x)) {
				addInt(int64(x))
			}
		}
	}
	for _, n := range nodes {
		walk(n, "", false)
	}
	return wfIDs, dsIDs, pluginIDs, connIDs, tableIDs, skillIDs, fileboxIDs
}

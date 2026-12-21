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

	wfIDs := map[int64]struct{}{}
	dsIDs := map[int64]struct{}{}
	pluginIDs := map[int64]struct{}{}
	dbIDs := map[int64]struct{}{}

	var walk func(v any, keyHint string)
	walk = func(v any, keyHint string) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				walk(val, strings.ToLower(k))
			}
		case []any:
			for _, elem := range x {
				walk(elem, keyHint)
			}
		case string:
			id, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
			if err != nil || id <= 0 {
				return
			}
			switch keyHint {
			case "workflowid", "workflow_id":
				wfIDs[id] = struct{}{}
			case "datasetid", "dataset_id", "knowledgeid", "knowledge_id":
				dsIDs[id] = struct{}{}
			case "pluginid", "plugin_id":
				pluginIDs[id] = struct{}{}
			case "databaseinfolist", "database_id", "databaseid":
				dbIDs[id] = struct{}{}
			}
		}
	}

	for _, n := range parsed.Nodes {
		walk(n, "")
	}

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
		for _, r := range rows {
			if r.SpaceID != spaceID {
				return fmt.Errorf("%w: referenced %s %d belongs to another space", permission.ErrSpaceMismatch, label, r.ID)
			}
		}
		return nil
	}

	if err := checkTable("workflow_meta", "workflow", wfIDs); err != nil {
		return err
	}
	if err := checkTable("knowledge", "knowledge", dsIDs); err != nil {
		return err
	}
	if err := checkTable("plugin_draft", "plugin", pluginIDs); err != nil {
		return err
	}
	if err := checkTable("draft_database_info", "database", dbIDs); err != nil {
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

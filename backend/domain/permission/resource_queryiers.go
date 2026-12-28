/*
 * Copyright 2025 coze-dev Authors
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

package permission

import (
	"context"
	"fmt"

	"github.com/newcoze/newcoze/backend/crossdomain/datasource"
	crossfilebox "github.com/newcoze/newcoze/backend/crossdomain/filebox"
	"github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	crossskill "github.com/newcoze/newcoze/backend/crossdomain/skill"
	crossuser "github.com/newcoze/newcoze/backend/crossdomain/user"
	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"

	knowledgeModel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
)

type PluginResourceQueryer struct {
	mcpService crossmcp.Service
}

func NewPluginResourceQueryer() *PluginResourceQueryer {
	return &PluginResourceQueryer{
		mcpService: crossmcp.DefaultSVC(),
	}
}

func (q *PluginResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, _ *bool) ([]*ResourceInfo, error) {
	servers, err := q.mcpService.MGetServers(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query mcp servers: %w", err)
	}
	var result []*ResourceInfo
	for _, srv := range servers {
		if srv == nil {
			continue
		}
		result = append(result, &ResourceInfo{
			ID:        srv.ID,
			CreatorID: srv.CreatorID,
			SpaceID:   &srv.SpaceID,
		})
	}
	return result, nil
}

func (q *PluginResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypePlugin
}

type SkillResourceQueryer struct {
	skillService crossskill.Skill
}

func NewSkillResourceQueryer() *SkillResourceQueryer {
	return &SkillResourceQueryer{
		skillService: crossskill.DefaultSVC(),
	}
}

func (q *SkillResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, _ *bool) ([]*ResourceInfo, error) {
	skills, err := q.skillService.MGetSkills(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query skills: %w", err)
	}
	var result []*ResourceInfo
	for _, sk := range skills {
		if sk == nil {
			continue
		}
		result = append(result, &ResourceInfo{
			ID:        sk.ID,
			CreatorID: sk.CreatorID,
			SpaceID:   &sk.SpaceID,
		})
	}
	return result, nil
}

func (q *SkillResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeSkill
}

type FileBoxResourceQueryer struct {
	fileBoxService crossfilebox.FileBox
}

func NewFileBoxResourceQueryer() *FileBoxResourceQueryer {
	return &FileBoxResourceQueryer{
		fileBoxService: crossfilebox.DefaultSVC(),
	}
}

func (q *FileBoxResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, _ *bool) ([]*ResourceInfo, error) {
	boxes, err := q.fileBoxService.MGetFileBoxes(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query fileboxes: %w", err)
	}
	var result []*ResourceInfo
	for _, b := range boxes {
		if b == nil {
			continue
		}
		result = append(result, &ResourceInfo{
			ID:        b.ID,
			CreatorID: b.CreatorID,
			SpaceID:   &b.SpaceID,
		})
	}
	return result, nil
}

func (q *FileBoxResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeFileBox
}

type WorkflowResourceQueryer struct {
	workflowService crossworkflow.Workflow
}

func NewWorkflowResourceQueryer() *WorkflowResourceQueryer {
	return &WorkflowResourceQueryer{
		workflowService: crossworkflow.DefaultSVC(),
	}
}

func (q *WorkflowResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error) {

	workflows, _, err := q.workflowService.MGet(ctx, &vo.MGetPolicy{

		QType:    crossworkflow.FromDraft,
		MetaOnly: true,
		MetaQuery: vo.MetaQuery{
			IDs: resourceIDs,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query workflows: %w", err)
	}
	var result []*ResourceInfo
	for _, workflow := range workflows {
		result = append(result, &ResourceInfo{
			ID:        workflow.ID,
			CreatorID: workflow.CreatorID,
			SpaceID:   &workflow.SpaceID,
		})
	}

	return result, nil
}

func (q *WorkflowResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeWorkflow
}

type KnowledgeResourceQueryer struct {
	knowledgeService knowledge.Knowledge
}

func NewKnowledgeResourceQueryer() *KnowledgeResourceQueryer {
	return &KnowledgeResourceQueryer{
		knowledgeService: knowledge.DefaultSVC(),
	}
}

func (q *KnowledgeResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error) {

	resp, err := q.knowledgeService.MGetKnowledgeByID(ctx, &knowledgeModel.MGetKnowledgeByIDRequest{
		KnowledgeIDs: resourceIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query knowledge: %w", err)
	}

	var result []*ResourceInfo
	for _, knowledgeInfo := range resp.Knowledge {
		if knowledgeInfo != nil {
			result = append(result, &ResourceInfo{
				ID:        knowledgeInfo.ID,
				CreatorID: knowledgeInfo.CreatorID,
				SpaceID:   &knowledgeInfo.SpaceID,
			})
		}
	}

	return result, nil
}

func (q *KnowledgeResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeKnowledge
}

type DatabaseResourceQueryer struct {
	datasourceService datasource.Executor
}

func NewDatabaseResourceQueryer() *DatabaseResourceQueryer {
	return &DatabaseResourceQueryer{
		datasourceService: datasource.DefaultSVC(),
	}
}

func (q *DatabaseResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, _ *bool) ([]*ResourceInfo, error) {
	conns, err := q.datasourceService.MGetConnections(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query datasource connection: %w", err)
	}

	var result []*ResourceInfo
	for _, conn := range conns {
		if conn != nil {
			result = append(result, &ResourceInfo{
				ID:        conn.ID,
				CreatorID: conn.CreatorID,
				SpaceID:   &conn.SpaceID,
			})
		}
	}

	return result, nil
}

func (q *DatabaseResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeDatabase
}



type KnowledgeSliceResourceQueryer struct {
	knowledgeService knowledge.Knowledge
}

func NewKnowledgeSliceResourceQueryer() *KnowledgeSliceResourceQueryer {
	return &KnowledgeSliceResourceQueryer{
		knowledgeService: knowledge.DefaultSVC(),
	}
}

func (q *KnowledgeSliceResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error) {
	resp, err := q.knowledgeService.MGetSlice(ctx, &knowledgeModel.MGetSliceRequest{
		SliceIDs: resourceIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query knowledge slice: %w", err)
	}

	var result []*ResourceInfo
	for _, slice := range resp.Slices {
		if slice != nil {
			result = append(result, &ResourceInfo{
				ID:        slice.ID,
				CreatorID: slice.CreatorID,
				SpaceID:   &slice.SpaceID,
			})
		}
	}

	return result, nil
}

func (q *KnowledgeSliceResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeKnowledgeSlice
}

type KnowledgeDocumentResourceQueryer struct {
	knowledgeService knowledge.Knowledge
}

func NewKnowledgeDocumentResourceQueryer() *KnowledgeDocumentResourceQueryer {
	return &KnowledgeDocumentResourceQueryer{
		knowledgeService: knowledge.DefaultSVC(),
	}
}

func (q *KnowledgeDocumentResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error) {
	resp, err := q.knowledgeService.MGetDocument(ctx, &knowledgeModel.MGetDocumentRequest{
		DocumentIDs: resourceIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query knowledge document: %w", err)
	}

	var result []*ResourceInfo
	for _, document := range resp.Documents {
		if document != nil {
			result = append(result, &ResourceInfo{
				ID:        document.ID,
				CreatorID: document.CreatorID,
				SpaceID:   &document.SpaceID,
			})
		}
	}

	return result, nil
}

func (q *KnowledgeDocumentResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeKnowledgeDocument
}

type WorkspaceResourceQueryer struct {
	userService crossuser.User
}

func NewWorkspaceResourceQueryer() *WorkspaceResourceQueryer {
	return &WorkspaceResourceQueryer{
		userService: crossuser.DefaultSVC(),
	}
}

func (q *WorkspaceResourceQueryer) QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error) {
	// For workspace resources, we need to get space information for each user
	var result []*ResourceInfo

	spaces, err := q.userService.GetUserSpaceBySpaceID(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get user space list for space %v: %w", resourceIDs, err)
	}

	for _, space := range spaces {
		if space != nil {
			result = append(result, &ResourceInfo{
				ID:        space.ID,
				CreatorID: space.CreatedBy,
				SpaceID:   &space.ID,
			})
		}
	}

	return result, nil
}

func (q *WorkspaceResourceQueryer) GetResourceType() ResourceType {
	return ResourceTypeWorkspace
}

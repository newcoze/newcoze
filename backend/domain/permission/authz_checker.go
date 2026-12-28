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

package permission

import (
	"context"
	"fmt"
)

type ResourcePermissionRequest struct {
	ResourceType ResourceType
	ResourceIDs  []int64
	Action       Action
	OperatorID   int64
	IsDraft      *bool
}

type ResourceInfo struct {
	ID        int64
	CreatorID int64
	SpaceID   *int64
}

type ResourceQueryer interface {
	QueryResourceInfo(ctx context.Context, resourceIDs []int64, isDraft *bool) ([]*ResourceInfo, error)
	GetResourceType() ResourceType
}

type AuthzChecker struct {
	resourceQueryers map[ResourceType]ResourceQueryer
}

func NewAuthzChecker() *AuthzChecker {
	checker := &AuthzChecker{
		resourceQueryers: make(map[ResourceType]ResourceQueryer),
	}
	checker.registerResourceQueryers()
	return checker
}

func (c *AuthzChecker) registerResourceQueryers() {
	c.resourceQueryers[ResourceTypeWorkspace] = NewWorkspaceResourceQueryer()
	c.resourceQueryers[ResourceTypePlugin] = NewPluginResourceQueryer()
	c.resourceQueryers[ResourceTypeWorkflow] = NewWorkflowResourceQueryer()
	c.resourceQueryers[ResourceTypeKnowledge] = NewKnowledgeResourceQueryer()
	c.resourceQueryers[ResourceTypeKnowledgeSlice] = NewKnowledgeSliceResourceQueryer()
	c.resourceQueryers[ResourceTypeKnowledgeDocument] = NewKnowledgeDocumentResourceQueryer()
	c.resourceQueryers[ResourceTypeDatabase] = NewDatabaseResourceQueryer()
	c.resourceQueryers[ResourceTypeSkill] = NewSkillResourceQueryer()
	c.resourceQueryers[ResourceTypeFileBox] = NewFileBoxResourceQueryer()
}

// CheckResourcePermission enforces strict fail-closed space RBAC.
// - Empty resourceIDs or missing resource records ALWAYS return false (deny).
// - creator_id confers NO privilege; access strictly follows space_user role (editor=1, viewer=2).
func (c *AuthzChecker) CheckResourcePermission(ctx context.Context, req *ResourcePermissionRequest) (bool, error) {
	if len(req.ResourceIDs) == 0 || req.OperatorID <= 0 {
		return false, nil
	}
	queryer, exists := c.resourceQueryers[req.ResourceType]
	if !exists {
		return false, fmt.Errorf("unsupported resource type: %d", req.ResourceType)
	}
	resourceInfos, err := queryer.QueryResourceInfo(ctx, req.ResourceIDs, req.IsDraft)
	if err != nil {
		return false, fmt.Errorf("failed to query resource info: %w", err)
	}
	if len(resourceInfos) == 0 || len(resourceInfos) < len(req.ResourceIDs) {
		// Fail closed if any requested resource does not exist.
		return false, nil
	}
	for _, info := range resourceInfos {
		if info == nil || info.SpaceID == nil || *info.SpaceID <= 0 {
			return false, nil
		}
		if err := RequireSpaceRole(ctx, *info.SpaceID, req.OperatorID, req.Action); err != nil {
			if err == ErrForbidden || err == ErrSpaceMismatch {
				return false, nil
			}
			return false, err
		}
	}
	return true, nil
}

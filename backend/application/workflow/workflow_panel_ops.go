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
	"runtime/debug"
	"strconv"
	"strings"

	workflowModel2 "github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	skillsvc "github.com/newcoze/newcoze/backend/application/skill"
	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	mcpentity "github.com/newcoze/newcoze/backend/domain/mcp/entity"
	"github.com/newcoze/newcoze/backend/domain/permission"
	skillrepo "github.com/newcoze/newcoze/backend/domain/skill/repository"
	wfentity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/safego"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// CheckWorkflowReadPermission verifies that the current caller has read access to workflowID.
func (w *ApplicationService) CheckWorkflowReadPermission(ctx context.Context, workflowID int64) error {
	uID := ctxutil.MustGetUIDFromCtx(ctx)
	meta, err := GetWorkflowDomainSVC().Get(ctx, &vo.GetPolicy{ID: workflowID, MetaOnly: true})
	if err != nil || meta == nil {
		return vo.WrapError(errno.ErrWorkflowNotFound, fmt.Errorf("workflow %d not found", workflowID))
	}
	return requireWorkflowAccess(ctx, uID, meta.SpaceID, workflowID, permission.ActionRead)
}

// NodePanelSearch searches basic node templates, workflows, MCP plugin tools and skills.
func (w *ApplicationService) NodePanelSearch(ctx context.Context, req *workflowModel2.NodePanelSearchRequest) (
	resp *workflowModel2.NodePanelSearchResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	uID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.GetSpaceID())
	if err != nil {
		return nil, err
	}
	if err = permission.RequireSpaceRole(ctx, spaceID, uID, permission.ActionRead); err != nil {
		return nil, err
	}

	key := strings.TrimSpace(req.GetSearchKey())
	lowKey := strings.ToLower(key)
	st := req.GetSearchType()
	size := int(req.GetPageSize())
	if size <= 0 || size > 100 {
		size = 50
	}

	data := &workflowModel2.NodePanelSearchData{}
	flatList := make([]*workflowModel2.NodePanelSearchItem, 0)
	wantAll := st == workflowModel2.NodePanelSearchType_All
	wantWF := wantAll || st == workflowModel2.NodePanelSearchType_ResourceWorkflow ||
		st == workflowModel2.NodePanelSearchType_ProjectWorkflow
	wantPlugin := wantAll || st == workflowModel2.NodePanelSearchType_ResourcePlugin ||
		st == workflowModel2.NodePanelSearchType_ProjectPlugin || st == workflowModel2.NodePanelSearchType_StorePlugin ||
		st == workflowModel2.NodePanelSearchType_FavoritePlugin

	if wantWF {
		option := vo.MetaQuery{
			SpaceID:         ptr.Of(spaceID),
			Page:            &vo.Page{Page: 1, Size: int32(size)},
			NeedTotalNumber: true,
		}
		if key != "" {
			option.Name = ptr.Of(key)
		}
		wfs, _, mErr := GetWorkflowDomainSVC().MGet(ctx, &vo.MGetPolicy{
			MetaQuery: option,
			QType:     workflowModel.FromDraft,
			MetaOnly:  true,
		})
		if mErr != nil {
			return nil, mErr
		}
		excludeID := strings.TrimSpace(req.ExcludeWorkflowID)
		wfList := make([]*workflowModel2.Workflow, 0, len(wfs))
		for _, wf := range wfs {
			if wf == nil || wf.Meta == nil {
				continue
			}
			wfIDStr := strconv.FormatInt(wf.ID, 10)
			if excludeID != "" && excludeID == wfIDStr {
				continue
			}
			// When key is non-empty also filter loosely in memory in case Name filter is exact in repo.
			if key != "" && !strings.Contains(strings.ToLower(wf.Name), lowKey) {
				continue
			}
			wfw := &workflowModel2.Workflow{
				WorkflowID: wfIDStr,
				Name:       wf.Name,
				Desc:       wf.Desc,
				URL:        wf.IconURL,
				IconURI:    wf.IconURI,
				Status:     workflowModel2.WorkFlowDevStatus_HadSubmit,
				SpaceID:    ptr.Of(strconv.FormatInt(wf.SpaceID, 10)),
				Creator:    &workflowModel2.Creator{ID: strconv.FormatInt(wf.CreatorID, 10)},
				FlowMode:   wf.Mode,
			}
			if !wf.CreatedAt.IsZero() {
				wfw.CreateTime = wf.CreatedAt.Unix()
			}
			if wf.UpdatedAt != nil {
				wfw.UpdateTime = wf.UpdatedAt.Unix()
			} else {
				wfw.UpdateTime = wfw.CreateTime
			}
			wfList = append(wfList, wfw)
		}
		wfData := &workflowModel2.NodePanelWorkflowData{
			WorkflowList:     wfList,
			NextPageOrCursor: "1",
			HasMore:          false,
		}
		switch st {
		case workflowModel2.NodePanelSearchType_ProjectWorkflow:
			data.ProjectWorkflow = wfData
		default:
			data.ResourceWorkflow = wfData
		}
		if len(wfList) > 0 {
			data.Workflows = wfList
			for _, wfw := range wfList {
				flatList = append(flatList, &workflowModel2.NodePanelSearchItem{
					Kind:    "workflow",
					ID:      wfw.WorkflowID,
					Type:    1001,
					Name:    wfw.Name,
					Desc:    wfw.Desc,
					IconURL: wfw.URL,
				})
			}
		}
	}

	if wantPlugin {
		pluginList := w.searchNodePanelPlugins(ctx, spaceID, key, size)
		for _, pl := range pluginList {
			if pl == nil {
				continue
			}
			if len(pl.ToolList) > 0 {
				for _, tl := range pl.ToolList {
					if tl == nil {
						continue
					}
					flatList = append(flatList, &workflowModel2.NodePanelSearchItem{
						Kind:    "plugin",
						ID:      tl.APIID,
						Type:    3,
						Name:    tl.APIName,
						Desc:    tl.APIDesc,
						IconURL: pl.Icon,
					})
				}
			} else {
				flatList = append(flatList, &workflowModel2.NodePanelSearchItem{
					Kind:    "plugin",
					ID:      pl.PluginID,
					Type:    3,
					Name:    pl.Name,
					Desc:    pl.Desc,
					IconURL: pl.Icon,
				})
			}
		}
		switch st {
		case workflowModel2.NodePanelSearchType_StorePlugin:
			data.StorePlugin = &workflowModel2.NodePanelPluginData{PluginList: pluginList, NextPageOrCursor: "1", HasMore: false}
		case workflowModel2.NodePanelSearchType_ProjectPlugin:
			data.ProjectPlugin = &workflowModel2.NodePanelPluginData{PluginList: pluginList, NextPageOrCursor: "1", HasMore: false}
		case workflowModel2.NodePanelSearchType_FavoritePlugin:
			data.FavoritePlugin = &workflowModel2.NodePanelPluginData{PluginList: pluginList, NextPageOrCursor: "1", HasMore: false}
		default:
			data.ResourcePlugin = &workflowModel2.NodePanelPluginData{PluginList: pluginList, NextPageOrCursor: "1", HasMore: false}
		}
	}

	if key != "" {
		nodeTemplates, _, _ := GetWorkflowDomainSVC().ListNodeMeta(ctx, nil)
		matchedNodes := make([]*workflowModel2.NodeTemplate, 0)
		for _, list := range nodeTemplates {
			for _, nm := range list {
				if nm == nil || nm.ID == 1000 || nm.Disabled {
					continue
				}
				if !strings.Contains(strings.ToLower(nm.Name), lowKey) &&
					!strings.Contains(strings.ToLower(nm.EnUSName), lowKey) &&
					!strings.Contains(strings.ToLower(nm.Desc), lowKey) &&
					!strings.Contains(strings.ToLower(nm.DisplayKey), lowKey) {
					continue
				}
				nodeID := strconv.FormatInt(nm.ID, 10)
				nodeIconURLCacheMu.Lock()
				iconURL := nodeIconURLCache[string(wfentity.IDStrToNodeType(nodeID))]
				nodeIconURLCacheMu.Unlock()
				if iconURL == "" {
					if nm.ID == 31 {
						iconURL = "/api/default_icon/workflow_icon/icon-text.jpg"
					} else if strings.HasPrefix(nm.IconURI, "default_icon/") {
						iconURL = "/api/" + nm.IconURI
					} else if strings.HasPrefix(nm.IconURI, "http") || strings.HasPrefix(nm.IconURI, "/") || strings.HasPrefix(nm.IconURI, "data:") {
						iconURL = nm.IconURI
					}
				}
				matchedNodes = append(matchedNodes, &workflowModel2.NodeTemplate{
					ID:       nodeID,
					Type:     workflowModel2.NodeTemplateType(nm.ID),
					Name:     nm.Name,
					Desc:     nm.Desc,
					IconURL:  iconURL,
					NodeType: nodeID,
					Color:    nm.Color,
				})
				flatList = append(flatList, &workflowModel2.NodePanelSearchItem{
					Kind:    "node",
					ID:      nodeID,
					Type:    nm.ID,
					Name:    nm.Name,
					Desc:    nm.Desc,
					IconURL: iconURL,
				})
			}
		}
		if len(matchedNodes) > 0 {
			data.NodeList = matchedNodes
		}
	}

	if wantAll && key != "" {

		// Skills matching by name/slug/description in current space.
		if skillsvc.SkillApplicationSVC != nil && skillsvc.SkillApplicationSVC.DomainSVC != nil {
			skills, _, sErr := skillsvc.SkillApplicationSVC.DomainSVC.ListSkills(ctx, skillrepo.ListSkillsFilter{
				SpaceID:  spaceID,
				Keyword:  key,
				Page:     1,
				PageSize: size,
			})
			if sErr == nil && len(skills) > 0 {
				skillList := make([]*workflowModel2.NodePanelSkill, 0, len(skills))
				for _, sk := range skills {
					if sk == nil {
						continue
					}
					if !strings.Contains(strings.ToLower(sk.Name), lowKey) &&
						!strings.Contains(strings.ToLower(sk.Slug), lowKey) &&
						!strings.Contains(strings.ToLower(sk.Description), lowKey) {
						continue
					}
					skillList = append(skillList, &workflowModel2.NodePanelSkill{
						ID:      strconv.FormatInt(sk.ID, 10),
						Name:    sk.Name,
						Slug:    sk.Slug,
						Desc:    sk.Description,
						IconURL: sk.IconURI,
					})
				}
				if len(skillList) > 0 {
					data.SkillList = skillList
				}
			}
		}
	}

	if len(flatList) > 0 {
		data.List = flatList
	}

	return &workflowModel2.NodePanelSearchResponse{
		Data: data,
		Code: 0,
		Msg:  "success",
	}, nil
}

func (w *ApplicationService) searchNodePanelPlugins(ctx context.Context, spaceID int64, key string, size int) []*workflowModel2.NodePanelPlugin {
	pluginList := make([]*workflowModel2.NodePanelPlugin, 0)
	svc := crossmcp.DefaultSVC()
	if svc == nil {
		return pluginList
	}
	lowKey := strings.ToLower(key)

	servers, err := svc.ListServers(ctx, spaceID, "", true)
	if err != nil {
		servers = nil
	}
	// Also include public/global (space 0) MCP servers that are enabled.
	if globalServers, gErr := svc.ListServers(ctx, 0, "", true); gErr == nil && len(globalServers) > 0 {
		seen := make(map[int64]bool, len(servers))
		for _, sv := range servers {
			if sv != nil {
				seen[sv.ID] = true
			}
		}
		for _, sv := range globalServers {
			if sv != nil && !seen[sv.ID] {
				servers = append(servers, sv)
			}
		}
	}
	if len(servers) == 0 {
		return pluginList
	}

	serverByID := make(map[int64]*mcpentity.Server, len(servers))
	serverIDs := make([]int64, 0, len(servers))
	for _, sv := range servers {
		if sv == nil {
			continue
		}
		if _, ok := serverByID[sv.ID]; !ok {
			serverByID[sv.ID] = sv
			serverIDs = append(serverIDs, sv.ID)
		}
	}
	tools, tErr := svc.ListToolsByServerIDs(ctx, serverIDs, true)
	if tErr != nil {
		tools = nil
	}

	matchedByServer := make(map[int64][]*mcpentity.Tool)
	for _, t := range tools {
		if t == nil || serverByID[t.ServerID] == nil {
			continue
		}
		sv := serverByID[t.ServerID]
		if key != "" {
			serverMatch := strings.Contains(strings.ToLower(sv.Name), lowKey) || strings.Contains(strings.ToLower(sv.Description), lowKey)
			toolMatch := strings.Contains(strings.ToLower(t.Name), lowKey) || strings.Contains(strings.ToLower(t.Description), lowKey)
			if !serverMatch && !toolMatch {
				continue
			}
		}
		matchedByServer[t.ServerID] = append(matchedByServer[t.ServerID], t)
	}

	for _, sv := range servers {
		if sv == nil {
			continue
		}
		ts := matchedByServer[sv.ID]
		if len(ts) == 0 {
			continue
		}
		toolAPIs := make([]*workflowModel2.NodePanelPluginAPI, 0, len(ts))
		for i, t := range ts {
			if i >= size {
				break
			}
			toolAPIs = append(toolAPIs, &workflowModel2.NodePanelPluginAPI{
				APIID:   strconv.FormatInt(t.ID, 10),
				APIName: t.Name,
				APIDesc: t.Description,
			})
		}
		icon := sv.IconURI
		if icon != "" && !strings.HasPrefix(icon, "http") && !strings.HasPrefix(icon, "/") && !strings.HasPrefix(icon, "data:") {
			icon = ""
		}
		pluginList = append(pluginList, &workflowModel2.NodePanelPlugin{
			PluginID: strconv.FormatInt(sv.ID, 10),
			Name:     sv.Name,
			Desc:     sv.Description,
			Icon:     icon,
			ToolList: toolAPIs,
			Version:  "1.0.0",
		})
		if len(pluginList) >= size {
			break
		}
	}
	return pluginList
}

// GetReleasedWorkflows returns published workflows in the target space.
func (w *ApplicationService) GetReleasedWorkflows(ctx context.Context, req *workflowModel2.GetReleasedWorkflowsRequest) (
	resp *workflowModel2.GetReleasedWorkflowsResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	uID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.GetSpaceID())
	if err != nil {
		return nil, err
	}
	if err = permission.RequireSpaceRole(ctx, spaceID, uID, permission.ActionRead); err != nil {
		return nil, err
	}

	page := int(req.GetPage())
	if page <= 0 {
		page = 1
	}
	size := int(req.GetSize())
	if size <= 0 || size > 100 {
		size = 50
	}

	option := vo.MetaQuery{
		SpaceID:         ptr.Of(spaceID),
		Page:            &vo.Page{Page: int32(page), Size: int32(size)},
		PublishStatus:   ptr.Of(vo.HasPublished),
		NeedTotalNumber: true,
	}
	if name := strings.TrimSpace(req.GetName()); name != "" {
		option.Name = ptr.Of(name)
	}
	if len(req.WorkflowIds) > 0 {
		ids := make([]int64, 0, len(req.WorkflowIds))
		for _, idStr := range req.WorkflowIds {
			if v, pErr := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64); pErr == nil && v > 0 {
				ids = append(ids, v)
			}
		}
		if len(ids) > 0 {
			option.IDs = ids
		}
	}
	if req.FlowMode != nil && *req.FlowMode != workflowModel2.WorkflowMode_All {
		option.Mode = req.FlowMode
	}

	wfs, total, mErr := GetWorkflowDomainSVC().MGet(ctx, &vo.MGetPolicy{
		MetaQuery: option,
		QType:     workflowModel.FromDraft,
		MetaOnly:  true,
	})
	if mErr != nil {
		return nil, mErr
	}
	if len(wfs) == 0 {
		// Fallback without PublishStatus filter and filter in Go.
		option.PublishStatus = nil
		fallbackWfs, fbTotal, fbErr := GetWorkflowDomainSVC().MGet(ctx, &vo.MGetPolicy{
			MetaQuery: option,
			QType:     workflowModel.FromDraft,
			MetaOnly:  true,
		})
		if fbErr == nil {
			for _, wf := range fallbackWfs {
				if wf != nil && wf.Meta != nil && (wf.HasPublished || (wf.LatestPublishedVersion != nil && *wf.LatestPublishedVersion != "")) {
					wfs = append(wfs, wf)
				}
			}
			if len(wfs) > 0 {
				total = int64(len(wfs))
			} else if fbTotal > 0 {
				total = 0
			}
		}
	}

	list := make([]*workflowModel2.ReleasedWorkflow, 0, len(wfs))
	for _, wf := range wfs {
		if wf == nil || wf.Meta == nil {
			continue
		}
		ver := ""
		if wf.LatestPublishedVersion != nil {
			ver = *wf.LatestPublishedVersion
		} else if wf.VersionMeta != nil {
			ver = wf.VersionMeta.Version
		}
		icon := wf.IconURL
		if icon == "" {
			icon = wf.IconURI
		}
		rw := &workflowModel2.ReleasedWorkflow{
			PluginID:          "",
			WorkflowID:        strconv.FormatInt(wf.ID, 10),
			SpaceID:           strconv.FormatInt(wf.SpaceID, 10),
			Name:              wf.Name,
			Desc:              wf.Desc,
			Icon:              icon,
			Type:              int32(wf.ContentType),
			Version:           ver,
			FlowVersion:       ver,
			LatestFlowVersion: ver,
			FlowMode:          wf.Mode,
			Creator:           &workflowModel2.Creator{ID: strconv.FormatInt(wf.CreatorID, 10)},
			SubWorkflowList:   make([]*workflowModel2.SubWorkflow, 0),
			OutputNodes:       make([]*workflowModel2.NodeInfo, 0),
		}
		if !wf.CreatedAt.IsZero() {
			rw.CreateTime = wf.CreatedAt.Unix()
		}
		if wf.UpdatedAt != nil {
			rw.UpdateTime = wf.UpdatedAt.Unix()
		} else {
			rw.UpdateTime = rw.CreateTime
		}
		list = append(list, rw)
	}
	if total < int64(len(list)) {
		total = int64(len(list))
	}

	return &workflowModel2.GetReleasedWorkflowsResponse{
		Data: &workflowModel2.ReleasedWorkflowData{
			WorkflowList: list,
			Total:        total,
		},
		Code: 0,
		Msg:  "success",
	}, nil
}

// GetDeleteStrategy evaluates whether deleting the workflow is blocked by incoming references.
func (w *ApplicationService) GetDeleteStrategy(ctx context.Context, req *workflowModel2.GetDeleteStrategyRequest) (
	resp *workflowModel2.GetDeleteStrategyResponse, err error,
) {
	defer func() {
		if panicErr := recover(); panicErr != nil {
			err = safego.NewPanicErr(panicErr, debug.Stack())
		}
		if err != nil {
			err = vo.WrapIfNeeded(errno.ErrWorkflowOperationFail, err, errorx.KV("cause", vo.UnwrapRootErr(err).Error()))
		}
	}()

	uID := ctxutil.MustGetUIDFromCtx(ctx)
	spaceID, err := parseRequiredID("space_id", req.GetSpaceID())
	if err != nil {
		return nil, err
	}
	wfID, err := parseRequiredID("workflow_id", req.GetWorkflowID())
	if err != nil {
		return nil, err
	}
	if err = requireWorkflowAccess(ctx, uID, spaceID, wfID, permission.ActionWrite); err != nil {
		return nil, err
	}

	refs, rErr := GetWorkflowDomainSVC().GetWorkflowReference(ctx, wfID)
	if rErr != nil {
		return nil, rErr
	}
	refDescriptions := make([]string, 0)
	for refID, m := range refs {
		if refID == wfID || m == nil {
			continue
		}
		if m.DeletedAt != nil {
			continue
		}
		if m.Name != "" {
			refDescriptions = append(refDescriptions, fmt.Sprintf("%s(%d)", m.Name, refID))
		} else {
			refDescriptions = append(refDescriptions, strconv.FormatInt(refID, 10))
		}
	}
	if len(refDescriptions) > 0 {
		return nil, &WebBusinessError{
			Code: WorkflowDeleteRefusedCode,
			Msg:  fmt.Sprintf("工作流 %d 已被其他工作流引用（引用方: %s），不允许直接删除，请先解除引用", wfID, strings.Join(refDescriptions, ", ")),
			Data: int(workflowModel2.DeleteType_UnListProduct),
		}
	}

	return &workflowModel2.GetDeleteStrategyResponse{
		Data: workflowModel2.DeleteType_CanDelete,
		Code: 0,
		Msg:  "success",
	}, nil
}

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
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/bytedance/sonic"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/knowledgeref"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

// lockKnowledgeRefs 解析画布全部 KB 引用 -> 校验空间/启停/版本选择器 -> 每 KB 解析唯一锁定 Release -> 改写 JSON 中的 selector。
// 事务外只读计算；返回改写后的完整画布 JSON（保留所有 vo 未建模的前端字段）与去重后的依赖列表（WorkflowID/Version 由 CreateVersion 填）。
func (i *impl) lockKnowledgeRefs(ctx context.Context, spaceID int64, draftCanvasJSON string) (string, []*entity.KnowledgeVersionDependency, error) {
	if spaceID <= 0 {
		return "", nil, errorx.New(errno.ErrKnowledgePermissionCode, errorx.KV("msg", "publish space_id invalid"))
	}
	var canvas vo.Canvas
	if err := sonic.UnmarshalString(draftCanvasJSON, &canvas); err != nil {
		return "", nil, vo.WrapError(errno.ErrSerializationDeserializationFail, err)
	}
	nodeRefs, err := knowledgeref.ExtractCanvasRefs(&canvas)
	if err != nil {
		return "", nil, err
	}
	if len(nodeRefs) == 0 {
		return draftCanvasJSON, []*entity.KnowledgeVersionDependency{}, nil
	}

	// KB ID -> selector 集合 -> 引用它的节点 ID（去重，用于冲突时报错定位）
	kbSelectors := map[int64]map[string][]string{}
	nodeIDs := make([]string, 0, len(nodeRefs))
	for nid := range nodeRefs {
		nodeIDs = append(nodeIDs, nid)
	}
	sort.Strings(nodeIDs)
	for _, nid := range nodeIDs {
		for _, ref := range nodeRefs[nid] {
			m := kbSelectors[ref.ID]
			if m == nil {
				m = map[string][]string{}
				kbSelectors[ref.ID] = m
			}
			already := false
			for _, seenNode := range m[ref.Version] {
				if seenNode == nid {
					already = true
					break
				}
			}
			if !already {
				m[ref.Version] = append(m[ref.Version], nid)
			}
		}
	}

	kbIDs := make([]int64, 0, len(kbSelectors))
	for kbID := range kbSelectors {
		kbIDs = append(kbIDs, kbID)
	}
	sort.Slice(kbIDs, func(a, b int) bool { return kbIDs[a] < kbIDs[b] })

	lockedVersions := map[int64]string{}
	deps := make([]*entity.KnowledgeVersionDependency, 0, len(kbIDs))
	for _, kbID := range kbIDs {
		selMap := kbSelectors[kbID]
		nonLatest := map[string][]string{}
		hasExternalSelector := false
		for sel, nids := range selMap {
			if sel == "external" {
				hasExternalSelector = true
				continue
			}
			if sel != "latest" {
				nonLatest[sel] = nids
			}
		}
		if sels, hasDraft := nonLatest["draft"]; hasDraft {
			return "", nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg",
				fmt.Sprintf("node %v selected draft knowledge %d; draft cannot be published, use latest or vX.Y.Z", sels, kbID)))
		}
		concreteVersions := make([]string, 0, len(nonLatest))
		for sel := range nonLatest {
			concreteVersions = append(concreteVersions, sel)
		}
		sort.Strings(concreteVersions)
		if len(concreteVersions) > 1 {
			return "", nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d is referenced with conflicting versions %s in the same workflow; align them before publishing", kbID, concreteVersions)))
		}
		concrete := ""
		if len(concreteVersions) == 1 {
			concrete = concreteVersions[0] // 含 "latest" + 一个具体版本时，latest 显式让位给具体版本
		}

		lk, err := i.repo.QueryKnowledgeForLock(ctx, spaceID, kbID, concrete)
		if err != nil {
			return "", nil, errorx.New(errno.ErrKnowledgeDBCode, errorx.KV("msg", err.Error()))
		}
		if lk == nil || !lk.KBFound || lk.KBSpaceID != spaceID {
			return "", nil, errorx.New(errno.ErrKnowledgeNotExistCode, errorx.KV("msg", fmt.Sprintf("knowledge %d not found", kbID)))
		}
		if lk.KBStatus != 1 {
			return "", nil, errorx.New(errno.ErrKnowledgeDisabledCode)
		}
		if lk.KBSourceType == 1 {
			lockedVersions[kbID] = "external"
			deps = append(deps, &entity.KnowledgeVersionDependency{
				ResourceType:    1,
				ResourceID:      kbID,
				ResourceVersion: "external",
				ReleaseID:       0,
				ManifestHash:    "",
			})
			continue
		}
		if hasExternalSelector {
			return "", nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d is a built-in knowledge base and cannot use selector \"external\"", kbID)))
		}
		selDesc := "latest"
		if concrete != "" {
			selDesc = concrete
		}
		if !lk.ReleaseFound {
			return "", nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d has no active release for selector %q", kbID, selDesc)))
		}
		switch lk.ReleaseStatus {
		case 2:
			// active，放行
		case 3, 4:
			return "", nil, errorx.New(errno.ErrKnowledgeReleaseRevokedCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d version %s is revoked or purged", kbID, lk.ReleaseVersion)))
		case 1:
			return "", nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d version %s is still building and not active", kbID, lk.ReleaseVersion)))
		default:
			return "", nil, errorx.New(errno.ErrKnowledgeNotReleasedCode, errorx.KV("msg",
				fmt.Sprintf("knowledge %d version %s status %d is not active", kbID, lk.ReleaseVersion, lk.ReleaseStatus)))
		}

		lockedVersions[kbID] = lk.ReleaseVersion
		deps = append(deps, &entity.KnowledgeVersionDependency{
			ResourceType:    1,
			ResourceID:      kbID,
			ResourceVersion: lk.ReleaseVersion,
			ReleaseID:       lk.ReleaseID,
			ManifestHash:    lk.ManifestHash,
		})
	}

	lockedCanvas, err := rewriteLockedCanvas(draftCanvasJSON, lockedVersions)
	if err != nil {
		return "", nil, err
	}
	return lockedCanvas, deps, nil
}

// rewriteLockedCanvas 在原始 JSON map 上定点改写 version 字段（绝不整体经 vo.Canvas 回写，避免丢失 vo 未建模的前端输入字段）。
func rewriteLockedCanvas(draftCanvasJSON string, lockedVersions map[int64]string) (string, error) {
	var root map[string]any
	if err := sonic.UnmarshalString(draftCanvasJSON, &root); err != nil {
		return "", vo.WrapError(errno.ErrSerializationDeserializationFail, err)
	}
	parseID := func(v any) (int64, error) {
		switch x := v.(type) {
		case string:
			return strconv.ParseInt(x, 10, 64)
		case float64:
			if math.Trunc(x) != x || math.Abs(x) >= 1<<53 {
				return 0, fmt.Errorf("float64 id must be string (precision guard)")
			}
			return int64(x), nil
		default:
			return 0, fmt.Errorf("unsupported id type %T", v)
		}
	}
	var walkNodes func(list []any) error
	walkNodes = func(list []any) error {
		for _, item := range list {
			node, _ := item.(map[string]any)
			if node == nil {
				continue
			}
			data, _ := node["data"].(map[string]any)
			if data != nil {
				if inputs, _ := data["inputs"].(map[string]any); inputs != nil {
					if dp, ok := inputs["datasetParam"].([]any); ok {
						for _, pRaw := range dp {
							p, _ := pRaw.(map[string]any)
							if p == nil || p["name"] != "datasetList" {
								continue
							}
							inp, _ := p["input"].(map[string]any)
							if inp == nil {
								continue
							}
							val, _ := inp["value"].(map[string]any)
							if val == nil {
								continue
							}
							content, ok := val["content"].([]any)
							if !ok {
								continue
							}
							for ci, cRaw := range content {
								switch cv := cRaw.(type) {
								case map[string]any:
									if cv == nil {
										continue
									}
									id, err := parseID(cv["id"])
									if err != nil {
										return errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "invalid datasetList id in canvas"))
									}
									if ver, ok := lockedVersions[id]; ok {
										cv["id"] = strconv.FormatInt(id, 10)
										cv["version"] = ver
									}
								case string:
									id, err := parseID(cv)
									if err != nil {
										return errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "invalid string datasetList id in canvas"))
									}
									ver := lockedVersions[id]
									if ver == "" {
										ver = "latest"
									}
									content[ci] = map[string]any{"id": strconv.FormatInt(id, 10), "version": ver}
								default:
									return errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "unsupported datasetList item type"))
								}
							}
							val["content"] = content
							inp["type"] = "list"
							inp["schema"] = map[string]any{"type": "object"}
						}
					}
					if fc, _ := inputs["fcParam"].(map[string]any); fc != nil {
						if kfc, _ := fc["knowledgeFCParam"].(map[string]any); kfc != nil {
							if kl, ok := kfc["knowledgeList"].([]any); ok {
								for ki, kRaw := range kl {
									switch kv := kRaw.(type) {
									case map[string]any:
										if kv == nil {
											continue
										}
										id, err := parseID(kv["id"])
										if err != nil {
											continue
										}
										if ver, ok := lockedVersions[id]; ok {
											kv["id"] = strconv.FormatInt(id, 10)
											kv["version"] = ver
										}
									case string:
										id, err := parseID(kv)
										if err != nil {
											continue
										}
										ver := lockedVersions[id]
										if ver == "" {
											ver = "latest"
										}
										kl[ki] = map[string]any{"id": strconv.FormatInt(id, 10), "version": ver}
									}
								}
							}
						}
					}
				}
			}
			if blocks, ok := node["blocks"].([]any); ok && len(blocks) > 0 {
				if err := walkNodes(blocks); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if nodes, ok := root["nodes"].([]any); ok {
		if err := walkNodes(nodes); err != nil {
			return "", err
		}
	}
	out, err := sonic.MarshalString(root)
	if err != nil {
		return "", vo.WrapError(errno.ErrSerializationDeserializationFail, err)
	}
	return out, nil
}

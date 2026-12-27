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

// backend/domain/workflow/internal/knowledgeref/dataset_refs.go
package knowledgeref

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/semver"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type DatasetRef struct {
	ID      int64
	IDStr   string
	Version string
}

func invalidSelectorErr(msg string) error {
	return errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", msg))
}

// ParseVersionSelector 规范化并校验 version 字符串："" -> "latest"；合法值 latest/draft/external/vX.Y.Z。
func ParseVersionSelector(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || v == "latest" {
		return "latest", nil
	}
	if v == "draft" || v == "external" {
		return v, nil
	}
	if _, _, _, err := semver.Parse(v); err != nil { // 严格正则 ^vX.Y.Z$，无 v 前缀或前导 0 均拒绝
		return "", invalidSelectorErr(fmt.Sprintf("invalid knowledge version selector %q: must be latest, draft, external or vX.Y.Z", raw))
	}
	return v, nil
}

// parseRefsFromContent 从 datasetList input.value.content 解析引用。
func parseRefsFromContent(content any) ([]DatasetRef, error) {
	if content == nil {
		return nil, nil
	}
	arr, ok := content.([]any)
	if !ok {
		b, err := json.Marshal(content)
		if err != nil {
			return nil, invalidSelectorErr("datasetList content is not a list")
		}
		if err := json.Unmarshal(b, &arr); err != nil {
			return nil, invalidSelectorErr("datasetList content is not a list")
		}
	}
	out := make([]DatasetRef, 0, len(arr))
	seen := map[int64]string{}
	for i, item := range arr {
		var rawID, rawVer string
		switch v := item.(type) {
		case map[string]any:
			switch idv := v["id"].(type) {
			case string:
				rawID = idv
			case float64:
				if math.Trunc(idv) != idv || math.Abs(idv) >= 1<<53 {
					return nil, invalidSelectorErr(fmt.Sprintf("datasetList[%d].id must be string to avoid float64 precision loss", i))
				}
				rawID = strconv.FormatInt(int64(idv), 10)
			default:
				return nil, invalidSelectorErr(fmt.Sprintf("datasetList[%d].id must be string", i))
			}
			if sv, ok := v["version"].(string); ok {
				rawVer = sv
			}
		case string: // 读取兼容纯字符串 ID 数组（version 视为 latest），Publish 时统一重写为对象
			rawID = v
			rawVer = "latest"
		default:
			return nil, invalidSelectorErr(fmt.Sprintf("datasetList[%d] must be an object {id, version}", i))
		}
		id, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
		if err != nil || id <= 0 {
			return nil, invalidSelectorErr(fmt.Sprintf("datasetList[%d] has invalid id %q", i, rawID))
		}
		ver, err := ParseVersionSelector(rawVer)
		if err != nil {
			return nil, err
		}
		if oldVer, dup := seen[id]; dup {
			if oldVer != ver {
				return nil, invalidSelectorErr(fmt.Sprintf("duplicate knowledge id %d with conflicting versions %s and %s", id, oldVer, ver))
			}
			continue
		}
		seen[id] = ver
		out = append(out, DatasetRef{ID: id, IDStr: strconv.FormatInt(id, 10), Version: ver})
	}
	return out, nil
}

// ParseFromRetrieveNode 解析知识库检索节点 datasetParam 中的 datasetList。
// 注意 vo.Inputs 内嵌的是 *vo.Knowledge 指针，访问 .DatasetParam 前必须先判 Knowledge != nil，否则 nil 解引用 panic。
func ParseFromRetrieveNode(n *vo.Node) ([]DatasetRef, error) {
	if n == nil || n.Data == nil || n.Data.Inputs == nil || n.Data.Inputs.Knowledge == nil {
		return nil, invalidSelectorErr("knowledge retrieve node has empty inputs")
	}
	for _, p := range n.Data.Inputs.DatasetParam {
		if p == nil || p.Name != "datasetList" {
			continue
		}
		if p.Input == nil || p.Input.Value == nil {
			return nil, invalidSelectorErr("datasetList param has empty input value")
		}
		return parseRefsFromContent(p.Input.Value.Content)
	}
	return nil, invalidSelectorErr("knowledge retrieve node missing datasetList param")
}

// ParseFromFCParam 解析 LLM 节点 FCParam.knowledgeFCParam.knowledgeList。
func ParseFromFCParam(fc *vo.FCParam) ([]DatasetRef, error) {
	if fc == nil || fc.KnowledgeFCParam == nil {
		return nil, nil
	}
	refs := make([]DatasetRef, 0, len(fc.KnowledgeFCParam.KnowledgeList))
	seen := map[int64]string{}
	for i, kw := range fc.KnowledgeFCParam.KnowledgeList {
		if kw == nil {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSpace(kw.ID), 10, 64)
		if err != nil || id <= 0 {
			return nil, invalidSelectorErr(fmt.Sprintf("knowledgeFCParam.knowledgeList[%d] invalid id %q", i, kw.ID))
		}
		ver, err := ParseVersionSelector(kw.Version)
		if err != nil {
			return nil, err
		}
		if oldVer, dup := seen[id]; dup {
			if oldVer != ver {
				return nil, invalidSelectorErr(fmt.Sprintf("knowledgeList duplicate id %d with conflicting versions %s and %s", id, oldVer, ver))
			}
			continue
		}
		seen[id] = ver
		refs = append(refs, DatasetRef{ID: id, IDStr: strconv.FormatInt(id, 10), Version: ver})
	}
	return refs, nil
}

// ParseFromLLMNode 解析 LLM 节点 inputs.fcParam（匿名嵌入 *vo.LLM，需先判 Inputs.LLM != nil）。
func ParseFromLLMNode(n *vo.Node) ([]DatasetRef, error) {
	if n == nil || n.Data == nil || n.Data.Inputs == nil || n.Data.Inputs.LLM == nil {
		return nil, nil
	}
	return ParseFromFCParam(n.Data.Inputs.FCParam)
}

// ExtractCanvasRefs 扫描整张画布（递归 n.Blocks 覆盖 Loop/Batch 子画布）的所有知识库引用。
func ExtractCanvasRefs(c *vo.Canvas) (map[string][]DatasetRef, error) {
	out := map[string][]DatasetRef{}
	var walk func(nodes []*vo.Node) error
	walk = func(nodes []*vo.Node) error {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			switch nt := entity.IDStrToNodeType(n.Type); nt {
			case entity.NodeTypeKnowledgeRetriever:
				refs, err := ParseFromRetrieveNode(n)
				if err != nil {
					return fmt.Errorf("node %s: %w", n.ID, err)
				}
				if len(refs) > 0 {
					out[n.ID] = refs
				}
			case entity.NodeTypeLLM:
				refs, err := ParseFromLLMNode(n)
				if err != nil {
					return fmt.Errorf("node %s: %w", n.ID, err)
				}
				if len(refs) > 0 {
					out[n.ID] = refs
				}
			case entity.NodeTypeAgent:
				if n.Data != nil && n.Data.Inputs != nil && n.Data.Inputs.Agent != nil && n.Data.Inputs.AgentParam != nil {
					var refs []DatasetRef
					for _, kb := range n.Data.Inputs.AgentParam.KnowledgeList {
						if kb == nil || strings.TrimSpace(kb.KnowledgeID) == "" {
							continue
						}
						kid, err := strconv.ParseInt(strings.TrimSpace(kb.KnowledgeID), 10, 64)
						if err != nil || kid <= 0 {
							return fmt.Errorf("node %s: invalid knowledge_id %q", n.ID, kb.KnowledgeID)
						}
						ver := strings.TrimSpace(kb.Version)
						if ver == "" {
							ver = "latest"
						}
						refs = append(refs, DatasetRef{ID: kid, IDStr: strconv.FormatInt(kid, 10), Version: ver})
					}
					if len(refs) > 0 {
						out[n.ID] = refs
					}
				}
			}
			if len(n.Blocks) > 0 {
				if err := walk(n.Blocks); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(c.Nodes); err != nil {
		return nil, err
	}
	return out, nil
}

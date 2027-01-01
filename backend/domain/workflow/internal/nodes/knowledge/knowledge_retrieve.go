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

package knowledge

import (
	"context"
	"maps"
	"sync/atomic"

	"github.com/spf13/cast"

	einoSchema "github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	knowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/canvas/convert"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/knowledgeref"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/errno"
	"sort"
	"strconv"
	"strings"
)

const outputList = "outputList"

type contextKey string

const chatHistoryKey contextKey = "chatHistory"

type RetrieveConfig struct {
	Targets            []knowledge.RetrieveTarget
	RetrievalStrategy  *knowledge.RetrievalStrategy
	ChatHistorySetting *vo.ChatHistorySetting
}

func (r *RetrieveConfig) Adapt(_ context.Context, n *vo.Node, _ ...nodes.AdaptOption) (*schema.NodeSchema, error) {
	if n == nil || n.Data == nil || n.Data.Meta == nil || n.Data.Inputs == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge node data/meta/inputs is missing"))
	}
	ns := &schema.NodeSchema{
		Key:     vo.NodeKey(n.ID),
		Type:    entity.NodeTypeKnowledgeRetriever,
		Name:    n.Data.Meta.Title,
		Configs: r,
	}
	refs, err := knowledgeref.ParseFromRetrieveNode(n)
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "datasetList is required"))
	}
	r.Targets = make([]knowledge.RetrieveTarget, 0, len(refs))
	for _, ref := range refs {
		r.Targets = append(r.Targets, knowledge.RetrieveTarget{KnowledgeID: ref.ID, Version: ref.Version})
	}
	inputs := n.Data.Inputs
	if inputs.ChatHistorySetting != nil {
		r.ChatHistorySetting = inputs.ChatHistorySetting
	}
	retrievalStrategy := &knowledge.RetrievalStrategy{}
	var getDesignatedParamContent = func(name string) (any, bool) {
		for _, param := range inputs.DatasetParam {
			if param != nil && param.Name == name && param.Input != nil && param.Input.Value != nil {
				return param.Input.Value.Content, true
			}
		}
		return nil, false
	}
	if content, ok := getDesignatedParamContent("topK"); ok {
		topK, err := cast.ToInt64E(content)
		if err != nil {
			return nil, err
		}
		retrievalStrategy.TopK = &topK
	}
	if content, ok := getDesignatedParamContent("useRerank"); ok {
		useRerank, err := cast.ToBoolE(content)
		if err != nil {
			return nil, err
		}
		retrievalStrategy.EnableRerank = useRerank
	}
	if content, ok := getDesignatedParamContent("useRewrite"); ok {
		useRewrite, err := cast.ToBoolE(content)
		if err != nil {
			return nil, err
		}
		retrievalStrategy.EnableQueryRewrite = useRewrite
	}
	if content, ok := getDesignatedParamContent("useNl2sql"); ok {
		useNl2sql, err := cast.ToBoolE(content)
		if err != nil {
			return nil, err
		}
		if useNl2sql {
			return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "use_nl2sql has been removed"))
		}
	}
	if content, ok := getDesignatedParamContent("minScore"); ok {
		minScore, err := cast.ToFloat64E(content)
		if err != nil {
			return nil, err
		}
		retrievalStrategy.MinScore = &minScore
	}
	if content, ok := getDesignatedParamContent("strategy"); ok {
		strategy, err := cast.ToInt64E(content)
		if err != nil {
			return nil, err
		}
		searchType, err := convertRetrievalSearchType(strategy)
		if err != nil {
			return nil, err
		}
		retrievalStrategy.SearchType = searchType
	}
	minScoreVal := float64(0)
	if retrievalStrategy.MinScore != nil {
		minScoreVal = *retrievalStrategy.MinScore
	}
	if minScoreVal != 0 && retrievalStrategy.SearchType != knowledge.SearchTypeSemantic && !retrievalStrategy.EnableRerank {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "min_score can only be non-zero for semantic search or when enable_rerank is true"))
	}
	r.RetrievalStrategy = retrievalStrategy
	if err := convert.SetInputsForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	if err := convert.SetOutputTypesForNodeSchema(n, ns); err != nil {
		return nil, err
	}
	return ns, nil
}

func (r *RetrieveConfig) Build(_ context.Context, ns *schema.NodeSchema, _ ...schema.BuildOption) (any, error) {
	if len(r.Targets) == 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "knowledge targets are required"))
	}
	if r.RetrievalStrategy == nil {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "retrieval strategy is required"))
	}
	nodeKey := ""
	if ns != nil {
		nodeKey = string(ns.Key)
	}
	return &Retrieve{
		nodeKey:            nodeKey,
		targets:            r.Targets,
		retrievalStrategy:  r.RetrievalStrategy,
		ChatHistorySetting: r.ChatHistorySetting,
	}, nil
}

func (c *RetrieveConfig) ChatHistoryEnabled() bool {
	return c.ChatHistorySetting != nil && c.ChatHistorySetting.EnableChatHistory
}

func (c *RetrieveConfig) ChatHistoryRounds() int64 {
	if c.ChatHistorySetting == nil {
		return 0
	}
	return c.ChatHistorySetting.ChatHistoryRound
}

type Retrieve struct {
	nodeKey            string
	targets            []knowledge.RetrieveTarget
	retrievalStrategy  *knowledge.RetrievalStrategy
	ChatHistorySetting *vo.ChatHistorySetting
}

type knowledgeTrace struct {
	Query    string           `json:"query"`
	Mode     string           `json:"mode"`    // "release" / "draft" / "mixed"
	Targets  []string         `json:"targets"` // 请求版本选择器，如 ["1000001:v1.0.2"]
	Resolved []map[string]any `json:"resolved"`
	SliceIDs []int64          `json:"slice_ids"`
	HitCount int              `json:"hit_count"`
}

func (kr *Retrieve) Invoke(ctx context.Context, input map[string]any) (map[string]any, error) {
	query, ok := input["Query"].(string)
	if !ok || strings.TrimSpace(query) == "" {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "Query input is required and must be non-empty string"))
	}
	query = strings.TrimSpace(query)
	execCtx := execute.GetExeCtx(ctx)
	if execCtx == nil || execCtx.ExeCfg.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrKnowledgeInvalidParamCode, errorx.KV("msg", "execute context or space_id is missing for knowledge retrieval"))
	}

	isDraftRun := execCtx.ExeCfg.From == workflowModel.FromDraft
	var draftTargets, relTargets []knowledge.RetrieveTarget
	traceTargets := make([]string, 0, len(kr.targets))
	for _, t := range kr.targets {
		traceTargets = append(traceTargets, strconv.FormatInt(t.KnowledgeID, 10)+":"+t.Version)
		if t.Version == "draft" {
			if !isDraftRun {
				return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "draft version is only allowed in workflow TestRun"))
			}
			draftTargets = append(draftTargets, t)
		} else {
			if !isDraftRun && (t.Version == "" || t.Version == "latest") {
				return nil, errorx.New(errno.ErrKnowledgeInvalidSelectorCode, errorx.KV("msg", "published canvas contains unresolved knowledge selector latest"))
			}
			relTargets = append(relTargets, t)
		}
	}

	var allSlices []*knowledge.RetrieveSlice
	allResolved := make([]map[string]any, 0)
	mode := "release"
	if len(draftTargets) > 0 {
		dResp, dErr := crossknowledge.DefaultSVC().RetrieveDraft(ctx, &knowledge.RetrieveRequest{
			SpaceID: execCtx.ExeCfg.SpaceID, Targets: draftTargets, Query: query,
			Strategy: kr.retrievalStrategy, History: kr.GetChatHistoryOrNil(ctx, kr.ChatHistorySetting),
		})
		if dErr != nil {
			return nil, dErr
		}
		if dResp != nil {
			for _, rs := range dResp.RetrieveSlices {
				if rs != nil && rs.Slice != nil {
					allSlices = append(allSlices, rs)
				}
			}
		}
		mode = "draft"
		for _, rt := range nonNilResolved(dResp) {
			allResolved = append(allResolved, map[string]any{
				"knowledge_id": strconv.FormatInt(rt.KnowledgeID, 10), "version": rt.Version,
				"release_id": "0", "manifest_hash": "", "mode": "draft",
			})
		}
	}
	if len(relTargets) > 0 {
		rResp, rErr := crossknowledge.DefaultSVC().Retrieve(ctx, &knowledge.RetrieveRequest{
			SpaceID: execCtx.ExeCfg.SpaceID, Targets: relTargets, Query: query,
			Strategy: kr.retrievalStrategy, History: kr.GetChatHistoryOrNil(ctx, kr.ChatHistorySetting),
		})
		if rErr != nil {
			return nil, rErr
		}
		if rResp != nil {
			for _, rs := range rResp.RetrieveSlices {
				if rs != nil && rs.Slice != nil {
					allSlices = append(allSlices, rs)
				}
			}
		}
		if len(draftTargets) > 0 {
			mode = "mixed"
		}
		for _, rt := range nonNilResolved(rResp) {
			allResolved = append(allResolved, map[string]any{
				"knowledge_id": strconv.FormatInt(rt.KnowledgeID, 10), "version": rt.Version,
				"release_id": strconv.FormatInt(rt.ReleaseID, 10), "manifest_hash": rt.ManifestHash, "mode": "release",
			})
		}
	}

	// 跨 draft/release 分组合并后统一排序并截断到 TopK，防止总返回条数随分组数翻倍
	if kr.retrievalStrategy != nil && kr.retrievalStrategy.TopK != nil {
		sort.SliceStable(allSlices, func(i, j int) bool {
			if allSlices[i].Score != allSlices[j].Score {
				return allSlices[i].Score > allSlices[j].Score
			}
			return allSlices[i].Slice.ID < allSlices[j].Slice.ID
		})
		if int64(len(allSlices)) > *kr.retrievalStrategy.TopK {
			allSlices = allSlices[:int(*kr.retrievalStrategy.TopK)]
		}
	}

	sliceIDs := make([]int64, 0, len(allSlices))
	outList := make([]any, 0, len(allSlices))
	for _, m := range allSlices {
		sliceIDs = append(sliceIDs, m.Slice.ID)
		outList = append(outList, map[string]any{
			"documentId": m.Slice.DocumentID,
			"output":     m.Content, // 第6.1节：统一读 RetrieveSlice.Content
		})
	}
	ctxcache.Store(ctx, knowledgeTraceKey(kr.nodeKey), knowledgeTrace{
		Query: query, Mode: mode, Targets: traceTargets, Resolved: allResolved,
		SliceIDs: sliceIDs, HitCount: len(allSlices),
	})
	return map[string]any{outputList: outList}, nil
}

func nonNilResolved(resp *knowledge.RetrieveResponse) []knowledge.ResolvedTarget {
	if resp == nil {
		return nil
	}
	return resp.Resolved
}

func knowledgeTraceKey(nodeKey string) string { return "knowledge_trace:" + nodeKey }

func isConversationHistoryCleared(exeCtx *execute.Context) bool {
	return exeCtx != nil && exeCtx.ExeCfg.SectionID != nil &&
		len(exeCtx.ExeCfg.ConversationHistory) > 0 &&
		exeCtx.ExeCfg.ConversationHistory[0] != nil &&
		exeCtx.ExeCfg.ConversationHistory[0].SectionID != atomic.LoadInt64(exeCtx.ExeCfg.SectionID)
}

func (kr *Retrieve) GetChatHistoryOrNil(ctx context.Context, ChatHistorySetting *vo.ChatHistorySetting) []*einoSchema.Message {
	if ChatHistorySetting == nil || !ChatHistorySetting.EnableChatHistory {
		return nil
	}

	exeCtx := execute.GetExeCtx(ctx)
	if exeCtx == nil {
		logs.CtxWarnf(ctx, "execute context is nil, skipping chat history")
		return nil
	}
	if exeCtx.ExeCfg.WorkflowMode != workflow.WorkflowMode_ChatFlow {
		return nil
	}

	if isConversationHistoryCleared(exeCtx) {
		return nil
	}

	scMessages := exeCtx.ExeCfg.ConversationHistorySchemaMessages
	if len(scMessages) == 0 && len(exeCtx.ExeCfg.ConversationHistory) > 0 {
		var sectionIDVal int64
		if exeCtx.ExeCfg.SectionID != nil {
			sectionIDVal = atomic.LoadInt64(exeCtx.ExeCfg.SectionID)
		}
		for _, m := range exeCtx.ExeCfg.ConversationHistory {
			if m == nil {
				continue
			}
			if sectionIDVal != 0 && m.SectionID != 0 && m.SectionID != sectionIDVal {
				continue
			}
			content, err := nodes.ConvertMessageToString(ctx, m)
			if err != nil {
				continue
			}
			scMessages = append(scMessages, &einoSchema.Message{Role: m.Role, Content: content})
		}
	}
	maxRounds := ChatHistorySetting.ChatHistoryRound
	if exeCtx.ExeCfg.MaxHistoryRounds != nil && *exeCtx.ExeCfg.MaxHistoryRounds > 0 {
		if maxRounds <= 0 || int64(*exeCtx.ExeCfg.MaxHistoryRounds) < maxRounds {
			maxRounds = int64(*exeCtx.ExeCfg.MaxHistoryRounds)
		}
	}
	if maxRounds > 0 && len(scMessages) > 0 {
		count := 0
		startIdx := 0
		for i := len(scMessages) - 1; i >= 0; i-- {
			if scMessages[i] != nil && scMessages[i].Role == einoSchema.User {
				count++
			}
			if count >= int(maxRounds) {
				startIdx = i
				break
			}
		}
		if startIdx < len(scMessages) {
			scMessages = scMessages[startIdx:]
		}
	}
	if len(scMessages) > 0 {
		out := make([]*einoSchema.Message, 0, len(scMessages))
		for _, m := range scMessages {
			if m == nil {
				continue
			}
			cp := *m
			if m.MultiContent != nil {
				cp.MultiContent = make([]einoSchema.ChatMessagePart, len(m.MultiContent))
				copy(cp.MultiContent, m.MultiContent)
			}
			out = append(out, &cp)
		}
		if len(out) > 0 {
			return out
		}
	}

	historyMessages, ok := ctxcache.Get[[]*einoSchema.Message](ctx, chatHistoryKey)
	if !ok || len(historyMessages) == 0 {
		logs.CtxWarnf(ctx, "conversation history is empty")
		return nil
	}
	return historyMessages
}

func (kr *Retrieve) toCallbackInputBase(ctx context.Context, in map[string]any) (
	*nodes.StructuredCallbackInput, error) {
	if kr.ChatHistorySetting == nil || !kr.ChatHistorySetting.EnableChatHistory {
		return &nodes.StructuredCallbackInput{Input: in}, nil
	}

	var messages []*crossmessage.WfMessage
	var scMessages []*einoSchema.Message
	var sectionID *int64
	execCtx := execute.GetExeCtx(ctx)
	if execCtx != nil {
		messages = execCtx.ExeCfg.ConversationHistory
		scMessages = execCtx.ExeCfg.ConversationHistorySchemaMessages
		sectionID = execCtx.ExeCfg.SectionID
	}

	ret := map[string]any{
		"chatHistory": []any{},
	}
	maps.Copy(ret, in)

	if len(messages) == 0 {
		return &nodes.StructuredCallbackInput{Input: ret}, nil
	}

	if sectionID != nil {
		sectionIDVal := atomic.LoadInt64(sectionID)
		if sectionIDVal != 0 && messages[0] != nil && messages[0].SectionID != 0 && messages[0].SectionID != sectionIDVal {
			return &nodes.StructuredCallbackInput{Input: ret}, nil
		}
	}

	maxRounds := int(kr.ChatHistorySetting.ChatHistoryRound)
	if execCtx != nil && execCtx.ExeCfg.MaxHistoryRounds != nil && *execCtx.ExeCfg.MaxHistoryRounds > 0 {
		if maxRounds <= 0 || int(*execCtx.ExeCfg.MaxHistoryRounds) < maxRounds {
			maxRounds = int(*execCtx.ExeCfg.MaxHistoryRounds)
		}
	}

	count := 0
	startIdx := 0
	if maxRounds > 0 {
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == einoSchema.User {
				count++
			}
			if count >= maxRounds {
				startIdx = i
				break
			}
		}
	}

	var historyMessages []any
	for _, msg := range messages[startIdx:] {
		content, err := nodes.ConvertMessageToString(ctx, msg)
		if err != nil {
			logs.CtxWarnf(ctx, "failed to convert message to string: %v", err)
			continue
		}
		historyMessages = append(historyMessages, map[string]any{
			"role":    string(msg.Role),
			"content": content,
		})
	}
	scStartIdx := startIdx
	if scStartIdx > len(scMessages) {
		scStartIdx = len(scMessages)
	}
	ctxcache.Store(ctx, chatHistoryKey, scMessages[scStartIdx:])

	ret["chatHistory"] = historyMessages
	return &nodes.StructuredCallbackInput{Input: ret}, nil
}

func (kr *Retrieve) ToCallbackInput(ctx context.Context, in map[string]any) (*nodes.StructuredCallbackInput, error) {
	out, err := kr.toCallbackInputBase(ctx, in)
	if err != nil || out == nil {
		return out, err
	}
	if trace, ok := ctxcache.Get[knowledgeTrace](ctx, knowledgeTraceKey(kr.nodeKey)); ok {
		if out.Extra == nil {
			out.Extra = map[string]any{}
		}
		out.Extra["knowledge_trace"] = trace
	}
	return out, nil
}

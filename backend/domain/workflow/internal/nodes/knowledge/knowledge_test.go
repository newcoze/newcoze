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

package knowledge

import (
	"context"
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	einoSchema "github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/api/model/workflow"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	"github.com/newcoze/newcoze/backend/crossdomain/knowledge/knowledgemock"
	kmodel "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

func TestKnowledgeAdaptors(t *testing.T) {
	pm, err := convertParsingType("fast")
	require.NoError(t, err)
	assert.Equal(t, kmodel.ParseMode(kmodel.FastParseMode), pm)
	pm, err = convertParsingType("accurate")
	require.NoError(t, err)
	assert.Equal(t, kmodel.ParseMode(kmodel.AccurateParseMode), pm)
	_, err = convertParsingType("bad")
	assert.Error(t, err)

	ct, err := convertChunkType("custom")
	require.NoError(t, err)
	assert.Equal(t, kmodel.ChunkTypeCustom, ct)
	ct, err = convertChunkType("default")
	require.NoError(t, err)
	assert.Equal(t, kmodel.ChunkTypeDefault, ct)
	_, err = convertChunkType("bad")
	assert.Error(t, err)

	for in, want := range map[int64]kmodel.SearchType{
		0:  kmodel.SearchTypeSemantic,
		1:  kmodel.SearchTypeHybrid,
		20: kmodel.SearchTypeFullText,
	} {
		got, err := convertRetrievalSearchType(in)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err = convertRetrievalSearchType(99)
	assert.Error(t, err)
}

func TestKnowledgeRetrieve(t *testing.T) {
	ctx := context.Background()

	rc := &RetrieveConfig{}
	n := &vo.Node{
		ID: "kr1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "Retrieve"},
			Inputs: &vo.Inputs{
				Knowledge: &vo.Knowledge{
					DatasetParam: []*vo.Param{
						{Name: "datasetList", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: []any{"1", "2"}}}},
						{Name: "topK", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: int64(5)}}},
						{Name: "useRerank", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: true}}},
						{Name: "useRewrite", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: true}}},
						{Name: "isPersonalOnly", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: false}}},
						{Name: "useNl2sql", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: true}}},
						{Name: "minScore", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: 0.5}}},
						{Name: "strategy", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: int64(1)}}},
					},
				},
				ChatHistorySetting: &vo.ChatHistorySetting{EnableChatHistory: true, ChatHistoryRound: 2},
			},
		},
	}
	ns, err := rc.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, entity.NodeTypeKnowledgeRetriever, ns.Type)
	assert.True(t, rc.ChatHistoryEnabled())
	assert.Equal(t, int64(2), rc.ChatHistoryRounds())

	_, err = (&RetrieveConfig{}).Build(ctx, ns)
	assert.Error(t, err)
	_, err = (&RetrieveConfig{KnowledgeIDs: []int64{1}}).Build(ctx, ns)
	assert.Error(t, err)

	built, err := rc.Build(ctx, ns)
	require.NoError(t, err)
	kr := built.(*Retrieve)

	mockey.PatchConvey("Retrieve Invoke and ToCallbackInput", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockK := knowledgemock.NewMockKnowledge(ctrl)
		mockey.Mock(crossknowledge.DefaultSVC).Return(mockK).Build()
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			RootCtx: execute.RootCtx{
				ExeCfg: workflowModel.ExecuteConfig{
					WorkflowMode: workflow.WorkflowMode_ChatFlow,
					SectionID:    ptr.Of(int64(10)),
					ConversationHistory: []*crossmessage.WfMessage{
						{Role: einoSchema.User, Text: ptr.Of("q1"), SectionID: 10},
						{Role: einoSchema.Assistant, Text: ptr.Of("a1"), SectionID: 10},
					},
					ConversationHistorySchemaMessages: []*einoSchema.Message{
						einoSchema.UserMessage("q1"),
						einoSchema.AssistantMessage("a1", nil),
					},
				},
			},
		}).Build()

		c := ctxcache.Init(ctx)
		cb, err := kr.ToCallbackInput(c, map[string]any{"Query": "hello"})
		require.NoError(t, err)
		assert.Len(t, cb.Input["chatHistory"], 2)

		mockK.EXPECT().Retrieve(c, gomock.Any()).Return(&kmodel.RetrieveResponse{
			RetrieveSlices: []*kmodel.RetrieveSlice{
				{Slice: &kmodel.Slice{DocumentID: 7, RawContent: []*kmodel.SliceContent{{Type: kmodel.SliceContentTypeText, Text: ptr.Of("snippet")}}}},
			},
		}, nil)
		out, err := kr.Invoke(c, map[string]any{"Query": "hello"})
		require.NoError(t, err)
		assert.Len(t, out[outputList], 1)

		_, err = kr.Invoke(c, map[string]any{})
		assert.Error(t, err)
	})
}

func TestKnowledgeIndexerAndDeleter(t *testing.T) {
	ctx := context.Background()

	mockey.PatchConvey("Indexer Adapt Build Invoke", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockK := knowledgemock.NewMockKnowledge(ctrl)
		mockey.Mock(crossknowledge.DefaultSVC).Return(mockK).Build()
		mockey.Mock(execute.GetExeCtx).Return(&execute.Context{
			RootCtx: execute.RootCtx{
				ExeCfg: workflowModel.ExecuteConfig{
					InputFileFields: map[string]*workflowModel.FileInfo{
						"https://example.com/a.pdf": {FileName: "a.pdf", FileExtension: ".pdf"},
					},
				},
			},
		}).Build()

		ic := &IndexerConfig{}
		n := &vo.Node{
			ID: "ki1",
			Data: &vo.Data{
				Meta: &vo.NodeMetaFE{Title: "Indexer"},
				Inputs: &vo.Inputs{
					Knowledge: func() *vo.Knowledge {
						k := &vo.Knowledge{
							DatasetParam: []*vo.Param{{Name: "datasetList", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: []any{"11"}}}}},
						}
						k.StrategyParam.ParsingStrategy.ParsingType = "fast"
						k.StrategyParam.ChunkStrategy.ChunkType = "default"
						k.StrategyParam.ChunkStrategy.MaxToken = 100
						k.StrategyParam.ChunkStrategy.Overlap = 0.1
						return k
					}(),
				},
			},
		}
		ns, err := ic.Adapt(ctx, n)
		require.NoError(t, err)
		built, err := ic.Build(ctx, ns)
		require.NoError(t, err)
		idx := built.(*Indexer)

		mockK.EXPECT().Store(ctx, gomock.Any()).Return(&kmodel.CreateDocumentResponse{DocumentID: 9, FileName: "a.pdf", FileURL: "https://example.com/a.pdf"}, nil)
		out, err := idx.Invoke(ctx, map[string]any{"knowledge": "https://example.com/a.pdf"})
		require.NoError(t, err)
		assert.Equal(t, int64(9), out["documentId"])

		_, err = idx.Invoke(ctx, map[string]any{"knowledge": "https://example.com/bad.exe"})
		assert.ErrorContains(t, err, "unsupported file type")

		_, err = idx.Invoke(ctx, map[string]any{})
		assert.Error(t, err)
	})

	mockey.PatchConvey("Deleter Adapt Build Invoke", t, func() {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		mockK := knowledgemock.NewMockKnowledge(ctrl)
		mockey.Mock(crossknowledge.DefaultSVC).Return(mockK).Build()

		dc := &DeleterConfig{}
		ns, err := dc.Adapt(ctx, &vo.Node{
			ID: "kd1",
			Data: &vo.Data{
				Meta:   &vo.NodeMetaFE{Title: "Deleter"},
				Inputs: &vo.Inputs{Knowledge: &vo.Knowledge{DatasetParam: []*vo.Param{{Name: "datasetList", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: []any{"22"}}}}}}},
			},
		})
		require.NoError(t, err)
		built, err := dc.Build(ctx, &schema.NodeSchema{Key: ns.Key})
		require.NoError(t, err)
		d := built.(*Deleter)

		mockK.EXPECT().Delete(ctx, &kmodel.DeleteDocumentRequest{DocumentID: 5, KnowledgeID: 22}).Return(&kmodel.DeleteDocumentResponse{IsSuccess: true}, nil)
		out, err := d.Invoke(ctx, map[string]any{"documentID": "5"})
		require.NoError(t, err)
		assert.Equal(t, true, out["isSuccess"])

		_, err = d.Invoke(ctx, map[string]any{"documentID": "not-int"})
		assert.Error(t, err)

		mockK.EXPECT().Delete(ctx, gomock.Any()).Return(nil, errors.New("del err"))
		_, err = d.Invoke(ctx, map[string]any{"documentID": "5"})
		assert.ErrorContains(t, err, "del err")
	})
}

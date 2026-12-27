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
	"path"
	"strconv"
	"strings"

	dataset "github.com/newcoze/newcoze/backend/api/model/data/knowledge"
	"github.com/newcoze/newcoze/backend/application/upload"
	model "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/service"
	"github.com/newcoze/newcoze/backend/infra/document/parser"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/pkg/logs"
)

func convertSlice2Model(s *entity.Slice) *dataset.SliceInfo {
	if s == nil {
		return nil
	}
	contentHash := s.ContentHash
	if contentHash == "" && s.Extra != nil {
		contentHash = s.Extra["content_hash"]
	}
	ready := s.EmbeddingReady || s.SliceStatus == model.SliceStatusFinishStore
	return &dataset.SliceInfo{
		SliceID:        s.ID,
		Content:        convertSliceContent(s),
		Status:         convertSliceStatus2Model(s.SliceStatus),
		HitCount:       s.Hit,
		CharCount:      s.CharCount,
		Sequence:       s.Sequence,
		DocumentID:     s.DocumentID,
		ChunkInfo:      "",
		ContextContent: s.ContextContent,
		ContentHash:    contentHash,
		EmbeddingReady: ready,
	}
}

func convertSliceContent(s *entity.Slice) string {
	if s == nil || len(s.RawContent) == 0 {
		return ""
	}
	return s.GetSliceContent()
}

func convertDocument2Model(e *entity.Document) *dataset.DocumentInfo {
	if e == nil {
		return nil
	}
	var tosURI *string
	if e.URI != "" {
		u := e.URI
		tosURI = &u
	}
	return &dataset.DocumentInfo{
		Name:            e.Name,
		DocumentID:      e.ID,
		TosURI:          tosURI,
		CreateTime:      int32(e.CreatedAtMs / 1000),
		UpdateTime:      int32(e.UpdatedAtMs / 1000),
		CreatorID:       ptr.Of(e.CreatorID),
		SliceCount:      int32(e.SliceCount),
		Type:            string(e.FileExtension),
		Size:            int32(e.Size),
		CharCount:       int32(e.CharCount),
		Status:          convertDocumentStatus2Model(e.Status),
		HitCount:        int32(e.Hits),
		SourceType:      convertDocumentSource2Model(e.Source),
		StatusDescript:  ptr.Of(e.StatusMsg),
		SpaceID:         ptr.Of(e.SpaceID),
		ChunkStrategy:   convertChunkingStrategy2Model(e.ChunkingStrategy),
		PreviewTosURL:   previewTosURL(e),
		DraftRev:        e.DraftRev,
		IndexedDraftRev: e.IndexedDraftRev,
	}
}

func convertDocumentStatus2Model(status entity.DocumentStatus) dataset.DocumentStatus {
	switch status {
	case entity.DocumentStatusEnable:
		return dataset.DocumentStatus_Enable
	case entity.DocumentStatusChunking:
		return dataset.DocumentStatus_Resegment
	case entity.DocumentStatusFailed:
		return dataset.DocumentStatus_Failed
	default:
		return dataset.DocumentStatus_Processing
	}
}

// convertParsingStrategy2Entity 单参数版本：table_extraction 默认 true，FastParsing 只关闭图片提取与 OCR（不关闭表格提取）。
func convertParsingStrategy2Entity(strategy *dataset.ParsingStrategy) *entity.ParsingStrategy {
	if strategy == nil {
		return &entity.ParsingStrategy{
			ExtractTable: true, ExtractImage: false, ImageOCR: false,
			ParsingType: entity.ParsingType_FastParsing, HeaderLine: 0, DataStartLine: 1,
		}
	}
	extractTable := true
	if strategy.TableExtraction != nil {
		extractTable = *strategy.TableExtraction
	}
	res := &entity.ParsingStrategy{
		ExtractImage:  strategy.GetImageExtraction(),
		ExtractTable:  extractTable,
		ImageOCR:      strategy.GetImageOcr(),
		ParsingType:   convertParsingType2Entity(strategy.GetParsingType()),
		HeaderLine:    0,
		DataStartLine: 1,
	}
	if strategy.GetParsingType() == dataset.ParsingType_FastParsing {
		res.ExtractImage = false
		res.ImageOCR = false
	}
	return res
}

func convertParsingStrategy2Model(ps *entity.ParsingStrategy) *dataset.ParsingStrategy {
	if ps == nil {
		return nil
	}
	return &dataset.ParsingStrategy{
		ParsingType:     ptr.Of(convertParsingType2Model(ps.ParsingType)),
		ImageExtraction: ptr.Of(ps.ExtractImage),
		TableExtraction: ptr.Of(ps.ExtractTable),
		ImageOcr:        ptr.Of(ps.ImageOCR),
	}
}

func convertChunkingStrategy2Entity(strategy *dataset.ChunkStrategy) *entity.ChunkingStrategy {
	res := &entity.ChunkingStrategy{
		ChunkType: parser.ChunkTypeDefault,
		ChunkSize: 800,
		Separator: "\n",
		Overlap:   0,
	}
	if strategy == nil {
		return res
	}
	res.ChunkType = convertChunkType2Entity(strategy.ChunkType)
	if strategy.GetMaxTokens() > 0 {
		res.ChunkSize = strategy.GetMaxTokens()
	}
	if strategy.GetSeparator() != "" {
		res.Separator = strategy.GetSeparator()
	}
	res.Overlap = strategy.GetOverlap()
	res.TrimSpace = strategy.GetRemoveExtraSpaces()
	res.TrimURLAndEmail = strategy.GetRemoveUrlsEmails()
	return res
}

func convertChunkingStrategy2Model(cs *entity.ChunkingStrategy) *dataset.ChunkStrategy {
	if cs == nil {
		return &dataset.ChunkStrategy{
			ChunkType: dataset.ChunkType_DefaultChunk, MaxTokens: 800, Separator: "\n",
		}
	}
	return &dataset.ChunkStrategy{
		Separator:         cs.Separator,
		MaxTokens:         cs.ChunkSize,
		RemoveExtraSpaces: cs.TrimSpace,
		RemoveUrlsEmails:  cs.TrimURLAndEmail,
		ChunkType:         convertChunkType2model(cs.ChunkType),
		Overlap:           ptr.Of(cs.Overlap),
		MaxLevel:          ptr.Of(cs.MaxDepth),
		SaveTitle:         ptr.Of(cs.SaveTitle),
	}
}

func batchConvertKnowledgeEntity2Model(ctx context.Context, knowledgeEntity []*model.Knowledge, canEdit bool) (map[int64]*dataset.Dataset, error) {
	knowledgeMap := make(map[int64]*dataset.Dataset, len(knowledgeEntity))
	for _, k := range knowledgeEntity {
		if k == nil {
			continue
		}
		datasetStatus := dataset.DatasetStatus_DatasetReady
		if k.Status == model.KnowledgeStatusDisable {
			datasetStatus = dataset.DatasetStatus_DatasetForbid
		}
		if k.SourceType == model.KnowledgeSourceTypeExternal {
			knowledgeMap[k.ID] = &dataset.Dataset{
				DatasetID:          k.ID,
				Name:               k.Name,
				Status:             datasetStatus,
				UpdateTime:         int32(k.UpdatedAtMs / 1000),
				IconURI:            k.IconURI,
				IconURL:            k.IconURL,
				Description:        k.Description,
				CanEdit:            canEdit,
				CreateTime:         int32(k.CreatedAtMs / 1000),
				CreatorID:          k.CreatorID,
				SpaceID:            k.SpaceID,
				HitCount:           int32(k.SliceHit),
				LatestVersion:      "external",
				LatestReleaseID:    0,
				DraftRev:           0,
				EmbeddingProfileID: 0,
				GateConfig:         k.GateConfig,
				SourceType:         k.SourceType,
			}
			continue
		}
		documentEntity, err := KnowledgeSVC.DomainSVC.ListDocument(ctx, &service.ListDocumentRequest{
			KnowledgeID: k.ID,
			SelectAll:   true,
		})
		if err != nil {
			logs.CtxErrorf(ctx, "list document failed, err: %v", err)
			return nil, err
		}
		var (
			rule                 *entity.ChunkingStrategy
			totalSize            int64
			sliceCount           int32
			processingFileList   []string
			processingFileIDList []string
			fileList             []string
		)
		for i := range documentEntity.Documents {
			doc := documentEntity.Documents[i]
			totalSize += doc.Size
			sliceCount += int32(doc.SliceCount)
			if doc.Status == entity.DocumentStatusChunking || doc.Status == entity.DocumentStatusUploading {
				processingFileList = append(processingFileList, doc.Name)
				processingFileIDList = append(processingFileIDList, strconv.FormatInt(doc.ID, 10))
			}
			if i == 0 {
				rule = doc.ChunkingStrategy
			}
			fileList = append(fileList, doc.Name)
		}
		knowledgeMap[k.ID] = &dataset.Dataset{
			DatasetID:            k.ID,
			Name:                 k.Name,
			FileList:             fileList,
			AllFileSize:          totalSize,
			Status:               datasetStatus,
			ProcessingFileList:   processingFileList,
			UpdateTime:           int32(k.UpdatedAtMs / 1000),
			IconURI:              k.IconURI,
			IconURL:              k.IconURL,
			Description:          k.Description,
			CanEdit:              canEdit,
			CreateTime:           int32(k.CreatedAtMs / 1000),
			CreatorID:            k.CreatorID,
			SpaceID:              k.SpaceID,
			SliceCount:           sliceCount,
			DocCount:             int32(len(documentEntity.Documents)),
			HitCount:             int32(k.SliceHit),
			ChunkStrategy:        convertChunkingStrategy2Model(rule),
			ProcessingFileIDList: processingFileIDList,
			LatestReleaseID:      k.LatestReleaseID,
			DraftRev:             k.DraftRev,
			EmbeddingProfileID:   k.EmbeddingProfileID,
			GateConfig:           k.GateConfig,
			SourceType:           k.SourceType,
		}
	}
	items := make([]*dataset.Dataset, 0, len(knowledgeMap))
	for _, d := range knowledgeMap {
		items = append(items, d)
	}
	fillDatasetLatestReleaseInfo(ctx, items)
	fillDatasetEmbeddingInfo(ctx, items)
	return knowledgeMap, nil
}

func convertCreateDocReviewReq(req *dataset.CreateDocumentReviewRequest) *service.CreateDocumentReviewRequest {
	if req == nil {
		return nil
	}
	resp := &service.CreateDocumentReviewRequest{
		ChunkStrategy:   convertChunkingStrategy2Entity(req.ChunkStrategy),
		ParsingStrategy: convertParsingStrategy2Entity(req.ParsingStrategy),
	}
	resp.KnowledgeID = req.GetDatasetID()
	resp.Reviews = slices.Transform(req.GetReviews(), func(r *dataset.ReviewInput) *service.ReviewInput {
		return &service.ReviewInput{
			DocumentName: r.GetDocumentName(),
			DocumentType: r.GetDocumentType(),
			TosUri:       r.GetTosURI(),
			DocumentID:   ptr.Of(r.GetDocumentID()),
		}
	})
	return resp
}

func getIconURI() string {
	return upload.TextKnowledgeDefaultIcon
}

func convertSliceStatus2Model(status model.SliceStatus) dataset.SliceStatus {
	switch status {
	case model.SliceStatusInit:
		return dataset.SliceStatus_PendingVectoring
	case model.SliceStatusFinishStore:
		return dataset.SliceStatus_FinishVectoring
	case model.SliceStatusFailed:
		return dataset.SliceStatus_Deactive
	default:
		return dataset.SliceStatus_PendingVectoring
	}
}

func convertDocumentSource2Entity(sourceType dataset.DocumentSource) entity.DocumentSource {
	switch sourceType {
	case dataset.DocumentSource_Custom:
		return entity.DocumentSourceCustom
	case dataset.DocumentSource_Document:
		return entity.DocumentSourceLocal
	default:
		return entity.DocumentSourceLocal
	}
}

func convertDocumentSource2Model(sourceType entity.DocumentSource) dataset.DocumentSource {
	switch sourceType {
	case entity.DocumentSourceCustom:
		return dataset.DocumentSource_Custom
	case entity.DocumentSourceLocal:
		return dataset.DocumentSource_Document
	default:
		return dataset.DocumentSource_Document
	}
}

func convertParsingType2Entity(pt dataset.ParsingType) entity.ParsingType {
	switch pt {
	case dataset.ParsingType_AccurateParsing:
		return entity.ParsingType_AccurateParsing
	case dataset.ParsingType_FastParsing:
		return entity.ParsingType_FastParsing
	default:
		return entity.ParsingType_FastParsing
	}
}

func convertParsingType2Model(pt entity.ParsingType) dataset.ParsingType {
	switch pt {
	case entity.ParsingType_AccurateParsing:
		return dataset.ParsingType_AccurateParsing
	case entity.ParsingType_FastParsing:
		return dataset.ParsingType_FastParsing
	default:
		return dataset.ParsingType_FastParsing
	}
}

func GetExtension(uri string) string {
	if uri == "" {
		return ""
	}
	fileExtension := path.Base(uri)
	ext := path.Ext(fileExtension)
	if ext != "" {
		return strings.TrimPrefix(ext, ".")
	}
	return ""
}

func convertDatasetStatus2Entity(status dataset.DatasetStatus) model.KnowledgeStatus {
	switch status {
	case dataset.DatasetStatus_DatasetReady:
		return model.KnowledgeStatusEnable
	case dataset.DatasetStatus_DatasetForbid, dataset.DatasetStatus_DatasetDeleted:
		return model.KnowledgeStatusDisable
	default:
		return model.KnowledgeStatusEnable
	}
}

func convertChunkType2model(chunkType parser.ChunkType) dataset.ChunkType {
	switch chunkType {
	case parser.ChunkTypeCustom:
		return dataset.ChunkType_CustomChunk
	case parser.ChunkTypeDefault:
		return dataset.ChunkType_DefaultChunk
	case parser.ChunkTypeLeveled:
		return dataset.ChunkType_LevelChunk
	default:
		return dataset.ChunkType_CustomChunk
	}
}

func convertChunkType2Entity(chunkType dataset.ChunkType) parser.ChunkType {
	switch chunkType {
	case dataset.ChunkType_CustomChunk:
		return parser.ChunkTypeCustom
	case dataset.ChunkType_DefaultChunk:
		return parser.ChunkTypeDefault
	case dataset.ChunkType_LevelChunk:
		return parser.ChunkTypeLeveled
	default:
		return parser.ChunkTypeDefault
	}
}

func convertReviewStatus2Model(status *entity.ReviewStatus) *dataset.ReviewStatus {
	if status == nil {
		return nil
	}
	switch *status {
	case entity.ReviewStatus_Enable:
		return dataset.ReviewStatusPtr(dataset.ReviewStatus_Enable)
	case entity.ReviewStatus_Processing:
		return dataset.ReviewStatusPtr(dataset.ReviewStatus_Processing)
	case entity.ReviewStatus_Failed:
		return dataset.ReviewStatusPtr(dataset.ReviewStatus_Failed)
	case entity.ReviewStatus_ForceStop:
		return dataset.ReviewStatusPtr(dataset.ReviewStatus_ForceStop)
	default:
		return dataset.ReviewStatusPtr(dataset.ReviewStatus_Processing)
	}
}

func previewTosURL(documentEntity *entity.Document) *string {
	// Legacy binary .doc files cannot be rendered directly in the browser.
	// Return an empty string so the frontend shows the unavailable placeholder.
	if strings.EqualFold(strings.TrimPrefix(string(documentEntity.FileExtension), "."), "doc") {
		return ptr.Of("")
	}
	return &documentEntity.URL
}

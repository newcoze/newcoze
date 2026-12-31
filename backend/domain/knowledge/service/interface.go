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

package service

import (
	"context"

	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	knowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge/model"
	"github.com/newcoze/newcoze/backend/domain/knowledge/entity"
	"github.com/newcoze/newcoze/backend/domain/knowledge/internal/dal/model"
	"github.com/newcoze/newcoze/backend/infra/extknowledge"
	"github.com/newcoze/newcoze/backend/pkg/lang/sets"
)

type Knowledge interface {
	CreateKnowledge(ctx context.Context, request *CreateKnowledgeRequest) (response *CreateKnowledgeResponse, err error)
	UpdateKnowledge(ctx context.Context, request *UpdateKnowledgeRequest) error
	DeleteKnowledge(ctx context.Context, request *DeleteKnowledgeRequest) error
	ListKnowledge(ctx context.Context, request *ListKnowledgeRequest) (response *ListKnowledgeResponse, err error)
	GetKnowledgeByID(ctx context.Context, request *GetKnowledgeByIDRequest) (response *GetKnowledgeByIDResponse, err error)
	MGetKnowledgeByID(ctx context.Context, request *MGetKnowledgeByIDRequest) (response *MGetKnowledgeByIDResponse, err error)

	CreateDocument(ctx context.Context, request *CreateDocumentRequest) (response *CreateDocumentResponse, err error)
	UpdateDocument(ctx context.Context, request *UpdateDocumentRequest) error
	DeleteDocument(ctx context.Context, request *DeleteDocumentRequest) error
	ListDocument(ctx context.Context, request *ListDocumentRequest) (response *ListDocumentResponse, err error)
	MGetDocumentProgress(ctx context.Context, request *MGetDocumentProgressRequest) (response *MGetDocumentProgressResponse, err error)
	ResegmentDocument(ctx context.Context, request *ResegmentDocumentRequest) (response *ResegmentDocumentResponse, err error)

	CreateSlice(ctx context.Context, request *CreateSliceRequest) (response *CreateSliceResponse, err error)
	UpdateSlice(ctx context.Context, request *UpdateSliceRequest) error
	DeleteSlice(ctx context.Context, request *DeleteSliceRequest) error
	DeleteSlices(ctx context.Context, sliceIDs []int64) error
	ListSlice(ctx context.Context, request *ListSliceRequest) (response *ListSliceResponse, err error)
	GetSlice(ctx context.Context, request *GetSliceRequest) (response *GetSliceResponse, err error)
	MGetSlice(ctx context.Context, request *MGetSliceRequest) (response *MGetSliceResponse, err error)
	MGetDocument(ctx context.Context, request *MGetDocumentRequest) (response *MGetDocumentResponse, err error)
	Retrieve(ctx context.Context, request *RetrieveRequest) (response *RetrieveResponse, err error)
	CreateDocumentReview(ctx context.Context, request *CreateDocumentReviewRequest) (response *CreateDocumentReviewResponse, err error)
	MGetDocumentReview(ctx context.Context, request *MGetDocumentReviewRequest) (response *MGetDocumentReviewResponse, err error)
	SaveDocumentReview(ctx context.Context, request *SaveDocumentReviewRequest) error
	RetrieveDraft(ctx context.Context, request *RetrieveRequest) (*RetrieveResponse, error)
	TriggerRelease(ctx context.Context, releaseID int64, explicit bool) error
	CreateRelease(ctx context.Context, request *CreateReleaseDomainRequest) (*CreateReleaseDomainResponse, error)
	RetryRelease(ctx context.Context, knowledgeID, releaseID int64) error
	ForcePassRelease(ctx context.Context, knowledgeID, releaseID int64, forceReason string) error
	CancelRelease(ctx context.Context, knowledgeID, releaseID int64) error
	ListRelease(ctx context.Context, knowledgeID int64, status, page, size int32) ([]*ReleaseView, int64, error)
	GetReleaseDetail(ctx context.Context, knowledgeID, releaseID int64) (*ReleaseView, error)
	RevokeRelease(ctx context.Context, knowledgeID, releaseID int64, reason string) error
	PurgeRelease(ctx context.Context, knowledgeID, releaseID int64, confirmInUse bool) error
	SetLatestRelease(ctx context.Context, knowledgeID, releaseID int64) error
	DiffRelease(ctx context.Context, req *DiffReleaseDomainRequest) (*DiffReleaseDomainResponse, error)
	ListReleaseSlices(ctx context.Context, req *ListReleaseSlicesDomainRequest) ([]*ReleaseSliceView, int64, error)
	ListKnowledgeDependents(ctx context.Context, req *ListDependentsDomainRequest) ([]*DependentView, int64, error)
	AdminListEmbeddingProfiles(ctx context.Context) ([]*EmbeddingProfileAdminView, error)
	AdminCreateEmbeddingProfile(ctx context.Context, req *CreateEmbeddingProfileRequest) (*EmbeddingProfileAdminView, error)
	AdminUpdateEmbeddingProfile(ctx context.Context, req *UpdateEmbeddingProfileRequest) (*EmbeddingProfileAdminView, error)
	AdminSetDefaultEmbeddingProfile(ctx context.Context, profileID int64) error
	AdminDeleteEmbeddingProfile(ctx context.Context, req *DeleteEmbeddingProfileRequest) error
	AdminTestEmbeddingProfile(ctx context.Context, req *TestEmbeddingProfileRequest) (*TestEmbeddingProfileResult, error)
	AdminGetEmbeddingProfileReferences(ctx context.Context, profileID int64) (*EmbeddingProfileReferencesResult, error)
	ListEvalCases(ctx context.Context, knowledgeID int64, page, size int32) ([]*EvalCaseView, int64, error)
	CreateEvalCase(ctx context.Context, req *EvalCaseDomainInput) (int64, error)
	UpdateEvalCase(ctx context.Context, caseID int64, req *UpdateEvalCaseDomainInput) error
	DeleteEvalCase(ctx context.Context, caseID int64) error
	TestExternalKnowledge(ctx context.Context, req *TestExternalKnowledgeRequest) (*TestExternalKnowledgeResponse, error)
}

type TestExternalKnowledgeRequest struct {
	KnowledgeID    int64
	ExternalConfig *extknowledge.ExternalConfig
	ExternalAPIKey string
	Query          string
	TopK           int
	ScoreThreshold *float64
}

type TestExternalKnowledgeResponse struct {
	OK          bool                          `json:"ok"`
	LatencyMs   int64                         `json:"latency_ms"`
	RecordCount int                           `json:"record_count"`
	Records     []extknowledge.RetrieveRecord `json:"records"`
	Error       string                        `json:"error,omitempty"`
}

type CreateKnowledgeRequest struct {
	Name               string
	Description        string
	CreatorID          int64
	SpaceID            int64
	IconUri            string
	AppID              int64
	EmbeddingProfileID int64
	ChunkStrategy      string
	SourceType         int32
	ExternalConfig     *extknowledge.ExternalConfig
	ExternalAPIKey     string
}

type CreateKnowledgeResponse struct {
	KnowledgeID int64
	CreatedAtMs int64
}

type UpdateKnowledgeRequest struct {
	KnowledgeID    int64
	Name           *string
	IconUri        *string
	Description    *string
	Status         *knowledge.KnowledgeStatus
	GateConfig     *string
	ExternalConfig *extknowledge.ExternalConfig
	ExternalAPIKey *string
}

type CreateDocumentRequest struct {
	Documents []*entity.Document
}

type UpdateDocumentRequest struct {
	DocumentID   int64
	DocumentName *string
}

type DeleteDocumentRequest struct {
	DocumentID int64
}

type MGetDocumentProgressRequest struct {
	DocumentIDs []int64
}

type MGetDocumentProgressResponse struct {
	ProgressList []*DocumentProgress
}

type CreateSliceRequest struct {
	DocumentID int64
	CreatorID  int64
	Position   int64
	RawContent []*knowledge.SliceContent
}
type CreateSliceResponse struct {
	SliceID int64
}

type UpdateSliceRequest struct {
	SliceID    int64
	DocumentID int64
	CreatorID  int64
	RawContent []*knowledge.SliceContent
}

type GetSliceRequest struct {
	SliceID int64
}
type GetSliceResponse struct {
	Slice *entity.Slice
}
type DeleteSliceRequest struct {
	SliceID int64
}

type ListKnowledgeRequest = knowledge.ListKnowledgeRequest

type RetrieveResponse = knowledge.RetrieveResponse

type ListKnowledgeResponse = knowledge.ListKnowledgeResponse

type DeleteKnowledgeRequest = knowledge.DeleteKnowledgeRequest

type CreateDocumentResponse struct {
	Documents []*entity.Document
}

type ListDocumentRequest struct {
	KnowledgeID int64
	DocumentIDs []int64
	Keyword     *string
	Limit       *int
	Offset      *int
	Cursor      *string
	SelectAll   bool
}

type ListDocumentResponse struct {
	Documents  []*entity.Document
	Total      int64
	HasMore    bool
	NextCursor *string
}

type DocumentProgress struct {
	ID            int64
	Name          string
	Size          int64
	FileExtension string
	Progress      int
	Status        entity.DocumentStatus
	StatusMsg     string
	RemainingSec  int64
	URL           string
}

type ResegmentDocumentRequest struct {
	DocumentID       int64
	ParsingStrategy  *entity.ParsingStrategy
	ChunkingStrategy *entity.ChunkingStrategy
}
type ResegmentDocumentResponse struct {
	Document *entity.Document
}
type ListSliceRequest struct {
	KnowledgeID *int64
	DocumentID  *int64
	Keyword     *string
	Sequence    int64
	Offset      int64
	Limit       int64
}

type ListSliceResponse struct {
	Slices     []*entity.Slice
	Total      int
	HasMore    bool
	NextCursor *string
}

type RetrieveRequest = knowledge.RetrieveRequest

type RetrieveContext struct {
	Ctx            context.Context
	OriginQuery    string            // Original query
	RewrittenQuery *string           // The rewritten query, if not rewritten, is nil, which will be added during execution
	ChatHistory    []*schema.Message // Nil if there is no dialogue history or no history is required
	KnowledgeIDs   sets.Set[int64]   // The knowledge base ID involved in this search
	// recall strategy
	Strategy *entity.RetrievalStrategy
	// Retrieve the document information involved
	Documents []*model.KnowledgeDocument
	// A chat model for nl2sql and message to query
	ChatModel modelbuilder.BaseChatModel
}

type CreateDocumentReviewRequest struct {
	KnowledgeID     int64
	Reviews         []*ReviewInput
	ChunkStrategy   *entity.ChunkingStrategy
	ParsingStrategy *entity.ParsingStrategy
}

type ReviewInput struct {
	DocumentName string `thrift:"document_name,1" frugal:"1,default,string" json:"document_name"`
	DocumentType string `thrift:"document_type,2" frugal:"2,default,string" json:"document_type"`
	TosUri       string `thrift:"tos_uri,3" frugal:"3,default,string" json:"tos_uri"`
	DocumentID   *int64 `thrift:"document_id,4,optional" frugal:"4,optional,i64" json:"document_id,omitempty"`
}

type SaveDocumentReviewRequest struct {
	KnowledgeID int64
	ReviewID    int64
	DocTreeJson string
}

type CreateDocumentReviewResponse struct {
	Reviews []*entity.Review
}

type MGetDocumentReviewRequest struct {
	KnowledgeID int64
	ReviewIDs   []int64
}

type MGetDocumentReviewResponse struct {
	Reviews []*entity.Review
}

type CopyKnowledgeRequest = knowledge.CopyKnowledgeRequest
type CopyKnowledgeResponse = knowledge.CopyKnowledgeResponse

type MoveKnowledgeToLibraryRequest = knowledge.MoveKnowledgeToLibraryRequest

type GetKnowledgeByIDRequest = knowledge.GetKnowledgeByIDRequest
type GetKnowledgeByIDResponse = knowledge.GetKnowledgeByIDResponse

type ListPhotoSliceRequest struct {
	KnowledgeID int64
	DocumentIDs []int64
	Limit       *int
	Offset      *int
	HasCaption  *bool
}
type ListPhotoSliceResponse struct {
	Slices []*entity.Slice
	Total  int
}

type ExtractPhotoCaptionRequest struct {
	DocumentID int64
}

type ExtractPhotoCaptionResponse struct {
	Caption string
}

type MGetSliceRequest struct {
	SliceIDs []int64
}

type MGetSliceResponse struct {
	Slices []*entity.Slice
}

type MGetDocumentRequest struct {
	DocumentIDs []int64
}

type MGetDocumentResponse struct {
	Documents []*entity.Document
}
type MGetKnowledgeByIDRequest = knowledge.MGetKnowledgeByIDRequest
type MGetKnowledgeByIDResponse = knowledge.MGetKnowledgeByIDResponse

include "knowledge.thrift"
include "document.thrift"
include "common.thrift"
include "slice.thrift"
include "review.thrift"
include "release.thrift"

namespace go data.knowledge

service DatasetService {
    // 知识库 CRUD 与启停
    knowledge.CreateDatasetResponse CreateDataset(1: knowledge.CreateDatasetRequest req) (api.post='/api/knowledge/create', api.category="knowledge", agw.preserve_base="true")
    knowledge.DatasetDetailResponse DatasetDetail(1: knowledge.DatasetDetailRequest req) (api.post='/api/knowledge/detail', api.category="knowledge", agw.preserve_base="true")
    knowledge.ListDatasetResponse ListDataset(1: knowledge.ListDatasetRequest req) (api.post='/api/knowledge/list', api.category="knowledge", agw.preserve_base="true")
    knowledge.DeleteDatasetResponse DeleteDataset(1: knowledge.DeleteDatasetRequest req) (api.post='/api/knowledge/delete', api.category="knowledge", agw.preserve_base="true")
    knowledge.UpdateDatasetResponse UpdateDataset(1: knowledge.UpdateDatasetRequest req) (api.post='/api/knowledge/update', api.category="knowledge", agw.preserve_base="true")
    knowledge.GetIconResponse GetIconForDataset(1: knowledge.GetIconRequest req) (api.post='/api/knowledge/icon/get', api.category="knowledge", agw.preserve_base="true")

    // 文档
    document.CreateDocumentResponse CreateDocument(1: document.CreateDocumentRequest req) (api.post='/api/knowledge/document/create', api.category="knowledge", agw.preserve_base="true")
    document.ListDocumentResponse ListDocument(1: document.ListDocumentRequest req) (api.post='/api/knowledge/document/list', api.category="knowledge", agw.preserve_base="true")
    document.DeleteDocumentResponse DeleteDocument(1: document.DeleteDocumentRequest req) (api.post='/api/knowledge/document/delete', api.category="knowledge", agw.preserve_base="true")
    document.UpdateDocumentResponse UpdateDocument(1: document.UpdateDocumentRequest req) (api.post='/api/knowledge/document/update', api.category="knowledge", agw.preserve_base="true")
    document.GetDocumentProgressResponse GetDocumentProgress(1: document.GetDocumentProgressRequest req) (api.post='/api/knowledge/document/progress/get', api.category="knowledge", agw.preserve_base="true")
    document.ResegmentResponse Resegment(1: document.ResegmentRequest req) (api.post='/api/knowledge/document/resegment', api.category="knowledge", agw.preserve_base="true")

    // 草稿预分片预览
    review.CreateDocumentReviewResponse CreateDocumentReview(1: review.CreateDocumentReviewRequest req) (api.post='/api/knowledge/review/create', api.category="knowledge", agw.preserve_base="true")
    review.MGetDocumentReviewResponse MGetDocumentReview(1: review.MGetDocumentReviewRequest req) (api.post='/api/knowledge/review/mget', api.category="knowledge", agw.preserve_base="true")
    review.SaveDocumentReviewResponse SaveDocumentReview(1: review.SaveDocumentReviewRequest req) (api.post='/api/knowledge/review/save', api.category="knowledge", agw.preserve_base="true")

    // 草稿切片
    slice.DeleteSliceResponse DeleteSlice(1: slice.DeleteSliceRequest req) (api.post='/api/knowledge/slice/delete', api.category="knowledge", agw.preserve_base="true")
    slice.CreateSliceResponse CreateSlice(1: slice.CreateSliceRequest req) (api.post='/api/knowledge/slice/create', api.category="knowledge", agw.preserve_base="true")
    slice.UpdateSliceResponse UpdateSlice(1: slice.UpdateSliceRequest req) (api.post='/api/knowledge/slice/update', api.category="knowledge", agw.preserve_base="true")
    slice.ListSliceResponse ListSlice(1: slice.ListSliceRequest req) (api.post='/api/knowledge/slice/list', api.category="knowledge", agw.preserve_base="true")

    // Release 版本
    release.CreateReleaseResponse CreateRelease(1: release.CreateReleaseRequest req) (api.post='/api/knowledge/release/create', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse RetryRelease(1: release.ReleaseIDRequest req) (api.post='/api/knowledge/release/retry', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse ForcePassRelease(1: release.ForcePassReleaseRequest req) (api.post='/api/knowledge/release/force_pass', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse CancelRelease(1: release.ReleaseIDRequest req) (api.post='/api/knowledge/release/cancel', api.category="knowledge", agw.preserve_base="true")
    release.ListReleaseResponse ListRelease(1: release.ListReleaseRequest req) (api.post='/api/knowledge/release/list', api.category="knowledge", agw.preserve_base="true")
    release.GetReleaseDetailResponse GetReleaseDetail(1: release.ReleaseIDRequest req) (api.post='/api/knowledge/release/detail', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse RevokeRelease(1: release.RevokeReleaseRequest req) (api.post='/api/knowledge/release/revoke', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse PurgeRelease(1: release.PurgeReleaseRequest req) (api.post='/api/knowledge/release/purge', api.category="knowledge", agw.preserve_base="true")
    release.ReleaseBaseResponse SetLatestRelease(1: release.ReleaseIDRequest req) (api.post='/api/knowledge/release/set_latest', api.category="knowledge", agw.preserve_base="true")
    release.DiffReleaseResponse DiffRelease(1: release.DiffReleaseRequest req) (api.post='/api/knowledge/release/diff', api.category="knowledge", agw.preserve_base="true")
    release.ListReleaseSlicesResponse ListReleaseSlices(1: release.ListReleaseSlicesRequest req) (api.post='/api/knowledge/release/slices', api.category="knowledge", agw.preserve_base="true")
    release.ListDependentsResponse ListKnowledgeDependents(1: release.ListDependentsRequest req) (api.post='/api/knowledge/release/dependents', api.category="knowledge", agw.preserve_base="true")
    release.RetrieveTestResponse TestRetrieve(1: release.RetrieveTestRequest req) (api.post='/api/knowledge/retrieve/test', api.category="knowledge", agw.preserve_base="true")

    // Embedding Profile
    release.ListEmbeddingProfilesResponse ListEmbeddingProfiles(1: release.ListEmbeddingProfilesRequest req) (api.post='/api/knowledge/embedding_profile/list', api.category="knowledge", agw.preserve_base="true")
    release.SaveEmbeddingProfileResponse SaveEmbeddingProfile(1: release.SaveEmbeddingProfileRequest req) (api.post='/api/knowledge/embedding_profile/save', api.category="knowledge", agw.preserve_base="true")
    release.SwitchEmbeddingProfileResponse SwitchKnowledgeEmbeddingProfile(1: release.SwitchEmbeddingProfileRequest req) (api.post='/api/knowledge/embedding_profile/switch', api.category="knowledge", agw.preserve_base="true")

    // Golden 评测用例
    release.ListEvalCasesResponse ListEvalCases(1: release.ListEvalCasesRequest req) (api.post='/api/knowledge/eval_case/list', api.category="knowledge", agw.preserve_base="true")
    release.CreateEvalCaseResponse CreateEvalCase(1: release.CreateEvalCaseRequest req) (api.post='/api/knowledge/eval_case/create', api.category="knowledge", agw.preserve_base="true")
    release.UpdateEvalCaseResponse UpdateEvalCase(1: release.UpdateEvalCaseRequest req) (api.post='/api/knowledge/eval_case/update', api.category="knowledge", agw.preserve_base="true")
    release.DeleteEvalCaseResponse DeleteEvalCase(1: release.DeleteEvalCaseRequest req) (api.post='/api/knowledge/eval_case/delete', api.category="knowledge", agw.preserve_base="true")
}

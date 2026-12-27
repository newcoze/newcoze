include "../../base.thrift"
include "common.thrift"

namespace go data.knowledge

// ---------------- Release 版本管理 ----------------
struct CreateReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: optional string version       // vX.Y.Z；不传自动 patch+1
    3: optional bool force_gate      // 默认 false
    4: optional string force_reason  // force_gate=true 时必填，6..500 字
    255: optional base.Base Base
}
struct CreateReleaseResponse {
    1: i64 release_id (agw.js_conv="str", api.js_conv="true")
    2: string version
    3: i32 status                    // 1 building / 2 active / 3 revoked / 4 purged
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct ReleaseIDRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 release_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct ReleaseBaseResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct ForcePassReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 release_id (agw.js_conv="str", api.js_conv="true")
    3: string force_reason
    255: optional base.Base Base
}

struct RevokeReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 release_id (agw.js_conv="str", api.js_conv="true")
    3: optional string reason
    255: optional base.Base Base
}

struct PurgeReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 release_id (agw.js_conv="str", api.js_conv="true")
    3: optional bool confirm_in_use  // 存在工作流引用时必须传 true 确认
    255: optional base.Base Base
}

struct ListReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: optional i32 page
    3: optional i32 size
    4: optional i32 status           // 0/不传=全部，否则按 1/2/3/4 过滤
    255: optional base.Base Base
}

struct GateMetrics {
    1: double hit_rate
    2: double mrr
    3: double recall
}

struct ReleaseGateResult {
    1: string status                 // passed/warn/skipped/failed/forced
    2: string mode
    3: i32 top_k
    4: i32 cases_total
    5: i64 baseline_release_id (agw.js_conv="str", api.js_conv="true")
    6: optional GateMetrics candidate
    7: optional GateMetrics baseline
    8: double hit_drop
    9: double mrr_drop
    10: string force_reason
    11: i64 evaluated_at (agw.js_conv="str", api.js_conv="true")
    12: optional string reason       // skipped 原因
}

struct ReleaseInfo {
    1: i64 release_id (agw.js_conv="str", api.js_conv="true")
    2: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    3: string version
    4: i32 status
    5: i32 stage
    6: string manifest_hash
    7: i32 doc_count
    8: i32 slice_count
    9: i64 source_draft_rev (agw.js_conv="str", api.js_conv="true")
    10: i64 baseline_release_id (agw.js_conv="str", api.js_conv="true")
    11: i64 embedding_profile_id (agw.js_conv="str", api.js_conv="true")
    12: i32 embedding_dim
    13: bool data_copied
    14: bool indexes_ready
    15: optional ReleaseGateResult gate_result
    16: bool force_gate
    17: string force_reason
    18: string last_error
    19: i64 creator_id (agw.js_conv="str", api.js_conv="true")
    20: i64 created_at (agw.js_conv="str", api.js_conv="true")
    21: i64 published_at (agw.js_conv="str", api.js_conv="true")
    22: i64 revoked_at (agw.js_conv="str", api.js_conv="true")
    23: string revoked_reason
    24: i64 purged_at (agw.js_conv="str", api.js_conv="true")
    25: bool is_latest                 // 是否等于 knowledge.latest_release_id
    26: i64 in_use_count (agw.js_conv="str", api.js_conv="true") // 引用此 release 的工作流版本数（list 可填 0，detail 必算）
    27: string embedding_profile_name
    28: bool embedding_profile_deleted
}
struct ListReleaseResponse {
    1: list<ReleaseInfo> releases
    2: i64 total (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct GetReleaseDetailResponse {
    1: ReleaseInfo release
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct DiffReleaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 base_release_id (agw.js_conv="str", api.js_conv="true")    // 0 表示当前 Draft
    3: i64 target_release_id (agw.js_conv="str", api.js_conv="true")  // 0 表示当前 Draft；不能与 base 同时为 0
    4: optional i32 change_type                                       // 0 全部 / 1 新增 / 2 删除 / 3 修改
    5: optional i32 page
    6: optional i32 size
    255: optional base.Base Base
}
struct SliceDiffItem {
    1: i64 slice_id (agw.js_conv="str", api.js_conv="true")
    2: i64 document_id (agw.js_conv="str", api.js_conv="true")
    3: string document_name
    4: i32 change_type               // 1 新增 / 2 删除 / 3 修改
    5: string old_content
    6: string new_content
}
struct DiffSummary {
    1: i32 added_count
    2: i32 modified_count
    3: i32 deleted_count
    4: i32 doc_added_count
    5: i32 doc_deleted_count
}
struct DiffReleaseResponse {
    1: DiffSummary summary
    2: list<SliceDiffItem> changes
    3: i64 total (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct ListReleaseSlicesRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 release_id (agw.js_conv="str", api.js_conv="true")
    3: optional i64 document_id (agw.js_conv="str", api.js_conv="true")
    4: optional string keyword
    5: optional i32 page
    6: optional i32 size
    255: optional base.Base Base
}
struct ReleaseSliceItem {
    1: i64 slice_id (agw.js_conv="str", api.js_conv="true")
    2: i64 document_id (agw.js_conv="str", api.js_conv="true")
    3: string document_name
    4: string content
    5: string context_content
    6: i64 char_count (agw.js_conv="str", api.js_conv="true")
    7: string block_type
}
struct ListReleaseSlicesResponse {
    1: list<ReleaseSliceItem> slices
    2: i64 total (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct ListDependentsRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: optional i64 release_id (agw.js_conv="str", api.js_conv="true") // 不传/0 查整库，传则只查引用该 release 的
    3: optional i32 page
    4: optional i32 size
    255: optional base.Base Base
}
struct DependentItem {
    1: i64 workflow_id (agw.js_conv="str", api.js_conv="true")
    2: string workflow_version       // 工作流自身版本
    3: string workflow_name
    4: string resource_version       // 被锁定的知识库版本 vX.Y.Z
    5: i64 release_id (agw.js_conv="str", api.js_conv="true")
    6: string manifest_hash
}
struct ListDependentsResponse {
    1: list<DependentItem> dependents
    2: i64 total (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

// ---------------- 统一检索测试 ----------------
struct RetrieveTestRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: string mode                    // "draft" 或 "release"
    3: string version                 // mode=release 时 "latest" 或 "vX.Y.Z"（默认 latest）
    4: string query
    5: optional i32 top_k
    6: optional string search_type    // "semantic" / "full_text" / "hybrid"（默认 hybrid）
    7: optional double min_score      // 默认 0
    8: optional bool enable_rerank
    9: optional bool enable_query_rewrite
    10: optional i64 space_id (agw.js_conv="str", api.js_conv="true") // 服务端强制以 dataset 所属空间覆盖，调用方可不传
    255: optional base.Base Base
}
struct RetrieveTestSlice {
    1: i64 slice_id (agw.js_conv="str", api.js_conv="true")
    2: i64 document_id (agw.js_conv="str", api.js_conv="true")
    3: string document_name
    4: string content
    5: string context_content
    6: double score
}
struct RetrieveTestResolved {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: string version
    3: i64 release_id (agw.js_conv="str", api.js_conv="true")
    4: string manifest_hash
}
struct RetrieveTestResponse {
    1: list<RetrieveTestSlice> slices
    2: list<RetrieveTestResolved> resolved
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

// ---------------- Embedding Profile 管理 ----------------
struct EmbeddingProfileInfo {
    1: i64 profile_id (agw.js_conv="str", api.js_conv="true")
    2: string provider
    3: string model
    4: i32 dim
    5: string config_json             // 非密 config JSONB 字符串
    6: string api_key_masked          // 例如 "****abcd"，绝不返回明文或密文
    7: bool has_api_key
    8: bool is_default
    9: i64 created_at (agw.js_conv="str", api.js_conv="true")
}
struct ListEmbeddingProfilesRequest {
    1: i64 space_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct ListEmbeddingProfilesResponse {
    1: list<EmbeddingProfileInfo> profiles
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct SaveEmbeddingProfileRequest {
    1: i64 space_id (agw.js_conv="str", api.js_conv="true")
    2: string provider
    3: string model
    4: i32 dim
    5: optional string config_json    // 非密参数 JSON 字符串，默认 "{}"
    6: optional string api_key        // 明文仅在本次请求传输，落库前 secretbox.Encrypt
    7: optional bool is_default       // true 则设为全系统默认 profile
    255: optional base.Base Base
}
struct SaveEmbeddingProfileResponse {
    1: EmbeddingProfileInfo profile
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct SwitchEmbeddingProfileRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: i64 profile_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct SwitchEmbeddingProfileResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

// ---------------- Golden 评测集管理 ----------------
struct EvalCaseInfo {
    1: i64 case_id (agw.js_conv="str", api.js_conv="true")
    2: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    3: string query
    4: list<string> expected_document_ids (agw.js_conv="str")
    5: bool enabled
    6: i64 updated_at (agw.js_conv="str", api.js_conv="true")
}
struct ListEvalCasesRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: optional i32 page
    3: optional i32 size
    255: optional base.Base Base
}
struct ListEvalCasesResponse {
    1: list<EvalCaseInfo> cases
    2: i64 total (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct CreateEvalCaseRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: string query
    3: list<string> expected_document_ids (agw.js_conv="str")
    4: optional bool enabled          // 默认 true
    255: optional base.Base Base
}
struct CreateEvalCaseResponse {
    1: i64 case_id (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct UpdateEvalCaseRequest {
    1: i64 case_id (agw.js_conv="str", api.js_conv="true")
    2: optional string query
    3: optional list<string> expected_document_ids (agw.js_conv="str")
    4: optional bool enabled
    255: optional base.Base Base
}
struct UpdateEvalCaseResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct DeleteEvalCaseRequest {
    1: i64 case_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct DeleteEvalCaseResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

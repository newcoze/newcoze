include "../../base.thrift"
include "common.thrift"

namespace go data.knowledge

struct CreateDatasetRequest {
    1: string name
    2: string description
    3: i64 space_id (agw.js_conv="str", api.js_conv="true")
    4: string icon_uri
    6: i64 biz_id (agw.js_conv="str", api.js_conv="true")
    7: i64 project_id (agw.js_conv="str", api.js_conv="true")
    8: optional common.ChunkStrategy chunk_strategy
    9: i64 embedding_profile_id (agw.js_conv="str", api.js_conv="true") // 可选，0/不传则用系统默认 is_default=true 的 profile
    255: optional base.Base Base
}

struct CreateDatasetResponse {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct DatasetDetailRequest {
    1: list<string> dataset_ids (agw.js_conv="str")
    2: i64 space_id (agw.js_conv="str", api.js_conv="true")
    3: i64 project_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}

struct DatasetDetailResponse {
    1: map<string, common.Dataset> dataset_details (agw.js_conv="str")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct ListDatasetRequest {
    1: optional DatasetFilter filter
    3: optional i32 page
    4: optional i32 size
    5: i64 space_id (agw.js_conv="str", api.js_conv="true")
    6: optional common.OrderField order_field
    7: optional common.OrderType order_type
    11: optional string project_id
    255: optional base.Base Base
}
// 注意：删除了旧 ListDatasetRequest 的 8: space_auth（绕权限参数）、9: biz_id、10: need_ref_bots。后端 converter/service 同步删除 space_auth 放行分支！

struct ListDatasetResponse {
    1: list<common.Dataset> dataset_list
    2: i32 total
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}

struct DatasetFilter {
    1: optional string name
    2: optional list<string> dataset_ids (agw.js_conv="str")
    3: optional DatasetSource source_type
    4: optional DatasetScopeType scope_type
}

enum DatasetScopeType {
    ScopeAll  = 1
    ScopeSelf = 2
}

enum DatasetSource {
    SourceSelf = 1
}

struct DeleteDatasetRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}

struct DeleteDatasetResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct UpdateDatasetRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: string name
    3: string icon_uri
    4: string description
    5: optional common.DatasetStatus status
    6: optional string gate_config // gate_config JSON 字符串；传了则校验并整体替换
    255: optional base.Base Base
}

struct UpdateDatasetResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

struct GetIconRequest {
    255: optional base.Base Base
}

struct Icon {
    1: string url
    2: string uri
}

struct GetIconResponse {
    1: Icon icon
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}

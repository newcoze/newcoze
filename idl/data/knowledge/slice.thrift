include "../../base.thrift"
include "common.thrift"

namespace go data.knowledge

struct DeleteSliceRequest {
    4: optional list<string> slice_ids
    255: optional base.Base Base
}
struct DeleteSliceResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp(api.none="true")
}
struct CreateSliceRequest {
    2: required i64 document_id (agw.js_conv="str", api.js_conv="true")
    5: optional string raw_text
    6: optional i64 sequence (agw.js_conv="str", api.js_conv="true") // 插入位置 1..N+1
    255: optional base.Base Base
}
struct CreateSliceResponse {
    1: i64 slice_id (agw.js_conv="str", api.js_conv="true")
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct UpdateSliceRequest {
    2: required i64 slice_id (agw.js_conv="str", api.js_conv="true")
    7: optional string raw_text
    255: optional base.Base Base
}
enum SliceStatus {
    PendingVectoring = 0 // 尚未完成向量嵌入
    FinishVectoring  = 1 // 向量已就绪
    Deactive         = 9 // 失败/不可用
}
struct UpdateSliceResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct ListSliceRequest {
    2: optional i64 document_id (agw.js_conv="str", api.js_conv="true")
    3: optional i64 sequence (agw.js_conv="str", api.js_conv="true")
    4: optional string keyword
    5: optional i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    21: i64 page_size (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct ListSliceResponse {
    1: list<SliceInfo> slices
    2: i64 total (agw.js_conv="str", api.js_conv="true")
    3: bool hasmore
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct SliceInfo {
    1: i64 slice_id (agw.js_conv="str", api.js_conv="true")
    2: string content
    3: SliceStatus status
    4: i64 hit_count (agw.js_conv="str", api.js_conv="true")
    5: i64 char_count (agw.js_conv="str", api.js_conv="true")
    7: i64 sequence (agw.js_conv="str", api.js_conv="true")
    8: i64 document_id (agw.js_conv="str", api.js_conv="true")
    9: string chunk_info
    10: string context_content
    11: string content_hash
    12: bool embedding_ready
}

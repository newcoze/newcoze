include "../../base.thrift"
include "common.thrift"

namespace go data.knowledge

struct ListDocumentRequest {
    1: required i64 dataset_id (agw.js_conv='str', api.js_conv='true')
    2: optional list<string> document_ids (agw.js_conv='str')
    3: optional i32 page
    4: optional i32 size
    5: optional string keyword
    255: optional base.Base Base
}
struct ListDocumentResponse {
    1: list<DocumentInfo> document_infos
    2: i32 total
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}
struct DocumentInfo {
    1: string name
    2: i64 document_id (agw.js_conv='str', api.js_conv='true')
    3: optional string tos_uri
    5: i32 create_time
    6: i32 update_time
    7: optional i64 creator_id (agw.js_conv="str", api.js_conv='true')
    8: i32 slice_count
    9: string type
    10: i32 size
    11: i32 char_count
    12: common.DocumentStatus status
    13: i32 hit_count
    14: common.DocumentSource source_type
    21: optional string status_descript
    24: optional i64 space_id (agw.js_conv="str", api.js_conv="true")
    27: common.ChunkStrategy chunk_strategy
    33: optional string doc_tree_tos_url
    34: optional string preview_tos_url
    35: optional i64 review_id (agw.js_conv="str", api.js_conv="true")
    36: i64 draft_rev (agw.js_conv="str", api.js_conv="true")
    37: i64 indexed_draft_rev (agw.js_conv="str", api.js_conv="true")
    255: optional base.Base Base
}
struct DeleteDocumentRequest {
    2: list<string> document_ids
    255: optional base.Base Base
}
struct DeleteDocumentResponse {
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}
struct UpdateDocumentRequest {
    1: i64 document_id (agw.js_conv="str", api.js_conv="true")
    3: optional string document_name
    // 修改分段策略请走 Resegment；UpdateDocument 仅支持重命名。
    255: optional base.Base Base
}
struct UpdateDocumentResponse {
    253: required i32 code
    254: required string msg
    255: optional base.BaseResp BaseResp
}
struct ResegmentRequest {
    1: i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2: list<string> document_ids
    3: common.ChunkStrategy chunk_strategy
    5: optional common.ParsingStrategy parsing_strategy
    255: optional base.Base Base
}
struct ResegmentResponse {
    1: list<DocumentInfo> document_infos
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}
struct CreateDocumentRequest {
    1: i64 dataset_id (agw.js_conv='str', api.js_conv='true')
    6: list<DocumentBase> document_bases
    17: optional common.ChunkStrategy chunk_strategy
    32: optional common.ParsingStrategy parsing_strategy
    255: optional base.Base Base
}
struct CreateDocumentResponse {
    2: list<DocumentInfo> document_infos
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}
struct DocumentBase {
    1: string name
    2: SourceInfo source_info
}
struct SourceInfo {
    1: optional string tos_uri (api.body="tos_uri")
    4: optional common.DocumentSource document_source (api.body="document_source")
    5: optional string custom_content (api.body="custom_content")
    7: optional string file_base64
    8: optional string file_type
}
struct GetDocumentProgressRequest {
    1: list<string> document_ids
    255: optional base.Base Base
}
struct GetDocumentProgressResponse {
    1: list<common.DocumentProgress> data
    253: required i32 code
    254: required string msg
    255: required base.BaseResp BaseResp
}

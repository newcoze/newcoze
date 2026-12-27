namespace go data.knowledge

struct ChunkStrategy {
    1: string separator
    2: i64    max_tokens
    3: bool   remove_extra_spaces
    4: bool   remove_urls_emails
    5: ChunkType chunk_type
    8: optional i64    overlap
    9: optional i64    max_level
    10: optional bool   save_title
}

enum ChunkType {
    DefaultChunk = 0
    CustomChunk  = 1
    LevelChunk   = 2
}

enum DocumentStatus {
    Processing = 0 // 初始化/上传中（未就绪）
    Enable     = 1 // 已就绪，允许发布
    Resegment  = 4 // 索引/分段/重嵌入处理中
    Failed     = 9 // 处理失败
}

enum DocumentSource {
    Document = 0 // 本地文件上传
    Custom   = 2 // 自定义文本
}

struct ParsingStrategy {
    1: optional ParsingType parsing_type
    2: optional bool        image_extraction // 默认 false
    3: optional bool        table_extraction // 默认 true
    4: optional bool        image_ocr        // 默认 false
}

enum ParsingType {
    FastParsing      = 0
    AccurateParsing  = 1
}

enum OrderField {
    CreateTime = 1
    UpdateTime = 2
}

enum OrderType {
    Desc = 1
    Asc  = 2
}

enum ReviewStatus {
    Processing = 0
    Enable     = 1
    Failed     = 2
    ForceStop  = 3
}

struct DocumentProgress {
    1: i64 document_id (agw.js_conv="str", api.js_conv="true")
    2: i32 progress
    3: DocumentStatus status
    4: optional string status_descript
    5: string document_name
    6: optional i64 remaining_time
    7: optional i64 size
    8: optional string type
    9: optional string url
}

enum DatasetStatus {
    DatasetProcessing = 0
    DatasetReady      = 1
    DatasetDeleted    = 2
    DatasetForbid     = 3 // 急停停用，与 DB knowledge.status = 3 对齐
    DatasetFailed     = 9
}

struct Dataset {
    1:  i64 dataset_id (agw.js_conv="str", api.js_conv="true")
    2:  string name
    3:  list<string> file_list
    4:  i64 all_file_size (agw.js_conv="str", api.js_conv="true")
    6:  DatasetStatus status
    7:  list<string> processing_file_list
    8:  i32 update_time // 秒级时间戳（沿用原字段类型与语义）
    9:  string icon_url
    10: string description
    11: string icon_uri
    12: bool can_edit
    13: i32 create_time // 秒级时间戳
    14: i64 creator_id (agw.js_conv="str", api.js_conv="true")
    15: i64 space_id (agw.js_conv="str", api.js_conv="true")
    18: list<string> failed_file_list
    20: i32 slice_count
    21: i32 hit_count
    22: i32 doc_count
    23: ChunkStrategy chunk_strategy
    24: list<string> processing_file_id_list
    // 以下为本期新增版本化字段
    26: string latest_version          // 当前 latest 版本号（如 v1.0.2），无则 ""
    27: i64 latest_release_id (agw.js_conv="str", api.js_conv="true")
    28: i64 draft_rev (agw.js_conv="str", api.js_conv="true")
    29: i64 embedding_profile_id (agw.js_conv="str", api.js_conv="true")
    30: string gate_config             // gate_config JSONB 原文 JSON 字符串
    31: i64 latest_published_at (agw.js_conv="str", api.js_conv="true") // latest Release published_at 毫秒
    32: i32 source_type
    33: string embedding_profile_name
    34: bool embedding_profile_deleted
    35: bool needs_reembed_on_publish
    36: string default_embedding_profile_name
    37: i32 default_embedding_dim
}

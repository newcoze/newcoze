-- Replace legacy OpenAPI plugin & tool tables with remote MCP server & tool tables.
DROP TABLE IF EXISTS "tool_version";
DROP TABLE IF EXISTS "tool_draft";
DROP TABLE IF EXISTS "tool";
DROP TABLE IF EXISTS "plugin_version";
DROP TABLE IF EXISTS "plugin_oauth_auth";
DROP TABLE IF EXISTS "plugin_draft";
DROP TABLE IF EXISTS "plugin";

CREATE TABLE IF NOT EXISTS "mcp_server" (
    "id"                       BIGINT        NOT NULL,
    "space_id"                 BIGINT        NOT NULL,
    "name"                     VARCHAR(255)  NOT NULL,
    "description"              VARCHAR(1024) DEFAULT '' NOT NULL,
    "icon_uri"                 VARCHAR(255)  DEFAULT '' NOT NULL,
    "endpoint"                 VARCHAR(1024) NOT NULL,
    "transport"                VARCHAR(32)   DEFAULT 'streamable_http' NOT NULL,
    "auth_type"                VARCHAR(32)   DEFAULT 'none' NOT NULL,
    "auth_secret_ciphertext"   TEXT          DEFAULT '' NOT NULL,
    "passthrough_headers"      JSONB         DEFAULT '[]'::jsonb NOT NULL,
    "timeout_ms"               INT           DEFAULT 30000 NOT NULL,
    "status"                   SMALLINT      DEFAULT 1 NOT NULL,
    "last_synced_at"           BIGINT        DEFAULT 0 NOT NULL,
    "last_sync_error"          TEXT          DEFAULT '' NOT NULL,
    "creator_id"               BIGINT        DEFAULT 0 NOT NULL,
    "created_at"               BIGINT        DEFAULT 0 NOT NULL,
    "updated_at"               BIGINT        DEFAULT 0 NOT NULL,
    "deleted_at"               TIMESTAMPTZ,
    PRIMARY KEY ("id")
);
CREATE INDEX IF NOT EXISTS "idx_mcp_server_space_updated"
    ON "mcp_server" ("space_id", "updated_at" DESC) WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_mcp_server_name_trgm"
    ON "mcp_server" USING GIN ("name" gin_trgm_ops);

CREATE TABLE IF NOT EXISTS "mcp_tool" (
    "id"              BIGINT       NOT NULL,
    "server_id"       BIGINT       NOT NULL,
    "space_id"        BIGINT       NOT NULL,
    "name"            VARCHAR(255) NOT NULL,
    "description"     TEXT         DEFAULT '' NOT NULL,
    "input_schema"    JSONB        DEFAULT '{}'::jsonb NOT NULL,
    "output_schema"   JSONB        DEFAULT '{}'::jsonb NOT NULL,
    "enabled"         BOOLEAN      DEFAULT TRUE NOT NULL,
    "created_at"      BIGINT       DEFAULT 0 NOT NULL,
    "updated_at"      BIGINT       DEFAULT 0 NOT NULL,
    "deleted_at"      TIMESTAMPTZ,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_mcp_tool_server_name"
    ON "mcp_tool" ("server_id", "name") WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_mcp_tool_space_server"
    ON "mcp_tool" ("space_id", "server_id") WHERE "deleted_at" IS NULL;

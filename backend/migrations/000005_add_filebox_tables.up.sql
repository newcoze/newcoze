-- Add Workspace FileBox (read-only file storage resource for Agent runtime) tables.
CREATE TABLE IF NOT EXISTS "file_box" (
    "id"          BIGINT        NOT NULL,
    "space_id"    BIGINT        NOT NULL,
    "slug"        VARCHAR(128)  NOT NULL,
    "name"        VARCHAR(255)  NOT NULL,
    "description" VARCHAR(2048) DEFAULT '' NOT NULL,
    "icon_uri"    VARCHAR(255)  DEFAULT '' NOT NULL,
    "quota_bytes" BIGINT        DEFAULT 536870912 NOT NULL, -- default 512 MiB
    "used_bytes"  BIGINT        DEFAULT 0 NOT NULL,
    "file_count"  INT           DEFAULT 0 NOT NULL,
    "creator_id"  BIGINT        DEFAULT 0 NOT NULL,
    "created_at"  BIGINT        DEFAULT 0 NOT NULL,
    "updated_at"  BIGINT        DEFAULT 0 NOT NULL,
    "deleted_at"  TIMESTAMPTZ,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_file_box_space_slug"
    ON "file_box" ("space_id", "slug") WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_file_box_space_updated"
    ON "file_box" ("space_id", "updated_at" DESC) WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_file_box_name_trgm"
    ON "file_box" USING GIN ("name" gin_trgm_ops);

CREATE TABLE IF NOT EXISTS "file_box_entry" (
    "id"           BIGINT       NOT NULL,
    "box_id"       BIGINT       NOT NULL,
    "space_id"     BIGINT       NOT NULL,
    "path"         VARCHAR(512) NOT NULL,
    "content_type" VARCHAR(128) DEFAULT 'application/octet-stream' NOT NULL,
    "size_bytes"   BIGINT       DEFAULT 0 NOT NULL,
    "sha256"       VARCHAR(64)  NOT NULL,
    "object_key"   VARCHAR(512) NOT NULL,
    "is_text"      BOOLEAN      DEFAULT FALSE NOT NULL,
    "creator_id"   BIGINT       DEFAULT 0 NOT NULL,
    "created_at"   BIGINT       DEFAULT 0 NOT NULL,
    "updated_at"   BIGINT       DEFAULT 0 NOT NULL,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_file_box_entry_path"
    ON "file_box_entry" ("box_id", "path");
CREATE INDEX IF NOT EXISTS "idx_file_box_entry_space_box"
    ON "file_box_entry" ("space_id", "box_id");
CREATE INDEX IF NOT EXISTS "idx_file_box_entry_sha256"
    ON "file_box_entry" ("sha256");

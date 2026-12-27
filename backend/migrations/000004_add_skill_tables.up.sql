-- Add Agent Skills management tables (skill, skill_file, skill_version).
CREATE TABLE IF NOT EXISTS "skill" (
    "id"              BIGINT        NOT NULL,
    "space_id"        BIGINT        NOT NULL,
    "slug"            VARCHAR(128)  NOT NULL,
    "name"            VARCHAR(255)  NOT NULL,
    "description"     VARCHAR(2048) DEFAULT '' NOT NULL,
    "icon_uri"        VARCHAR(255)  DEFAULT '' NOT NULL,
    "frontmatter"     JSONB         DEFAULT '{}'::jsonb NOT NULL,
    "status"          SMALLINT      DEFAULT 1 NOT NULL, -- 1: draft, 2: published, 3: offline
    "latest_version"  VARCHAR(64)   DEFAULT '' NOT NULL,
    "published_at"    BIGINT        DEFAULT 0 NOT NULL,
    "file_count"      INT           DEFAULT 1 NOT NULL,
    "creator_id"      BIGINT        DEFAULT 0 NOT NULL,
    "created_at"      BIGINT        DEFAULT 0 NOT NULL,
    "updated_at"      BIGINT        DEFAULT 0 NOT NULL,
    "deleted_at"      TIMESTAMPTZ,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_skill_space_slug"
    ON "skill" ("space_id", "slug") WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_skill_space_updated"
    ON "skill" ("space_id", "updated_at" DESC) WHERE "deleted_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_skill_name_trgm"
    ON "skill" USING GIN ("name" gin_trgm_ops);

CREATE TABLE IF NOT EXISTS "skill_file" (
    "id"           BIGINT       NOT NULL,
    "skill_id"     BIGINT       NOT NULL,
    "space_id"     BIGINT       NOT NULL,
    "path"         VARCHAR(512) NOT NULL,
    "category"     VARCHAR(32)  DEFAULT 'other' NOT NULL, -- skill_md | scripts | references | assets | other
    "content_type" VARCHAR(128) DEFAULT 'text/plain' NOT NULL,
    "size_bytes"   BIGINT       DEFAULT 0 NOT NULL,
    "sha256"       VARCHAR(64)  DEFAULT '' NOT NULL,
    "is_binary"    BOOLEAN      DEFAULT FALSE NOT NULL,
    "content"      TEXT         DEFAULT '' NOT NULL,
    "object_key"   VARCHAR(512) DEFAULT '' NOT NULL,
    "created_at"   BIGINT       DEFAULT 0 NOT NULL,
    "updated_at"   BIGINT       DEFAULT 0 NOT NULL,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_skill_file_path"
    ON "skill_file" ("skill_id", "path");
CREATE INDEX IF NOT EXISTS "idx_skill_file_space_skill"
    ON "skill_file" ("space_id", "skill_id");

CREATE TABLE IF NOT EXISTS "skill_version" (
    "id"             BIGINT        NOT NULL,
    "skill_id"       BIGINT        NOT NULL,
    "space_id"       BIGINT        NOT NULL,
    "version"        VARCHAR(64)   NOT NULL,
    "release_note"   TEXT          DEFAULT '' NOT NULL,
    "name"           VARCHAR(255)  NOT NULL,
    "description"    VARCHAR(2048) DEFAULT '' NOT NULL,
    "frontmatter"    JSONB         DEFAULT '{}'::jsonb NOT NULL,
    "files_snapshot" JSONB         DEFAULT '[]'::jsonb NOT NULL,
    "status"         SMALLINT      DEFAULT 1 NOT NULL, -- 1: active, 2: offline
    "publisher_id"   BIGINT        DEFAULT 0 NOT NULL,
    "created_at"     BIGINT        DEFAULT 0 NOT NULL,
    PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX IF NOT EXISTS "uniq_skill_version"
    ON "skill_version" ("skill_id", "version");
CREATE INDEX IF NOT EXISTS "idx_skill_version_skill_created"
    ON "skill_version" ("skill_id", "created_at" DESC);

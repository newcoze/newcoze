-- Add status (1=active/published, 2=unpublished/offline) and unpublished_at to workflow_version.
ALTER TABLE "workflow_version"
    ADD COLUMN IF NOT EXISTS "status" SMALLINT NOT NULL DEFAULT 1;

ALTER TABLE "workflow_version"
    ADD COLUMN IF NOT EXISTS "unpublished_at" BIGINT NOT NULL DEFAULT 0;

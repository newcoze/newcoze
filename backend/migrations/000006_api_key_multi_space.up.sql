-- Allow API keys to bind multiple workspaces or all workspaces (including future ones).
ALTER TABLE "api_key"
    ALTER COLUMN "space_id" SET DEFAULT 0;

ALTER TABLE "api_key"
    ADD COLUMN IF NOT EXISTS "all_spaces" BOOLEAN DEFAULT FALSE NOT NULL;

ALTER TABLE "api_key"
    ADD COLUMN IF NOT EXISTS "space_ids" JSONB NOT NULL DEFAULT '[]'::jsonb;

UPDATE "api_key"
SET "space_ids" = jsonb_build_array("space_id")
WHERE "all_spaces" = FALSE
  AND "space_id" > 0
  AND ("space_ids" IS NULL OR "space_ids" = '[]'::jsonb);

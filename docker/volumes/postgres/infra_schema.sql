-- Newcoze PostgreSQL infrastructure schema (v1)
-- Provides task queue (sys_event_queue), distributed ID generator (sys_id_segment),
-- and required extensions / text search config.

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS zhparser;
CREATE EXTENSION IF NOT EXISTS pg_textsearch;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_ts_config c
        JOIN pg_namespace n ON n.oid = c.cfgnamespace
        WHERE n.nspname = 'public' AND c.cfgname = 'nc_zh'
    ) THEN
        CREATE TEXT SEARCH CONFIGURATION public.nc_zh (PARSER = zhparser);
        ALTER TEXT SEARCH CONFIGURATION public.nc_zh ADD MAPPING FOR n,v,a,i,e,l,m,j,x WITH simple;
    END IF;
END
$$;

-- 1. Multi-instance safe task queue (SKIP LOCKED + lease timeout re-poll)
CREATE TABLE IF NOT EXISTS sys_event_queue (
    id BIGSERIAL PRIMARY KEY,
    topic VARCHAR(128) NOT NULL,
    consumer_group VARCHAR(128) NOT NULL,
    payload BYTEA NOT NULL,
    sharding_key VARCHAR(128) NOT NULL DEFAULT '',
    status SMALLINT NOT NULL DEFAULT 0, -- 0:PENDING, 1:PROCESSING, 2:DONE, 3:DEAD
    retry_count INT NOT NULL DEFAULT 0,
    max_retries INT NOT NULL DEFAULT 5,
    locked_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_event_queue_poll
    ON sys_event_queue (topic, consumer_group, status, locked_until, id);
CREATE INDEX IF NOT EXISTS idx_event_queue_shard_pending
    ON sys_event_queue (topic, consumer_group, sharding_key, status, id)
    WHERE sharding_key <> '';
CREATE INDEX IF NOT EXISTS idx_event_queue_finished
    ON sys_event_queue (status, updated_at) WHERE status IN (2, 3);

-- 2. Distributed Leaf-style segment ID generator
CREATE TABLE IF NOT EXISTS sys_id_segment (
    biz_tag VARCHAR(64) PRIMARY KEY,
    max_id BIGINT NOT NULL DEFAULT 100000,
    step INT NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO sys_id_segment (biz_tag, max_id, step)
VALUES ('global', 1000000, 1000)
ON CONFLICT DO NOTHING;

-- Copyright 2026 newcoze Authors
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.

-- Newcoze PostgreSQL infrastructure schema (greenfield v1)
-- Provides task queue (sys_event_queue), ephemeral KV cache (sys_kv_cache),
-- distributed ID generator (sys_id_segment), and hybrid RAG index (sys_knowledge_chunks).
-- Note: denormalized resource search tables (project_draft / newcoze_resource) have been
-- removed; each resource page queries its primary PostgreSQL table directly.

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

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

-- 2. Ephemeral KV cache table (UNLOGGED for low write overhead)
CREATE UNLOGGED TABLE IF NOT EXISTS sys_kv_cache (
    k VARCHAR(512) PRIMARY KEY,
    v BYTEA NOT NULL,
    expires_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_kv_cache_expires
    ON sys_kv_cache (expires_at) WHERE expires_at IS NOT NULL;

-- 3. Distributed Leaf-style segment ID generator
CREATE TABLE IF NOT EXISTS sys_id_segment (
    biz_tag VARCHAR(64) PRIMARY KEY,
    max_id BIGINT NOT NULL DEFAULT 100000,
    step INT NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO sys_id_segment (biz_tag, max_id, step)
VALUES ('global', 1000000, 1000)
ON CONFLICT DO NOTHING;

-- 4. Vector + full-text hybrid RAG knowledge chunks
-- Default embedding dimension: 1536 (must match PGVECTOR_DIM and embedding model dims).
CREATE TABLE IF NOT EXISTS sys_knowledge_chunks (
    id BIGINT PRIMARY KEY,
    collection_name VARCHAR(128) NOT NULL,
    knowledge_id BIGINT NOT NULL,
    document_id BIGINT NOT NULL,
    content TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    embedding vector(1536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kc_collection
    ON sys_knowledge_chunks (collection_name, knowledge_id, document_id);
CREATE INDEX IF NOT EXISTS idx_kc_content_trgm
    ON sys_knowledge_chunks USING GIN (content gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_kc_embedding_hnsw
    ON sys_knowledge_chunks USING hnsw (embedding vector_cosine_ops);

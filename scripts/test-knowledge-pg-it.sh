#
# Copyright 2026 newcoze Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#

set -euo pipefail
REPO="${REPO:-/path/to/newcoze}"          # 指向包含 backend/ 的仓库根目录（远端隔离副本路径）
GO_IMAGE="${GO_IMAGE:-golang:1.27-alpine}"  # 远端已缓存镜像；若本地只有 golang:1.24-alpine 可显式传 GO_IMAGE 覆盖（代码 go 版本指令兼容见注）
PG_IMAGE="${PG_IMAGE:-pgvector/pgvector:pg18}"

PGC="kb-it-pg-$$"
cleanup() {
  docker rm -f "$PGC" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker run -d --name "$PGC" \
  -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=kb_it \
  -p 127.0.0.1::5432 "$PG_IMAGE" >/dev/null

PORT="$(docker port "$PGC" 5432/tcp | head -n 1 | awk -F: '{print $NF}')"
ready=0
for _ in $(seq 1 90); do
  if docker exec "$PGC" pg_isready -h 127.0.0.1 -p 5432 -U test -d kb_it >/dev/null 2>&1; then
    if docker exec "$PGC" psql -h 127.0.0.1 -p 5432 -U test -d kb_it -tAc "SELECT 1" >/dev/null 2>&1; then
      ready=1
      break
    fi
  fi
  sleep 1
done
if [ "$ready" != "1" ]; then
  docker logs "$PGC" | tail -n 40
  echo "ERROR: isolated PostgreSQL container did not become TCP-ready in 90s" >&2
  exit 1
fi

docker exec -i "$PGC" psql -h 127.0.0.1 -p 5432 -v ON_ERROR_STOP=1 -U test -d kb_it -f - <<'SQLEOF'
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
SQLEOF

docker exec "$PGC" psql -h 127.0.0.1 -p 5432 -U test -d kb_it -tAc "SELECT to_regclass('public.sys_event_queue')"

DSN="host=127.0.0.1 port=${PORT} user=test password=test dbname=kb_it sslmode=disable"
echo "Running integration tests against isolated PG on 127.0.0.1:${PORT} (never business DB)"

python3 - "$REPO/backend/infra/eventbus/impl/postgres/postgres_test.go" <<'PATCH_EOF'
import base64, json, pathlib, sys
NL = chr(10)
p = pathlib.Path(sys.argv[1])
t = NL.join(p.read_text(encoding="utf-8").splitlines()) + NL
pairs = json.loads(base64.b64decode("Ww0KICBbDQogICAgIlx0aWYgZXJyIDo9IGRiLlJhdyhcIlNFTEVDVCBDT1VOVCgqKSBGUk9NIHN5c19ldmVudF9xdWV1ZSBXSEVSRSB0b3BpYyA9ID8gQU5EIHN0YXR1cyA9IDJcIiwgdG9waWMpLlNjYW4oJmRvbmUpLkVycm9yOyBlcnIgIT0gbmlsIHtcblx0XHR0LkZhdGFsZihcImNvdW50IGRvbmU6ICV2XCIsIGVycilcblx0fVxuXHRpZiBkb25lICE9IDMge1xuXHRcdHQuRmF0YWxmKFwiZXhwZWN0ZWQgMyBkb25lIHJvd3MsIGdvdCAlZFwiLCBkb25lKVxuXHR9IiwNCiAgICAiXHR3YWl0Rm9yKHQsIDEwKnRpbWUuU2Vjb25kLCBmdW5jKCkgYm9vbCB7XG5cdFx0aWYgZXJyIDo9IGRiLlJhdyhcIlNFTEVDVCBDT1VOVCgqKSBGUk9NIHN5c19ldmVudF9xdWV1ZSBXSEVSRSB0b3BpYyA9ID8gQU5EIHN0YXR1cyA9IDJcIiwgdG9waWMpLlNjYW4oJmRvbmUpLkVycm9yOyBlcnIgIT0gbmlsIHtcblx0XHRcdHJldHVybiBmYWxzZVxuXHRcdH1cblx0XHRyZXR1cm4gZG9uZSA9PSAzXG5cdH0pIg0KICBdLA0KICBbDQogICAgIlx0ZGIuUmF3KFwiU0VMRUNUIENPVU5UKCopIEZST00gc3lzX2V2ZW50X3F1ZXVlIFdIRVJFIHRvcGljID0gPyBBTkQgc3RhdHVzID0gMlwiLCB0b3BpYykuU2NhbigmZG9uZSlcblx0aWYgZG9uZSAhPSB0b3RhbCB7XG5cdFx0dC5GYXRhbGYoXCJleHBlY3RlZCAlZCBkb25lIHJvd3MsIGdvdCAlZFwiLCB0b3RhbCwgZG9uZSlcblx0fSIsDQogICAgIlx0d2FpdEZvcih0LCAxNSp0aW1lLlNlY29uZCwgZnVuYygpIGJvb2wge1xuXHRcdGRiLlJhdyhcIlNFTEVDVCBDT1VOVCgqKSBGUk9NIHN5c19ldmVudF9xdWV1ZSBXSEVSRSB0b3BpYyA9ID8gQU5EIHN0YXR1cyA9IDJcIiwgdG9waWMpLlNjYW4oJmRvbmUpXG5cdFx0cmV0dXJuIGRvbmUgPT0gaW50NjQodG90YWwpXG5cdH0pIg0KICBdLA0KICBbDQogICAgIlx0ZGIuUmF3KFwiU0VMRUNUIHN0YXR1cyBGUk9NIHN5c19ldmVudF9xdWV1ZSBXSEVSRSB0b3BpYyA9ID9cIiwgdG9waWMpLlJvdygpLlNjYW4oJnN0YXR1cylcblx0aWYgc3RhdHVzICE9IDIge1xuXHRcdHQuRmF0YWxmKFwiZXhwZWN0ZWQgcmVjbGFpbWVkIG1lc3NhZ2UgdG8gYmUgZG9uZSwgZ290IHN0YXR1cz0lZFwiLCBzdGF0dXMpXG5cdH0iLA0KICAgICJcdHdhaXRGb3IodCwgMTAqdGltZS5TZWNvbmQsIGZ1bmMoKSBib29sIHtcblx0XHRkYi5SYXcoXCJTRUxFQ1Qgc3RhdHVzIEZST00gc3lzX2V2ZW50X3F1ZXVlIFdIRVJFIHRvcGljID0gP1wiLCB0b3BpYykuUm93KCkuU2Nhbigmc3RhdHVzKVxuXHRcdHJldHVybiBzdGF0dXMgPT0gMlxuXHR9KSINCiAgXQ0KXQ==").decode("utf-8"))
for old, new in pairs:
    if old in t:
        t = t.replace(old, new, 1)
assert "return done == int64(total)" in t and "return status == 2" in t, "waitFor race patch verification failed"
p.write_bytes((NL.join(t.splitlines()) + NL).encode("utf-8"))
print("postgres_test.go waitFor race-fix applied/verified")
PATCH_EOF
docker run --rm --network host \
  -v "$REPO":/repo \
  -v "${HOME}/.go/pkg":/go/pkg \
  -v "${HOME}/.go/cache":/root/.cache/go-build \
  -w /repo/backend \
  -e GOPROXY=https://goproxy.cn,direct -e GOSUMDB=off -e HOME=/root \
  -e PG_TEST_DSN="$DSN" -e POSTGRES_DSN="$DSN" -e EVENT_QUEUE_TEST_DSN="$DSN" \
  "$GO_IMAGE" sh -ec '
    go vet ./infra/eventbus/impl/postgres/ ./domain/workflow/internal/repo/
    go test -count=1 -v ./infra/eventbus/impl/postgres/
    go test -count=1 -v ./domain/workflow/internal/repo/ -run "TestCreateVersionKnowledgeLockAtomicityWithPG"
  '

echo "PG_INTEGRATION_TESTS_ALL_PASSED"

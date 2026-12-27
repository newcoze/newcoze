#!/usr/bin/env bash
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

# Newcoze knowledge unified architecture - end-to-end smoke test (Web session + OpenAPI Bearer).
# Usage:
#   EMBEDDING_API_KEY='...' bash scripts/smoke-knowledge-unified.sh
# Env overrides: BASE_URL, SMOKE_ADMIN_EMAIL, SMOKE_ADMIN_PASSWORD, EMBEDDING_PROVIDER,
#                EMBEDDING_BASE_URL, EMBEDDING_MODEL, EMBEDDING_DIM, EMBEDDING_API_KEY, ENV_FILE.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${ENV_FILE:-${SCRIPT_DIR}/../docker/.env}"

read_env_val() {
  local key="$1"
  if [ -f "$ENV_FILE" ]; then
    sed -nE "s/^[[:space:]]*(export[[:space:]]+)?${key}=(.*)$/\2/p" "$ENV_FILE" | tail -n 1 | sed -e 's/\r$//' -e 's/^"//' -e 's/"$//'
  fi
}

export BASE_URL="${BASE_URL:-http://127.0.0.1:18888}"
if [ -z "${SMOKE_ADMIN_EMAIL:-}" ]; then SMOKE_ADMIN_EMAIL="$(read_env_val INIT_ADMIN_EMAIL)"; fi
if [ -z "${SMOKE_ADMIN_PASSWORD:-}" ]; then SMOKE_ADMIN_PASSWORD="$(read_env_val INIT_ADMIN_PASSWORD)"; fi
export SMOKE_ADMIN_EMAIL="${SMOKE_ADMIN_EMAIL:-admin@newcoze.local}"
export SMOKE_ADMIN_PASSWORD="${SMOKE_ADMIN_PASSWORD:-newcoze}"
export EMBEDDING_PROVIDER="${EMBEDDING_PROVIDER:-openai}"
export EMBEDDING_BASE_URL="${EMBEDDING_BASE_URL:-https://qianfan.baidubce.com/v2}"
export EMBEDDING_MODEL="${EMBEDDING_MODEL:-qwen3-embedding-8b}"
export EMBEDDING_DIM="${EMBEDDING_DIM:-1024}"

if [ -z "${EMBEDDING_API_KEY:-}" ]; then
  echo "ERROR: EMBEDDING_API_KEY env var is required (pass a valid embedding API key via EMBEDDING_API_KEY=... )." >&2
  exit 2
fi

python3 - <<'PYEOF'
import http.cookiejar
import json
import os
import time
import urllib.error
import urllib.request

BASE = os.environ['BASE_URL'].rstrip('/')
EMAIL = os.environ['SMOKE_ADMIN_EMAIL']
PASSWORD = os.environ['SMOKE_ADMIN_PASSWORD']

cj = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))


def req(method, path, body=None, token=None, expect_http=None):
    url = BASE + path
    data = None
    headers = {'Accept': 'application/json'}
    if body is not None:
        data = json.dumps(body, ensure_ascii=False).encode('utf-8')
        headers['Content-Type'] = 'application/json'
    if token:
        headers['Authorization'] = 'Bearer ' + token
    r = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with opener.open(r, timeout=60) as resp:
            status = resp.status
            raw = resp.read().decode('utf-8')
    except urllib.error.HTTPError as e:
        status = e.code
        raw = e.read().decode('utf-8')
    if expect_http is not None:
        assert status == expect_http, f'{method} {path} HTTP {status} != {expect_http}: {raw[:400]}'
    try:
        return status, json.loads(raw)
    except Exception as exc:
        raise AssertionError(f'{method} {path} non-JSON response HTTP {status}: {raw[:400]}') from exc


def web_ok(path, body):
    status, obj = req('POST', path, body)
    assert status == 200 and obj.get('code') == 0 and isinstance(obj.get('code'), int), \
        f'{path} failed: HTTP {status} body={json.dumps(obj, ensure_ascii=False)[:500]}'
    data = obj.get('data')
    return data if isinstance(data, dict) else obj


def oa_body(path, body):
    status, obj = req('POST', path, body, token=API_KEY, expect_http=200)
    return obj


def poll_release(kb_id, rel_id, timeout_s=600):
    deadline = time.time() + timeout_s
    while time.time() < deadline:
        d = web_ok('/api/knowledge/release/detail', {'dataset_id': str(kb_id), 'release_id': str(rel_id)})
        rel = d['release']
        assert isinstance(rel['release_id'], str) and isinstance(rel['status'], int)
        gr = rel.get('gate_result')
        if gr and gr.get('status') == 'failed' and rel['status'] == 1:
            raise AssertionError(f'release gate failed (blocked building): {json.dumps(gr, ensure_ascii=False)[:600]}')
        if rel['status'] in (2, 3, 4):
            assert rel['status'] == 2, f'release ended non-active: status={rel["status"]} last_error={rel.get("last_error")}'
            assert len(rel['manifest_hash']) == 64, f'bad manifest_hash: {rel["manifest_hash"]}'
            return rel
        time.sleep(2.0)
    raise AssertionError(f'release {rel_id} did not become active within {timeout_s}s')


print('=== [1] Web login ===')
_, login_resp = req('POST', '/api/passport/web/email/login/', {'email': EMAIL, 'password': PASSWORD}, expect_http=200)
assert login_resp.get('code') == 0, f'login failed: {login_resp}'
print('    ok, cookie session established')

print('=== [2] Resolve space_id ===')
sp = web_ok('/api/playground_api/space/list', {})
space_list = (sp or {}).get('bot_space_list') or []
assert space_list, 'no spaces found for admin (EnsureInitialAdmin default workspace missing)'
space_id = str(space_list[0]['id'])
print(f'    using space_id={space_id} ({space_list[0].get("name")})')

print('=== [3] Ensure default embedding profile via Admin API ===')
prof_dim = int(os.environ['EMBEDDING_DIM'])
_, list_resp = req('GET', '/api/admin/config/embedding_profiles', expect_http=200)
assert list_resp.get('code') == 0, f'list profiles failed: {list_resp}'
profiles = (list_resp.get('data') or {}).get('profiles') or []
default_prof = next((p for p in profiles if p.get('is_default')), None)
if default_prof and default_prof.get('provider') == os.environ['EMBEDDING_PROVIDER'] and default_prof.get('model') == os.environ['EMBEDDING_MODEL'] and int(default_prof.get('dim', 0)) == prof_dim:
    profile_id = str(default_prof['profile_id'])
else:
    _, create_resp = req('POST', '/api/admin/config/embedding_profiles', {
        'name': 'Smoke Default Embedding',
        'provider': os.environ['EMBEDDING_PROVIDER'],
        'model': os.environ['EMBEDDING_MODEL'],
        'dim': prof_dim,
        'config': {
            'base_url': os.environ['EMBEDDING_BASE_URL'],
            'max_batch_size': 100,
        },
        'api_key': os.environ['EMBEDDING_API_KEY'],
        'is_default': True,
    }, expect_http=200)
    assert create_resp.get('code') == 0, f'create profile failed: {create_resp}'
    profile_id = str((create_resp.get('data') or {})['profile']['profile_id'])
assert profile_id.isdigit()
print(f'    ok default profile_id={profile_id}')

kb_name = 'smoke_kb_' + str(int(time.time()))
kb_id = None
api_key = None
api_key_id = None
API_KEY = ''
try:
    print('=== [4] CreateDataset ===')
    cd = web_ok('/api/knowledge/create', {
        'name': kb_name, 'description': 'unified smoke', 'space_id': space_id,
        'icon_uri': '', 'embedding_profile_id': profile_id,
    })
    kb_id = str(cd['dataset_id'])
    assert kb_id.isdigit()
    print(f'    dataset_id={kb_id}')

    print('=== [5] CreateDocument (custom_content inline .txt) ===')
    marker = '星河密钥778899'
    new_marker = 'BetaNewText998877'
    cd_doc = web_ok('/api/knowledge/document/create', {
        'dataset_id': kb_id,
        'document_bases': [{
            'name': 'smoke_alpha.txt',
            'source_info': {
                'custom_content': f'{marker} 支持 Docker Compose 一键部署，默认服务端口 18888。运维文档说明记录。\n',
                'document_source': 2,
            },
        }],
    })
    doc_id = str(cd_doc['document_infos'][0]['document_id'])
    assert doc_id.isdigit()

    print('=== [6] Poll ListDocument until status=1 (Enable) ===')
    deadline = time.time() + 300
    while True:
        ld = web_ok('/api/knowledge/document/list', {'dataset_id': kb_id, 'page': 1, 'size': 20})
        docs = ld.get('document_infos') or []
        doc = next((x for x in docs if str(x['document_id']) == doc_id), None)
        assert doc is not None, 'created document missing from ListDocument'
        assert isinstance(doc['draft_rev'], str) and isinstance(doc['indexed_draft_rev'], str)
        if doc['status'] == 9:
            raise AssertionError(f'document failed status=9: {doc.get("status_descript")}')
        if doc['status'] == 1:
            assert int(doc['indexed_draft_rev']) >= int(doc['draft_rev'])
            break
        assert time.time() < deadline, f'document still not ready after 300s (status={doc["status"]})'
        time.sleep(2.0)
    print('    document ready status=1')

    print('=== [7] Draft retrieve test (mode=draft) ===')
    rt = web_ok('/api/knowledge/retrieve/test', {
        'dataset_id': kb_id, 'mode': 'draft', 'version': 'latest',
        'query': marker, 'top_k': 5, 'search_type': 'hybrid', 'enable_rerank': False,
    })
    assert rt.get('slices') and len(rt['slices']) >= 1, 'draft retrieve returned no slices'
    assert isinstance(rt['slices'][0]['slice_id'], str)
    print(f'    draft hits={len(rt["slices"])}')

    print('=== [8] CreateRelease v1.0.0 -> poll active ===')
    cr1 = web_ok('/api/knowledge/release/create', {'dataset_id': kb_id, 'version': 'v1.0.0'})
    r1_id = str(cr1['release_id'])
    assert cr1['version'] == 'v1.0.0' and cr1['status'] == 1
    rel1 = poll_release(kb_id, r1_id)
    assert rel1['is_latest'] is True
    print(f'    v1.0.0 active release_id={r1_id}')

    print('=== [9] Create API Key & verify /v1/datasets ===')
    _, akd = req('POST', '/api/admin/api_keys', {
        'space_id': space_id, 'name': 'smoke-' + str(int(time.time())), 'expired_at_ms': 0,
    }, expect_http=200)
    assert akd.get('code') == 0 and str(akd['data']['api_key']).startswith('ncz_'), akd
    api_key = akd['data']['api_key']
    api_key_id = str(akd['data']['id'])
    API_KEY = api_key

    st, dl = req('GET', '/v1/datasets?page_num=1&page_size=20', token=API_KEY, expect_http=200)
    assert dl.get('code') == 0 and isinstance(dl['code'], int)
    item = next((x for x in dl['data']['dataset_list'] if str(x['dataset_id']) == kb_id), None)
    assert item is not None and item['latest_version'] == 'v1.0.0' and str(item['latest_release_id']) == r1_id
    assert 'format_type' not in item and 'status' not in item
    print('    /v1/datasets ok, latest_version=v1.0.0')

    print('=== [10] OpenAPI retrieve latest=v1.0.0 ===')
    r = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': marker, 'top_k': 5,
    })
    assert r.get('code') == 0 and r['data']['chunks'], r
    assert r['data']['resolved'][0]['version'] == 'v1.0.0' and r['data']['resolved'][0]['release_id'] == r1_id
    assert all(c['version'] == 'v1.0.0' and isinstance(c['slice_id'], str) for c in r['data']['chunks'])
    assert any(marker in c['content'] or marker in c['context_content'] for c in r['data']['chunks'])
    print('    OpenAPI latest resolved v1.0.0')

    print('=== [11] Draft slice edit must NOT change published v1.0.0 ===')
    ls = web_ok('/api/knowledge/slice/list', {
        'document_id': doc_id, 'dataset_id': kb_id, 'page_size': '20',
    })
    s0 = ls['slices'][0]
    slice_id = str(s0['slice_id'])
    web_ok('/api/knowledge/slice/update', {'slice_id': slice_id, 'raw_text': f'{new_marker} 替换后的草稿内容已修改。\n'})
    deadline = time.time() + 180
    while True:
        ls2 = web_ok('/api/knowledge/slice/list', {
            'document_id': doc_id, 'dataset_id': kb_id, 'page_size': '20',
        })
        cur = next((s for s in ls2['slices'] if str(s['slice_id']) == slice_id), None)
        assert cur is not None
        if cur.get('embedding_ready') is True:
            break
        assert time.time() < deadline, 'draft slice re-embed timeout'
        time.sleep(2.0)
    r_old = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'v1.0.0'}], 'query': marker, 'top_k': 5,
    })
    assert r_old.get('code') == 0 and r_old['data']['chunks']
    assert all(c['version'] == 'v1.0.0' for c in r_old['data']['chunks'])
    assert all(new_marker not in c['content'] for c in r_old['data']['chunks'])
    print('    published v1.0.0 snapshot unchanged after draft edit')

    print('=== [12] Publish v1.0.1 -> latest switches, explicit v1.0.0 pinned ===')
    cr2 = web_ok('/api/knowledge/release/create', {'dataset_id': kb_id, 'version': 'v1.0.1'})
    r2_id = str(cr2['release_id'])
    poll_release(kb_id, r2_id)
    r_lat = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': new_marker, 'top_k': 5,
    })
    assert r_lat.get('code') == 0 and r_lat['data']['resolved'][0]['version'] == 'v1.0.1'
    assert r_lat['data']['resolved'][0]['release_id'] == r2_id
    r_pin = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'v1.0.0'}], 'query': marker, 'top_k': 5,
    })
    assert r_pin.get('code') == 0 and r_pin['data']['resolved'][0]['version'] == 'v1.0.0'
    print('    latest -> v1.0.1, explicit v1.0.0 pinned')

    print('=== [13] set_latest to v1.0.0 then revoke -> fallback latest=v1.0.1 ===')
    web_ok('/api/knowledge/release/set_latest', {'dataset_id': kb_id, 'release_id': r1_id})
    r_before = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': marker, 'top_k': 5,
    })
    assert r_before.get('code') == 0 and r_before['data']['resolved'][0]['version'] == 'v1.0.0'
    web_ok('/api/knowledge/release/revoke', {'dataset_id': kb_id, 'release_id': r1_id, 'reason': 'smoke revoke check'})
    r_rev = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'v1.0.0'}], 'query': marker, 'top_k': 5,
    })
    assert r_rev.get('code') == 105000044, r_rev
    r_after = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': new_marker, 'top_k': 5,
    })
    assert r_after.get('code') == 0 and r_after['data']['resolved'][0]['version'] == 'v1.0.1'
    print('    revoked version blocked with 105000044; latest fell back to v1.0.1')

    print('=== [14] Diff & Purge state rules + OpenAPI draft/dataset_ids negatives ===')
    diff_ok = web_ok('/api/knowledge/release/diff', {
        'dataset_id': kb_id, 'base_release_id': r2_id, 'target_release_id': '0',
    })
    assert isinstance(diff_ok['summary']['added_count'], int)
    _, both0 = req('POST', '/api/knowledge/release/diff', {
        'dataset_id': kb_id, 'base_release_id': '0', 'target_release_id': '0',
    }, expect_http=200)
    assert both0.get('code') == 105000000, both0
    web_ok('/api/knowledge/release/purge', {'dataset_id': kb_id, 'release_id': r1_id, 'confirm_in_use': False})
    _, purged_diff = req('POST', '/api/knowledge/release/diff', {
        'dataset_id': kb_id, 'base_release_id': r1_id, 'target_release_id': r2_id,
    }, expect_http=200)
    assert purged_diff.get('code') == 105000044, purged_diff
    r_draft = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'draft'}], 'query': new_marker,
    })
    assert r_draft.get('code') == 105000045, r_draft
    r_legacy = oa_body('/v1/datasets/retrieve', {'dataset_ids': [kb_id], 'query': new_marker})
    assert r_legacy.get('code') == 105000000, r_legacy
    print('    diff/purge/draft/dataset_ids negative codes all match')

    print('=== [15] Disable (status=3) -> 105000038 & hidden from list -> Enable (status=1) recovers ===')
    web_ok('/api/knowledge/update', {
        'dataset_id': kb_id, 'name': kb_name, 'icon_uri': '',
        'description': 'unified smoke', 'status': 3,
    })
    r_dis = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': new_marker,
    })
    assert r_dis.get('code') == 105000038 and r_dis.get('msg') == 'knowledge is disabled', r_dis
    _, dl_dis = req('GET', '/v1/datasets?page_num=1&page_size=100', token=API_KEY, expect_http=200)
    assert all(str(x['dataset_id']) != kb_id for x in dl_dis['data']['dataset_list'])
    web_ok('/api/knowledge/update', {
        'dataset_id': kb_id, 'name': kb_name, 'icon_uri': '',
        'description': 'unified smoke', 'status': 1,
    })
    r_en = oa_body('/v1/datasets/retrieve', {
        'datasets': [{'dataset_id': kb_id, 'version': 'latest'}], 'query': new_marker, 'top_k': 5,
    })
    assert r_en.get('code') == 0 and r_en['data']['resolved'][0]['version'] == 'v1.0.1'
    print('    Disable/Enable cycle verified (msg exact "knowledge is disabled")')

    print('ALL_SMOKE_CHECKS_PASSED')
finally:
    # Best-effort cleanup of smoke-created resources (never masks assertion failures above)
    try:
        if kb_id:
            req('POST', '/api/knowledge/delete', {'dataset_id': kb_id}, expect_http=200)
    except Exception as ce:
        print(f'[cleanup warn] delete dataset failed: {ce}')
    try:
        if api_key_id:
            req('DELETE', '/api/admin/api_keys/' + api_key_id, None, expect_http=200)
    except Exception as ce:
        print(f'[cleanup warn] delete api key failed: {ce}')
PYEOF

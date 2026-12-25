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
REPO="${REPO:-/path/to/newcoze}"
cd "$REPO/backend"

# 1. 纯测试包（普通 go test 即可；已在远端逐包跑通）
go test -count=1 -v ./domain/knowledge/service/ -run '^Test(ComputeManifestHashGolden|NeighborContextAndBoundary|BuildDraftSliceFieldsHashIndependentOfContext|NormalizeKnowledgeChunkingAndSemver|ParseProfileConfigJSONAndHash|ReplaceImageKeysWithSignerKeepsTosKey|RRF1BasedSumScoreWritebackDeterministic|DeterministicOutboxErrSet|PackResultsFieldsAndOrder|GateCaseHitStats)$'
go test -count=1 -v ./domain/workflow/internal/knowledgeref/ -run 'Test'
go test -count=1 -v ./domain/user/service/ -run 'TestCreateSpaceAddsCreatorAsEditor'
go test -count=1 -v ./application/workflow/ -run 'TestCollectCanvasSpaceRefIDsNarrowsDatasetParam'
go test -count=1 -v ./application/knowledge/ -run 'TestConvertorMappingsClean'
go test -count=1 -v ./domain/workflow/service/ -run 'TestRewriteLockedCanvas|TestLockKnowledgeRefsSelectorRules'

# 2. builtin parser 整包测试（含 7.2.5 新增测试）
go test -count=1 ./infra/document/parser/impl/builtin/

# 3. 含 mockey 的包：必须带 -gcflags='all=-N -l'
go test -gcflags='all=-N -l' -count=1 ./domain/workflow/internal/nodes/knowledge/
go test -gcflags='all=-N -l' -count=1 ./domain/workflow/internal/nodes/llm/
go test -gcflags='all=-N -l' -count=1 ./api/router/newcoze/ -run 'TestOpenAPI'
go test -gcflags='all=-N -l' -count=1 ./api/handler/newcoze/ -run 'TestOpenAPIV1'

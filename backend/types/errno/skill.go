/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package errno

import "github.com/newcoze/newcoze/backend/pkg/errorx/code"

const (
	ErrSkillInvalidParamCode = 109100001
	ErrSkillNotFoundCode     = 109100002
	ErrSkillInUseCode        = 109100003
	ErrSkillConflictCode     = 109100004
	ErrSkillExecFailedCode   = 109100005
)

func init() {
	code.Register(ErrSkillInvalidParamCode, "invalid skill parameter: {msg}", code.WithAffectStability(false))
	code.Register(ErrSkillNotFoundCode, "skill not found: {msg}", code.WithAffectStability(false))
	code.Register(ErrSkillInUseCode, "skill is still referenced by workflows", code.WithAffectStability(false))
	code.Register(ErrSkillConflictCode, "skill conflict: {msg}", code.WithAffectStability(false))
	code.Register(ErrSkillExecFailedCode, "skill execution failed: {msg}", code.WithAffectStability(false))
}

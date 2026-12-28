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
	ErrFileBoxInvalidParamCode  = 109200001
	ErrFileBoxNotFoundCode      = 109200002
	ErrFileBoxInUseCode         = 109200003
	ErrFileBoxConflictCode      = 109200004
	ErrFileBoxQuotaExceededCode = 109200005
)

func init() {
	code.Register(ErrFileBoxInvalidParamCode, "invalid filebox parameter: {msg}", code.WithAffectStability(false))
	code.Register(ErrFileBoxNotFoundCode, "filebox not found: {msg}", code.WithAffectStability(false))
	code.Register(ErrFileBoxInUseCode, "filebox is still referenced by workflows", code.WithAffectStability(false))
	code.Register(ErrFileBoxConflictCode, "filebox conflict: {msg}", code.WithAffectStability(false))
	code.Register(ErrFileBoxQuotaExceededCode, "filebox quota exceeded: {msg}", code.WithAffectStability(false))
}

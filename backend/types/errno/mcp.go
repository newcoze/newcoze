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
	ErrMCPInvalidParamCode = 109000001
	ErrMCPNotFoundCode     = 109000002
	ErrMCPInUseCode        = 109000003
	ErrMCPExecFailedCode   = 109000004
)

func init() {
	code.Register(ErrMCPInvalidParamCode, "invalid mcp parameter: {msg}", code.WithAffectStability(false))
	code.Register(ErrMCPNotFoundCode, "mcp resource not found: {msg}", code.WithAffectStability(false))
	code.Register(ErrMCPInUseCode, "mcp resource is still referenced by workflows", code.WithAffectStability(false))
	code.Register(ErrMCPExecFailedCode, "mcp execution failed: {msg}", code.WithAffectStability(false))
}

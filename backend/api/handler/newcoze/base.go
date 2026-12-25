/*
 * Copyright 2025 coze-dev Authors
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

package newcoze

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/api/internal/httputil"
)

func invalidParamRequestResponse(c *app.RequestContext, errMsg string) {
	httputil.BadRequest(c, errMsg)
}

func internalServerErrorResponse(ctx context.Context, c *app.RequestContext, err error) {
	httputil.InternalError(ctx, c, err)
}

// describeJSONError rewrites a JSON decoding error into a short description
// that is safe to return through a public API.
//
// The decoder of the HTTP framework reports internal Go type names and a
// fragment of the request body, e.g.
//
//	Mismatch type workflow.OpenAPIChatMessage with value string "at index 37: ..."
//
// Both are implementation details that must not be handed out to API clients.
// The body is decoded once more with encoding/json to obtain a precise and
// safe description of the offending parameter; if that is not possible the
// framework error is stripped of its payload fragment.
func describeJSONError(body []byte, dst any, bindErr error) string {
	if len(bytes.TrimSpace(body)) > 0 && dst != nil {
		dstVal := reflect.ValueOf(dst)
		if dstVal.Kind() == reflect.Pointer && !dstVal.IsNil() {
			probe := reflect.New(dstVal.Type().Elem()).Interface()
			if err := json.Unmarshal(body, probe); err != nil {
				var typeErr *json.UnmarshalTypeError
				if errors.As(err, &typeErr) {
					field := typeErr.Field
					if field == "" {
						field = "body"
					}
					return fmt.Sprintf("invalid parameter %q: expected %s", field, jsonTypeName(typeErr.Type))
				}
				var syntaxErr *json.SyntaxError
				if errors.As(err, &syntaxErr) {
					return fmt.Sprintf("invalid request body: malformed JSON at position %d", syntaxErr.Offset)
				}
			}
		}
	}

	if bindErr == nil {
		return "invalid request body"
	}
	msg := strings.TrimSpace(bindErr.Error())
	if strings.HasPrefix(msg, "Mismatch type") {
		return "invalid request body: parameter type mismatch"
	}
	if idx := strings.Index(msg, " at index "); idx > 0 {
		msg = msg[:idx]
	}
	msg = strings.TrimSpace(strings.Trim(msg, `"`))
	if msg == "" {
		return "invalid request body"
	}
	return "invalid request body: " + msg
}

// jsonTypeName maps a Go type onto the JSON type name that API clients expect.
func jsonTypeName(t reflect.Type) string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return "value"
	}
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Map, reflect.Struct:
		return "object"
	default:
		return "value"
	}
}

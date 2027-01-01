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

package mcpserver

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// InvalidParamsError marks client-supplied argument errors (mapped to compact INVALID_PARAMS JSON).
type InvalidParamsError struct {
	Msg string
}

func NewInvalidParamsError(msg string) *InvalidParamsError {
	msg = strings.Join(strings.Fields(msg), " ")
	if msg == "" {
		msg = "invalid parameters"
	}
	return &InvalidParamsError{Msg: msg}
}

func (e *InvalidParamsError) Error() string { return e.Message() }

func (e *InvalidParamsError) Message() string {
	if e == nil || e.Msg == "" {
		return "invalid parameters"
	}
	return e.Msg
}

func typeError(field, expected string) error {
	return NewInvalidParamsError(fmt.Sprintf("参数 %s 类型错误，应为 %s", field, expected))
}

// UnwrapID strips a leading "id:" prefix (same convention as the Python bridge).
func UnwrapID(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "id:") {
		return strings.TrimSpace(value[3:])
	}
	return value
}

// RequiredString extracts a required non-empty string field.
func RequiredString(args map[string]any, field string) (string, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return "", NewInvalidParamsError(fmt.Sprintf("缺少必填参数 %s", field))
	}
	s, ok := raw.(string)
	if !ok {
		return "", typeError(field, "string")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", NewInvalidParamsError(fmt.Sprintf("参数 %s 不能为空", field))
	}
	return s, nil
}

// OptionalString extracts an optional string field (absent or JSON null -> fallback).
func OptionalString(args map[string]any, field, fallback string) (string, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return fallback, nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", typeError(field, "string")
	}
	return s, nil
}

// OptionalBool extracts an optional boolean field (absent or JSON null -> fallback).
func OptionalBool(args map[string]any, field string, fallback bool) (bool, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return fallback, nil
	}
	b, ok := raw.(bool)
	if !ok {
		return false, typeError(field, "boolean")
	}
	return b, nil
}

// OptionalInt extracts an optional strict integer field (rejects fractional numbers and strings).
func OptionalInt(args map[string]any, field string, fallback int64) (int64, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return fallback, nil
	}
	switch v := raw.(type) {
	case json.Number:
		n, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			return 0, typeError(field, "integer")
		}
		return n, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int64:
		return v, nil
	default:
		return 0, typeError(field, "integer")
	}
}

// OptionalFloat extracts an optional strict numeric field (rejects strings).
func OptionalFloat(args map[string]any, field string, fallback float64) (float64, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return fallback, nil
	}
	switch v := raw.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(v.String(), 64)
		if err != nil {
			return 0, typeError(field, "number")
		}
		return f, nil
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	default:
		return 0, typeError(field, "number")
	}
}

// OptionalObject extracts an optional object field (absent or JSON null -> nil).
func OptionalObject(args map[string]any, field string) (map[string]any, error) {
	raw, ok := args[field]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, typeError(field, "object")
	}
	return m, nil
}

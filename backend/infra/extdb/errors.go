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

package extdb

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
)

// ErrorKind classifies external database failures into four safe categories.
type ErrorKind string

const (
	ErrKindUnavailable    ErrorKind = "DB_UNAVAILABLE"
	ErrKindTimeout        ErrorKind = "DB_TIMEOUT"
	ErrKindObjectNotFound ErrorKind = "DB_OBJECT_NOT_FOUND"
	ErrKindExecFailed     ErrorKind = "DB_EXEC_FAILED"
)

var (
	ErrDBUnavailable    = errors.New("external database unavailable")
	ErrDBTimeout        = errors.New("external database timeout")
	ErrDBObjectNotFound = errors.New("external database table or column not found")
	ErrDBExecFailed     = errors.New("external database execution failed")
)

// Error is a classified, redacted external database error.
type Error struct {
	Kind    ErrorKind
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return fmt.Sprintf("[%s] %s", e.Kind, e.Message)
	}
	return string(e.Kind)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	switch e.Kind {
	case ErrKindUnavailable:
		return ErrDBUnavailable
	case ErrKindTimeout:
		return ErrDBTimeout
	case ErrKindObjectNotFound:
		return ErrDBObjectNotFound
	default:
		return ErrDBExecFailed
	}
}

// NewClassifiedError creates a classified Error with redacted message.
func NewClassifiedError(kind ErrorKind, msg string, secrets ...string) *Error {
	return &Error{
		Kind:    kind,
		Message: SanitizeErrMsg(msg, secrets...),
	}
}

// ClassifyErr maps any driver/network/context error into a classified, sanitized *Error.
func ClassifyErr(dialect Dialect, err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	var ce *Error
	if errors.As(err, &ce) {
		return &Error{
			Kind:    ce.Kind,
			Message: SanitizeErrMsg(ce.Message, secrets...),
			Cause:   ce.Cause,
		}
	}

	rawMsg := err.Error()
	lower := strings.ToLower(rawMsg)

	switch {
	case errors.Is(err, context.DeadlineExceeded),
		strings.Contains(lower, "deadline exceeded"),
		strings.Contains(lower, "statement timeout"),
		strings.Contains(lower, "canceling statement due to statement timeout"),
		strings.Contains(lower, "max_execution_time"),
		strings.Contains(lower, "ora-01013"),
		strings.Contains(lower, "query execution was interrupted"):
		return &Error{
			Kind:    ErrKindTimeout,
			Message: SanitizeErrMsg(rawMsg, secrets...),
			Cause:   err,
		}
	case isNetOrUnavailableErr(err, lower):
		return &Error{
			Kind:    ErrKindUnavailable,
			Message: SanitizeErrMsg(rawMsg, secrets...),
			Cause:   err,
		}
	case dialect != nil && dialect.IsObjectNotFoundErr(err):
		return &Error{
			Kind:    ErrKindObjectNotFound,
			Message: SanitizeErrMsg(rawMsg, secrets...),
			Cause:   err,
		}
	default:
		return &Error{
			Kind:    ErrKindExecFailed,
			Message: SanitizeErrMsg(rawMsg, secrets...),
			Cause:   err,
		}
	}
}

func isNetOrUnavailableErr(err error, lower string) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if errors.Is(err, ErrDBUnavailable) {
		return true
	}
	for _, kw := range []string{
		"ssrf protection blocked",
		"connection refused",
		"connection reset",
		"broken pipe",
		"no such host",
		"network is unreachable",
		"i/o timeout",
		"dial tcp",
		"eof",
		"circuit breaker open",
		"access denied",
		"password authentication failed",
		"login failed",
		"ora-01017",
		"ora-12541",
		"ora-12514",
	} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// SanitizeErrMsg removes known secrets, DSNs, and password fragments from error strings.
func SanitizeErrMsg(msg string, secrets ...string) string {
	out := msg
	for _, s := range secrets {
		if len(s) > 0 {
			out = strings.ReplaceAll(out, s, "***")
		}
	}
	// Strip common DSN user:pass@ patterns.
	for _, scheme := range []string{"postgres://", "postgresql://", "mysql://", "sqlserver://", "oracle://"} {
		if idx := strings.Index(strings.ToLower(out), scheme); idx >= 0 {
			rest := out[idx+len(scheme):]
			if at := strings.IndexByte(rest, '@'); at > 0 {
				out = out[:idx+len(scheme)] + "***@" + rest[at+1:]
			}
		}
	}
	for _, kw := range []string{"password=", "pwd=", "pass="} {
		lower := strings.ToLower(out)
		start := 0
		for {
			idx := strings.Index(lower[start:], kw)
			if idx < 0 {
				break
			}
			pos := start + idx + len(kw)
			end := pos
			for end < len(out) && out[end] != ' ' && out[end] != ';' && out[end] != '&' && out[end] != ',' && out[end] != '\'' && out[end] != '"' {
				end++
			}
			out = out[:pos] + "***" + out[end:]
			lower = strings.ToLower(out)
			start = pos + 3
		}
	}
	if len(out) > 512 {
		out = out[:512] + "..."
	}
	return out
}

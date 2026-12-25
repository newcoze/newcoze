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
	"fmt"
	"time"
)

const DefaultExecTimeout = 30 * time.Second

// Protect executes fn inside a bounded timeout and panic-recovery sandbox.
// Any panic or error is converted to a classified, sanitized *Error so workflow
// execution never crashes and credentials are never leaked.
func Protect[T any](ctx context.Context, dialect Dialect, secrets []string, fn func(ctx context.Context) (T, error)) (res T, err error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultExecTimeout)
		defer cancel()
	}

	defer func() {
		if r := recover(); r != nil {
			err = NewClassifiedError(ErrKindExecFailed, fmt.Sprintf("database driver panic: %v", r), secrets...)
		}
	}()

	res, err = fn(ctx)
	if err != nil {
		err = ClassifyErr(dialect, err, secrets...)
	}
	return res, err
}

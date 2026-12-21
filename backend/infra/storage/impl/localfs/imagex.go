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

package localfs

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
	"github.com/newcoze/newcoze/backend/types/consts"
)

// NewStorageImagex exposes the localfs storage as an imagex.ImageX.
func NewStorageImagex(ctx context.Context) (imagex.ImageX, error) {
	f := currentFS()
	if f == nil {
		if _, err := New(ctx, "", "", ""); err != nil {
			return nil, err
		}
		f = currentFS()
	}
	if f == nil {
		return nil, fmt.Errorf("[localfs] imagex init failed: storage is not configured")
	}
	return f, nil
}

func (f *LocalFS) GetUploadHost(ctx context.Context) string {
	currentHost, ok := ctxcache.Get[string](ctx, consts.HostKeyInCtx)
	if !ok {
		return ""
	}
	return currentHost + consts.ApplyUploadActionURI
}

func (f *LocalFS) GetServerID() string { return "" }

func (f *LocalFS) GetUploadAuth(ctx context.Context, opt ...imagex.UploadAuthOpt) (*imagex.SecurityToken, error) {
	scheme := f.uploadHTTPScheme
	if scheme == "" {
		scheme = strings.ToLower(os.Getenv(consts.StorageUploadHTTPScheme))
	}
	if scheme == "" {
		scheme = "http"
	}
	return &imagex.SecurityToken{
		ExpiredTime: time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"),
		CurrentTime: time.Now().Format("2006-01-02 15:04:05"),
		HostScheme:  scheme,
	}, nil
}

func (f *LocalFS) GetUploadAuthWithExpire(ctx context.Context, expire time.Duration, opt ...imagex.UploadAuthOpt) (*imagex.SecurityToken, error) {
	return nil, nil
}

func (f *LocalFS) GetResourceURL(ctx context.Context, uri string, opts ...imagex.GetResourceOpt) (*imagex.ResourceURL, error) {
	u, err := f.GetObjectUrl(ctx, uri)
	if err != nil {
		return nil, err
	}
	return &imagex.ResourceURL{URL: u}, nil
}

func (f *LocalFS) Upload(ctx context.Context, data []byte, opts ...imagex.UploadAuthOpt) (*imagex.UploadResult, error) {
	return nil, nil
}

var _ imagex.ImageX = (*LocalFS)(nil)

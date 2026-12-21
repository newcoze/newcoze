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

package impl

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/infra/storage/impl/localfs"
	"github.com/newcoze/newcoze/backend/infra/storage/impl/s3"
	"github.com/newcoze/newcoze/backend/pkg/envkey"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const (
	StorageTypeLocalFS = "localfs"
	StorageTypeS3      = "s3"
)

// BackendConfig describes the active object storage backend.
// Only two clean modes exist: localfs and S3-compatible (AWS/OSS/MinIO/R2/TOS).
type BackendConfig struct {
	Type             string `json:"type"` // "localfs" | "s3"
	UploadHTTPScheme string `json:"upload_http_scheme"`

	// localfs options
	LocalFSRoot      string `json:"localfs_root"`
	LocalFSURLBase   string `json:"localfs_url_base"`
	LocalFSURLSecret string `json:"localfs_url_secret"`

	// S3-compatible options
	S3Endpoint        string `json:"s3_endpoint"`
	S3Region          string `json:"s3_region"`
	S3Bucket          string `json:"s3_bucket"`
	S3AccessKey       string `json:"s3_access_key"`
	S3SecretKey       string `json:"s3_secret_key"`
	S3ForcePathStyle  bool   `json:"s3_force_path_style"`
	S3SkipBucketCheck bool   `json:"s3_skip_bucket_check"`
}

// BackendConfigFromEnv loads the bootstrap fallback storage config from env vars.
func BackendConfigFromEnv() BackendConfig {
	t := strings.ToLower(strings.TrimSpace(os.Getenv(consts.StorageType)))
	if t == "" || t == "local" {
		t = StorageTypeLocalFS
	}
	if t == "oss" || t == "minio" || t == "tos" {
		t = StorageTypeS3
	}
	scheme := strings.ToLower(strings.TrimSpace(os.Getenv(consts.StorageUploadHTTPScheme)))
	if scheme == "" {
		scheme = "http"
	}
	return BackendConfig{
		Type:              t,
		UploadHTTPScheme:  scheme,
		LocalFSRoot:       strings.TrimSpace(os.Getenv("LOCALFS_ROOT")),
		LocalFSURLBase:    strings.TrimSpace(os.Getenv("LOCALFS_URL_BASE")),
		LocalFSURLSecret:  strings.TrimSpace(os.Getenv("LOCALFS_URL_SECRET")),
		S3Endpoint:        strings.TrimSpace(os.Getenv(consts.S3Endpoint)),
		S3Region:          strings.TrimSpace(os.Getenv(consts.S3Region)),
		S3Bucket:          strings.TrimSpace(os.Getenv(consts.StorageBucket)),
		S3AccessKey:       strings.TrimSpace(os.Getenv(consts.S3AccessKey)),
		S3SecretKey:       strings.TrimSpace(os.Getenv(consts.S3SecretKey)),
		S3ForcePathStyle:  envkey.GetBoolD("S3_FORCE_PATH_STYLE", false),
		S3SkipBucketCheck: envkey.GetBoolD("S3_SKIP_BUCKET_CHECK", false),
	}
}

type backendBundle interface {
	storage.Storage
	imagex.ImageX
}

// DynamicStorage wraps a single unified storage + imagex backend behind an atomic pointer
// so admin configuration changes hot-reload without restarting or duplicating S3 clients.
type DynamicStorage struct {
	current atomic.Pointer[backendBundle]
	local   atomic.Pointer[localfs.LocalFS]
}

var (
	_ storage.Storage = (*DynamicStorage)(nil)
	_ imagex.ImageX   = (*DynamicStorage)(nil)

	defaultDynamic atomic.Pointer[DynamicStorage]
)

// NewDynamic constructs a DynamicStorage initialized from cfg.
func NewDynamic(ctx context.Context, cfg BackendConfig) (*DynamicStorage, error) {
	d := &DynamicStorage{}
	if err := d.Apply(ctx, cfg, false); err != nil {
		return nil, err
	}
	defaultDynamic.Store(d)
	return d, nil
}

// DefaultDynamic returns the active process-wide DynamicStorage instance.
func DefaultDynamic() *DynamicStorage {
	return defaultDynamic.Load()
}

// ServeSignedFile routes /api/static/*filepath to the active localfs instance.
func ServeSignedFile(ctx context.Context, c *app.RequestContext) {
	d := defaultDynamic.Load()
	if d == nil {
		c.JSON(http.StatusNotFound, map[string]any{"code": 404, "msg": "storage not configured"})
		return
	}
	d.ServeSignedFile(ctx, c)
}

func (d *DynamicStorage) ServeSignedFile(ctx context.Context, c *app.RequestContext) {
	lf := d.local.Load()
	if lf == nil {
		c.JSON(http.StatusNotFound, map[string]any{"code": 404, "msg": "localfs storage not active"})
		return
	}
	lf.ServeSignedFile(ctx, c)
}

// BuildBackend validates cfg and constructs a concrete backend (Storage + ImageX).
func BuildBackend(ctx context.Context, cfg BackendConfig) (backendBundle, *localfs.LocalFS, error) {
	t := strings.ToLower(strings.TrimSpace(cfg.Type))
	if t == "" {
		t = StorageTypeLocalFS
	}
	switch t {
	case StorageTypeLocalFS:
		lf, err := localfs.NewTyped(ctx, cfg.LocalFSRoot, cfg.LocalFSURLSecret, cfg.LocalFSURLBase, cfg.UploadHTTPScheme)
		if err != nil {
			return nil, nil, err
		}
		return lf, lf, nil
	case StorageTypeS3:
		cli, err := s3.NewWithConfig(ctx, s3.ClientConfig{
			AccessKey:        cfg.S3AccessKey,
			SecretKey:        cfg.S3SecretKey,
			Bucket:           cfg.S3Bucket,
			Endpoint:         cfg.S3Endpoint,
			Region:           cfg.S3Region,
			ForcePathStyle:   cfg.S3ForcePathStyle,
			SkipBucketCheck:  cfg.S3SkipBucketCheck,
			UploadHTTPScheme: cfg.UploadHTTPScheme,
		})
		if err != nil {
			return nil, nil, err
		}
		return cli, nil, nil
	default:
		return nil, nil, fmt.Errorf("unsupported storage type: %q (expected %q or %q)", cfg.Type, StorageTypeLocalFS, StorageTypeS3)
	}
}

// TestBackend validates cfg by performing Put -> Get -> Delete of a transient probe object.
func TestBackend(ctx context.Context, cfg BackendConfig) error {
	tctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, _, err := BuildBackend(tctx, cfg)
	if err != nil {
		return err
	}
	probeKey := fmt.Sprintf("_health/probe-%d.txt", time.Now().UnixNano())
	payload := []byte("newcoze-storage-probe")
	if err := b.PutObject(tctx, probeKey, payload); err != nil {
		return fmt.Errorf("put probe failed: %w", err)
	}
	defer func() {
		if delErr := b.DeleteObject(context.Background(), probeKey); delErr != nil {
			logs.Warnf("[storage] cleanup probe %s failed: %v", probeKey, delErr)
		}
	}()
	got, err := b.GetObject(tctx, probeKey)
	if err != nil {
		return fmt.Errorf("get probe failed: %w", err)
	}
	if string(got) != string(payload) {
		return fmt.Errorf("probe content mismatch")
	}
	return nil
}

// Apply builds the new backend, optionally seeds built-in default icons into it,
// and atomically swaps traffic over. Existing files are NOT migrated.
func (d *DynamicStorage) Apply(ctx context.Context, cfg BackendConfig, seedDefaults bool) error {
	b, lf, err := BuildBackend(ctx, cfg)
	if err != nil {
		return err
	}
	if seedDefaults {
		if seedErr := SeedDefaultAssets(ctx, b); seedErr != nil {
			logs.CtxWarnf(ctx, "[storage] seed default assets on switch failed: %v", seedErr)
		}
	}
	d.current.Store(&b)
	d.local.Store(lf)
	return nil
}

func (d *DynamicStorage) get() backendBundle {
	p := d.current.Load()
	if p == nil {
		return nil
	}
	return *p
}

func (d *DynamicStorage) PutObject(ctx context.Context, objectKey string, content []byte, opts ...storage.PutOptFn) error {
	return d.get().PutObject(ctx, objectKey, content, opts...)
}

func (d *DynamicStorage) PutObjectWithReader(ctx context.Context, objectKey string, content io.Reader, opts ...storage.PutOptFn) error {
	return d.get().PutObjectWithReader(ctx, objectKey, content, opts...)
}

func (d *DynamicStorage) GetObject(ctx context.Context, objectKey string) ([]byte, error) {
	return d.get().GetObject(ctx, objectKey)
}

func (d *DynamicStorage) DeleteObject(ctx context.Context, objectKey string) error {
	return d.get().DeleteObject(ctx, objectKey)
}

func (d *DynamicStorage) GetObjectUrl(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (string, error) {
	return d.get().GetObjectUrl(ctx, objectKey, opts...)
}

func (d *DynamicStorage) HeadObject(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (*storage.FileInfo, error) {
	return d.get().HeadObject(ctx, objectKey, opts...)
}

func (d *DynamicStorage) ListAllObjects(ctx context.Context, prefix string, opts ...storage.GetOptFn) ([]*storage.FileInfo, error) {
	return d.get().ListAllObjects(ctx, prefix, opts...)
}

func (d *DynamicStorage) ListObjectsPaginated(ctx context.Context, input *storage.ListObjectsPaginatedInput, opts ...storage.GetOptFn) (*storage.ListObjectsPaginatedOutput, error) {
	return d.get().ListObjectsPaginated(ctx, input, opts...)
}

func (d *DynamicStorage) GetUploadHost(ctx context.Context) string {
	return d.get().GetUploadHost(ctx)
}

func (d *DynamicStorage) GetServerID() string {
	return d.get().GetServerID()
}

func (d *DynamicStorage) GetUploadAuth(ctx context.Context, opt ...imagex.UploadAuthOpt) (*imagex.SecurityToken, error) {
	return d.get().GetUploadAuth(ctx, opt...)
}

func (d *DynamicStorage) GetUploadAuthWithExpire(ctx context.Context, expire time.Duration, opt ...imagex.UploadAuthOpt) (*imagex.SecurityToken, error) {
	return d.get().GetUploadAuthWithExpire(ctx, expire, opt...)
}

func (d *DynamicStorage) GetResourceURL(ctx context.Context, uri string, opts ...imagex.GetResourceOpt) (*imagex.ResourceURL, error) {
	return d.get().GetResourceURL(ctx, uri, opts...)
}

func (d *DynamicStorage) Upload(ctx context.Context, data []byte, opts ...imagex.UploadAuthOpt) (*imagex.UploadResult, error) {
	return d.get().Upload(ctx, data, opts...)
}

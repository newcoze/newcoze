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

package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/filebox/entity"
	"github.com/newcoze/newcoze/backend/domain/filebox/repository"
	resourcegroup "github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const (
	blobKeyPrefix      = "filebox/blobs/"
	sandboxBlobPurpose = "sandbox_blob_hmac_v1"
	maxZipUploadBytes  = 200 * 1024 * 1024 // 200 MiB compressed archive
	maxZipExtractBytes = 512 * 1024 * 1024 // 512 MiB extracted guard
	maxZipEntryCount   = 1000
	defaultBlobSignTTL = 15 * time.Minute
	defaultFileBoxIcon = "default_icon/default_dataset_icon.png"
)

var slugRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type CreateFileBoxRequest struct {
	SpaceID     int64
	Slug        string
	Name        string
	Description string
	IconURI     string
	QuotaBytes  int64
	CreatorID   int64
}

type UpdateFileBoxRequest struct {
	ID          int64
	SpaceID     int64
	Slug        *string
	Name        *string
	Description *string
	IconURI     *string
	QuotaBytes  *int64
}

type UploadFileItem struct {
	Path    string
	Content []byte
}

type Service interface {
	CreateFileBox(ctx context.Context, req *CreateFileBoxRequest) (*entity.FileBox, error)
	GetFileBox(ctx context.Context, id int64) (*entity.FileBox, error)
	GetFileBoxDetail(ctx context.Context, spaceID, id int64) (*entity.FileBox, error)
	MGetFileBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error)
	ListFileBoxes(ctx context.Context, filter repository.ListFilter) ([]*entity.FileBox, int64, error)
	UpdateFileBox(ctx context.Context, req *UpdateFileBoxRequest) (*entity.FileBox, error)
	DeleteFileBox(ctx context.Context, spaceID, id int64) error

	ListFiles(ctx context.Context, spaceID, boxID int64) ([]*entity.FileBoxEntry, error)
	UploadFiles(ctx context.Context, spaceID, boxID, operatorID int64, items []UploadFileItem) ([]*entity.FileBoxEntry, error)
	ImportZip(ctx context.Context, spaceID, boxID, operatorID int64, targetPrefix string, zipBytes []byte) ([]*entity.FileBoxEntry, error)
	ReadFileBytes(ctx context.Context, spaceID, boxID int64, filePath string) (*entity.FileBoxEntry, []byte, error)
	ReadBlobBySHA256(ctx context.Context, sha256Hex string) ([]byte, error)
	RenamePath(ctx context.Context, spaceID, boxID int64, oldPath, newPath string, isFolder bool) error
	DeletePath(ctx context.Context, spaceID, boxID int64, targetPath string, isFolder bool) error

	ResolveFileBoxForAgent(ctx context.Context, spaceID, boxID int64, subPath string) (*entity.ResolvedFileBox, error)
	ReadEntryBytes(ctx context.Context, entry *entity.FileBoxEntry) ([]byte, error)
}

type serviceImpl struct {
	repo    repository.Repository
	idgen   idgen.IDGenerator
	storage storage.Storage
}

func NewService(db *gorm.DB, idGen idgen.IDGenerator, st storage.Storage) Service {
	return &serviceImpl{
		repo:    repository.New(db),
		idgen:   idGen,
		storage: st,
	}
}

// NormalizeSlug validates and normalizes a FileBox mount slug (used as /workspace/<slug>).
func NormalizeSlug(raw, fallbackName string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		s = slugifyName(fallbackName)
	}
	if !slugRegex.MatchString(s) {
		return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg",
			"目录标识 (slug) 仅支持小写字母、数字、连字符(-)与下划线(_)，且须以字母或数字开头（1-64字符）"))
	}
	return s, nil
}

func slugifyName(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if r == '-' || r == '_' || r == ' ' {
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		out = fmt.Sprintf("files-%d", time.Now().Unix()%100000)
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

// NormalizeFilePath validates and cleans a relative POSIX path inside a FileBox.
func NormalizeFilePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件路径不能为空"))
	}
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, "\\") {
		return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件路径包含非法字符"))
	}
	raw = strings.TrimPrefix(raw, "/")
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "不允许使用非法相对路径"))
	}
	if len(cleaned) > 500 {
		return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件路径过长"))
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件路径格式非法"))
		}
	}
	return cleaned, nil
}

// NormalizeSubPath validates an optional directory prefix filter for Agent bindings.
func NormalizeSubPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "/")
	if raw == "" {
		return "", nil
	}
	return NormalizeFilePath(raw)
}

func detectContentTypeAndText(filePath string, data []byte) (string, bool) {
	ext := strings.ToLower(filepath.Ext(filePath))
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		if len(data) > 0 {
			ct = http.DetectContentType(data)
		} else {
			ct = "text/plain; charset=utf-8"
		}
	}
	if semi := strings.Index(ct, ";"); semi > 0 {
		ct = strings.TrimSpace(ct[:semi])
	}
	isText := isLikelyText(ext, ct, data)
	return ct, isText
}

func isLikelyText(ext, ct string, data []byte) bool {
	switch ext {
	case ".txt", ".md", ".markdown", ".json", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf",
		".csv", ".tsv", ".xml", ".html", ".htm", ".css", ".js", ".mjs", ".ts", ".tsx", ".jsx",
		".py", ".go", ".java", ".c", ".cpp", ".h", ".rs", ".sh", ".sql", ".log", ".env":
		return true
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".pdf", ".zip", ".gz", ".tar",
		".xlsx", ".xls", ".docx", ".doc", ".pptx", ".ppt", ".mp3", ".mp4", ".wav", ".wasm", ".bin":
		return false
	}
	if strings.HasPrefix(ct, "text/") || ct == "application/json" || ct == "application/xml" || ct == "application/javascript" {
		return true
	}
	if len(data) == 0 {
		return true
	}
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return false
	}
	return utf8.Valid(sample)
}

func (s *serviceImpl) CreateFileBox(ctx context.Context, req *CreateFileBoxRequest) (*entity.FileBox, error) {
	if req == nil || req.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 255 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件库名称长度须在 1-255 字符之间"))
	}
	slug, err := NormalizeSlug(req.Slug, name)
	if err != nil {
		return nil, err
	}
	if existing, err := s.repo.GetBoxBySlug(ctx, req.SpaceID, slug); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, errorx.New(errno.ErrFileBoxConflictCode, errorx.KV("msg", fmt.Sprintf("目录标识 %q 在当前工作空间中已存在", slug)))
	}

	quota := req.QuotaBytes
	if quota <= 0 {
		quota = entity.DefaultQuotaBytes
	}
	if quota > entity.MaxQuotaBytes {
		quota = entity.MaxQuotaBytes
	}
	iconURI := strings.TrimSpace(req.IconURI)
	if iconURI == "" {
		iconURI = defaultFileBoxIcon
	}

	id, err := s.idgen.GenID(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	box := &entity.FileBox{
		ID:          id,
		SpaceID:     req.SpaceID,
		Slug:        slug,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		IconURI:     iconURI,
		QuotaBytes:  quota,
		UsedBytes:   0,
		FileCount:   0,
		CreatorID:   req.CreatorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.CreateBox(ctx, box); err != nil {
		return nil, err
	}
	return box, nil
}

func (s *serviceImpl) GetFileBox(ctx context.Context, id int64) (*entity.FileBox, error) {
	return s.repo.GetBox(ctx, id)
}

func (s *serviceImpl) GetFileBoxDetail(ctx context.Context, spaceID, id int64) (*entity.FileBox, error) {
	box, err := s.requireBoxInSpace(ctx, spaceID, id)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.ListEntries(ctx, box.ID)
	if err != nil {
		return nil, err
	}
	box.Entries = entries
	return box, nil
}

func (s *serviceImpl) MGetFileBoxes(ctx context.Context, ids []int64) ([]*entity.FileBox, error) {
	return s.repo.MGetBoxes(ctx, ids)
}

func (s *serviceImpl) ListFileBoxes(ctx context.Context, filter repository.ListFilter) ([]*entity.FileBox, int64, error) {
	return s.repo.ListBoxes(ctx, filter)
}

func (s *serviceImpl) UpdateFileBox(ctx context.Context, req *UpdateFileBoxRequest) (*entity.FileBox, error) {
	if req == nil || req.SpaceID <= 0 || req.ID <= 0 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "invalid update request"))
	}
	box, err := s.requireBoxInSpace(ctx, req.SpaceID, req.ID)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 255 {
			return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "文件库名称不能为空且不超过 255 字符"))
		}
		box.Name = name
	}
	if req.Slug != nil {
		nextSlug, err := NormalizeSlug(*req.Slug, box.Name)
		if err != nil {
			return nil, err
		}
		if nextSlug != box.Slug {
			if existing, err := s.repo.GetBoxBySlug(ctx, req.SpaceID, nextSlug); err != nil {
				return nil, err
			} else if existing != nil && existing.ID != box.ID {
				return nil, errorx.New(errno.ErrFileBoxConflictCode, errorx.KV("msg", fmt.Sprintf("目录标识 %q 已被占用", nextSlug)))
			}
			box.Slug = nextSlug
		}
	}
	if req.Description != nil {
		box.Description = strings.TrimSpace(*req.Description)
	}
	if req.IconURI != nil && strings.TrimSpace(*req.IconURI) != "" {
		box.IconURI = strings.TrimSpace(*req.IconURI)
	}
	if req.QuotaBytes != nil && *req.QuotaBytes > 0 {
		q := *req.QuotaBytes
		if q > entity.MaxQuotaBytes {
			q = entity.MaxQuotaBytes
		}
		if q < box.UsedBytes {
			return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg", "配额不能小于当前已用空间"))
		}
		box.QuotaBytes = q
	}
	box.UpdatedAt = time.Now().UnixMilli()
	if err := s.repo.UpdateBox(ctx, box); err != nil {
		return nil, err
	}
	return box, nil
}

func (s *serviceImpl) DeleteFileBox(ctx context.Context, spaceID, id int64) error {
	box, err := s.requireBoxInSpace(ctx, spaceID, id)
	if err != nil {
		return err
	}
	if wfSVC := crossworkflow.DefaultSVC(); wfSVC != nil {
		refs, err := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefFileBox, box.ID)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return &entity.ResourceInUseError{ReferencingWorkflows: refs}
		}
	}
	if err := s.repo.SoftDeleteBox(ctx, box.ID); err != nil {
		return err
	}
	if st := star.Default(); st != nil {
		_ = st.Delete(ctx, spaceID, star.ResTypeFileBox, box.ID)
	}
	if grp := resourcegroup.Default(); grp != nil {
		_ = grp.RemoveItem(ctx, spaceID, resourcegroup.ResTypeFileBox, box.ID)
	}
	return nil
}

func (s *serviceImpl) ListFiles(ctx context.Context, spaceID, boxID int64) ([]*entity.FileBoxEntry, error) {
	if _, err := s.requireBoxInSpace(ctx, spaceID, boxID); err != nil {
		return nil, err
	}
	return s.repo.ListEntries(ctx, boxID)
}

func (s *serviceImpl) UploadFiles(ctx context.Context, spaceID, boxID, operatorID int64, items []UploadFileItem) ([]*entity.FileBoxEntry, error) {
	if len(items) == 0 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "至少上传一个文件"))
	}
	box, err := s.requireBoxInSpace(ctx, spaceID, boxID)
	if err != nil {
		return nil, err
	}
	existingEntries, err := s.repo.ListEntries(ctx, boxID)
	if err != nil {
		return nil, err
	}
	existingByPath := make(map[string]*entity.FileBoxEntry, len(existingEntries))
	for _, e := range existingEntries {
		existingByPath[e.Path] = e
	}

	// Normalize & check quotas before writing blobs.
	type normalizedUpload struct {
		path    string
		content []byte
		sha     string
		ct      string
		isText  bool
	}
	dedup := make(map[string]normalizedUpload, len(items))
	order := make([]string, 0, len(items))
	for _, it := range items {
		norm, err := NormalizeFilePath(it.Path)
		if err != nil {
			return nil, err
		}
		if int64(len(it.Content)) > entity.MaxSingleFileSize {
			return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg",
				fmt.Sprintf("文件 %s 超过单文件上限 (%d MB)", norm, entity.MaxSingleFileSize/(1024*1024))))
		}
		sum := sha256.Sum256(it.Content)
		shaHex := hex.EncodeToString(sum[:])
		ct, isText := detectContentTypeAndText(norm, it.Content)
		if _, seen := dedup[norm]; !seen {
			order = append(order, norm)
		}
		dedup[norm] = normalizedUpload{
			path:    norm,
			content: it.Content,
			sha:     shaHex,
			ct:      ct,
			isText:  isText,
		}
	}

	projectedBytes := box.UsedBytes
	projectedCount := len(existingByPath)
	for _, p := range order {
		up := dedup[p]
		if old, exists := existingByPath[p]; exists {
			projectedBytes -= old.SizeBytes
		} else {
			projectedCount++
		}
		projectedBytes += int64(len(up.content))
	}
	if projectedCount > entity.MaxFilesPerBox {
		return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg",
			fmt.Sprintf("文件总数超过上限 (%d)", entity.MaxFilesPerBox)))
	}
	if projectedBytes > box.QuotaBytes {
		const mbUnit = 1024.0 * 1024.0
		usedMB := float64(box.UsedBytes) / mbUnit
		addMB := float64(projectedBytes-box.UsedBytes) / mbUnit
		quotaMB := float64(box.QuotaBytes) / mbUnit
		return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg",
			fmt.Sprintf("超出文件库容量配额：已使用 %.2f MB + 本次新增 %.2f MB = %.2f MB，超过配额 %.2f MB",
				usedMB, addMB, usedMB+addMB, quotaMB)))
	}

	ids, err := s.idgen.GenMultiIDs(ctx, len(order))
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	entriesToUpsert := make([]*entity.FileBoxEntry, 0, len(order))
	uploadedBlobs := make(map[string]bool)

	for i, p := range order {
		up := dedup[p]
		objKey := blobKeyPrefix + up.sha
		if !uploadedBlobs[up.sha] {
			// Immutable content-addressed blob: write once per unique sha256.
			if _, exists, _ := s.repo.HasBlobBySHA256(ctx, up.sha); !exists {
				if err := s.storage.PutObject(ctx, objKey, up.content); err != nil {
					return nil, fmt.Errorf("store blob %s: %w", up.sha, err)
				}
			}
			uploadedBlobs[up.sha] = true
		}
		entriesToUpsert = append(entriesToUpsert, &entity.FileBoxEntry{
			ID:          ids[i],
			BoxID:       boxID,
			SpaceID:     spaceID,
			Path:        up.path,
			ContentType: up.ct,
			SizeBytes:   int64(len(up.content)),
			SHA256:      up.sha,
			ObjectKey:   objKey,
			IsText:      up.isText,
			CreatorID:   operatorID,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}

	if err := s.repo.UpsertEntries(ctx, boxID, entriesToUpsert); err != nil {
		return nil, err
	}
	_, _, _ = s.repo.RefreshBoxStats(ctx, boxID)
	return entriesToUpsert, nil
}

// ImportZip safely extracts a ZIP archive into a FileBox, rejecting symlinks, path traversal, and zip bombs.
func (s *serviceImpl) ImportZip(ctx context.Context, spaceID, boxID, operatorID int64, targetPrefix string, zipBytes []byte) ([]*entity.FileBoxEntry, error) {
	if len(zipBytes) == 0 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "ZIP 文件为空"))
	}
	if len(zipBytes) > maxZipUploadBytes {
		return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg", "ZIP 压缩包过大（上限 200 MB）"))
	}
	prefix, err := NormalizeSubPath(targetPrefix)
	if err != nil {
		return nil, err
	}

	items, err := ExtractSafeZipEntries(zipBytes, prefix)
	if err != nil {
		return nil, err
	}
	return s.UploadFiles(ctx, spaceID, boxID, operatorID, items)
}

// ExtractSafeZipEntries parses a ZIP archive into validated UploadFileItems, rejecting symlinks & zip bombs.
func ExtractSafeZipEntries(zipBytes []byte, prefix string) ([]UploadFileItem, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", fmt.Sprintf("无效的 ZIP 文件: %v", err)))
	}
	if len(zr.File) > maxZipEntryCount {
		return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg",
			fmt.Sprintf("ZIP 文件包含过多条目（上限 %d）", maxZipEntryCount)))
	}

	var (
		items      []UploadFileItem
		totalBytes int64
	)
	for _, zf := range zr.File {
		rawName := zf.Name
		name := strings.ReplaceAll(rawName, "\\", "/")
		// 明确拒绝绝对路径条目（/ 或 \ 开头、Windows 盘符 C:）与 .. 目录穿越段，不做静默去斜杠落盘。
		isDriveAbs := len(name) >= 2 && name[1] == ':' &&
			((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z'))
		if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, "\\") || isDriveAbs {
			return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg",
				fmt.Sprintf("zip 包含非法绝对路径条目: %s", rawName)))
		}
		for _, seg := range strings.Split(name, "/") {
			if seg == ".." {
				return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg",
					fmt.Sprintf("zip 包含非法目录穿越（..）条目: %s", rawName)))
			}
		}
		if zf.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		// Reject symlinks completely to prevent symlink escape attacks.
		if zf.Mode()&os.ModeSymlink != 0 {
			return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg",
				fmt.Sprintf("出于安全考虑，禁止导入包含符号链接的 ZIP 条目: %s", zf.Name)))
		}
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, "/.DS_Store") || name == ".DS_Store" {
			continue
		}
		rel, err := NormalizeFilePath(name)
		if err != nil {
			return nil, err
		}
		if prefix != "" {
			rel = prefix + "/" + rel
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, entity.MaxSingleFileSize+1))
		_ = rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		if int64(len(data)) > entity.MaxSingleFileSize {
			return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg",
				fmt.Sprintf("ZIP 内文件 %s 超过单文件上限", rel)))
		}
		totalBytes += int64(len(data))
		if totalBytes > maxZipExtractBytes {
			return nil, errorx.New(errno.ErrFileBoxQuotaExceededCode, errorx.KV("msg", "ZIP 解压后总大小超过安全上限 (512 MB)"))
		}
		items = append(items, UploadFileItem{
			Path:    rel,
			Content: data,
		})
	}
	if len(items) == 0 {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "ZIP 压缩包中没有可导入的有效文件"))
	}
	return items, nil
}

func (s *serviceImpl) ReadFileBytes(ctx context.Context, spaceID, boxID int64, filePath string) (*entity.FileBoxEntry, []byte, error) {
	if _, err := s.requireBoxInSpace(ctx, spaceID, boxID); err != nil {
		return nil, nil, err
	}
	norm, err := NormalizeFilePath(filePath)
	if err != nil {
		return nil, nil, err
	}
	entry, err := s.repo.GetEntry(ctx, boxID, norm)
	if err != nil {
		return nil, nil, err
	}
	if entry == nil {
		return nil, nil, errorx.New(errno.ErrFileBoxNotFoundCode, errorx.KV("msg", fmt.Sprintf("文件 %q 不存在", norm)))
	}
	data, err := s.ReadEntryBytes(ctx, entry)
	if err != nil {
		return nil, nil, err
	}
	return entry, data, nil
}

func (s *serviceImpl) ReadEntryBytes(ctx context.Context, entry *entity.FileBoxEntry) ([]byte, error) {
	if entry == nil || entry.ObjectKey == "" {
		return nil, fmt.Errorf("file entry object key is empty")
	}
	return s.storage.GetObject(ctx, entry.ObjectKey)
}

func (s *serviceImpl) ReadBlobBySHA256(ctx context.Context, sha256Hex string) ([]byte, error) {
	sha256Hex = strings.ToLower(strings.TrimSpace(sha256Hex))
	if !isValidSHA256Hex(sha256Hex) {
		return nil, errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "invalid sha256"))
	}
	return s.storage.GetObject(ctx, blobKeyPrefix+sha256Hex)
}

func (s *serviceImpl) RenamePath(ctx context.Context, spaceID, boxID int64, oldPath, newPath string, isFolder bool) error {
	if _, err := s.requireBoxInSpace(ctx, spaceID, boxID); err != nil {
		return err
	}
	oldNorm, err := NormalizeFilePath(oldPath)
	if err != nil {
		return err
	}
	newNorm, err := NormalizeFilePath(newPath)
	if err != nil {
		return err
	}
	if oldNorm == newNorm {
		return nil
	}
	if isFolder {
		if strings.HasPrefix(newNorm+"/", oldNorm+"/") {
			return errorx.New(errno.ErrFileBoxInvalidParamCode, errorx.KV("msg", "目标目录不能是源目录的子目录"))
		}
		affected, err := s.repo.RenamePrefix(ctx, boxID, oldNorm, newNorm)
		if err != nil {
			return err
		}
		if affected == 0 {
			return errorx.New(errno.ErrFileBoxNotFoundCode, errorx.KV("msg", "源目录不存在"))
		}
	} else {
		if existing, err := s.repo.GetEntry(ctx, boxID, newNorm); err != nil {
			return err
		} else if existing != nil {
			return errorx.New(errno.ErrFileBoxConflictCode, errorx.KV("msg", fmt.Sprintf("目标路径 %q 已存在", newNorm)))
		}
		if err := s.repo.RenameEntry(ctx, boxID, oldNorm, newNorm); err != nil {
			return err
		}
	}
	_, _, _ = s.repo.RefreshBoxStats(ctx, boxID)
	return nil
}

func (s *serviceImpl) DeletePath(ctx context.Context, spaceID, boxID int64, targetPath string, isFolder bool) error {
	if _, err := s.requireBoxInSpace(ctx, spaceID, boxID); err != nil {
		return err
	}
	norm, err := NormalizeFilePath(targetPath)
	if err != nil {
		return err
	}
	if isFolder {
		if _, err := s.repo.DeletePrefix(ctx, boxID, norm); err != nil {
			return err
		}
	} else {
		if err := s.repo.DeleteEntry(ctx, boxID, norm); err != nil {
			return err
		}
	}
	_, _, _ = s.repo.RefreshBoxStats(ctx, boxID)
	return nil
}

// ResolveFileBoxForAgent captures an immutable read-only file snapshot locked at Agent execution start.
func (s *serviceImpl) ResolveFileBoxForAgent(ctx context.Context, spaceID, boxID int64, subPath string) (*entity.ResolvedFileBox, error) {
	box, err := s.requireBoxInSpace(ctx, spaceID, boxID)
	if err != nil {
		return nil, err
	}
	normSub, err := NormalizeSubPath(subPath)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.ListEntries(ctx, box.ID)
	if err != nil {
		return nil, err
	}
	filtered := make([]*entity.FileBoxEntry, 0, len(entries))
	prefix := ""
	if normSub != "" {
		prefix = normSub + "/"
	}
	for _, e := range entries {
		if prefix != "" {
			if e.Path != normSub && !strings.HasPrefix(e.Path, prefix) {
				continue
			}
		}
		cp := *e
		filtered = append(filtered, &cp)
	}
	return &entity.ResolvedFileBox{
		BoxID:       box.ID,
		SpaceID:     box.SpaceID,
		Slug:        box.Slug,
		Name:        box.Name,
		Description: box.Description,
		SubPath:     normSub,
		Files:       filtered,
	}, nil
}

func (s *serviceImpl) requireBoxInSpace(ctx context.Context, spaceID, boxID int64) (*entity.FileBox, error) {
	box, err := s.repo.GetBox(ctx, boxID)
	if err != nil {
		return nil, err
	}
	if box == nil || box.SpaceID != spaceID {
		return nil, errorx.New(errno.ErrFileBoxNotFoundCode, errorx.KV("msg", fmt.Sprintf("文件库 %d 不存在或无权访问", boxID)))
	}
	return box, nil
}

// SignSandboxBlobURL generates a short-lived HMAC-SHA256 signed internal URL allowing
// newcoze-sandbox to fetch an immutable blob without holding any storage or user credentials.
func SignSandboxBlobURL(baseURL, sha256Hex string, ttl time.Duration) (string, error) {
	sha256Hex = strings.ToLower(strings.TrimSpace(sha256Hex))
	if !isValidSHA256Hex(sha256Hex) {
		return "", fmt.Errorf("invalid sha256 digest")
	}
	if ttl <= 0 {
		ttl = defaultBlobSignTTL
	}
	exp := time.Now().Add(ttl).Unix()
	sig, err := computeBlobHMAC(sha256Hex, exp)
	if err != nil {
		return "", err
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "http://newcoze-server:8888"
	}
	return fmt.Sprintf("%s/api/internal/sandbox/blob/%s?exp=%d&sig=%s", base, sha256Hex, exp, sig), nil
}

// VerifySandboxBlobSignature validates the HMAC-SHA256 signature and expiration timestamp.
func VerifySandboxBlobSignature(sha256Hex string, exp int64, sig string) bool {
	sha256Hex = strings.ToLower(strings.TrimSpace(sha256Hex))
	if !isValidSHA256Hex(sha256Hex) || exp <= time.Now().Unix() || sig == "" {
		return false
	}
	expected, err := computeBlobHMAC(sha256Hex, exp)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(expected), []byte(sig))
}

func computeBlobHMAC(sha256Hex string, exp int64) (string, error) {
	key, err := secretbox.DeriveSubKey(sandboxBlobPurpose)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(sha256Hex))
	mac.Write([]byte(":"))
	mac.Write([]byte(strconv.FormatInt(exp, 10)))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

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
	"context"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	resourcegroup "github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/skill/entity"
	"github.com/newcoze/newcoze/backend/domain/skill/repository"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type CreateSkillRequest struct {
	SpaceID     int64
	Slug        string
	Name        string
	Description string
	IconURI     string
	SkillMD     string // optional; generated if empty
	CreatorID   int64
}

type ImportSkillRequest struct {
	SpaceID   int64
	Slug      string // optional override
	IconURI   string
	ZipBytes  []byte // either ZipBytes or SkillMD must be provided
	SkillMD   string
	CreatorID int64
}

type UpdateSkillRequest struct {
	ID          int64
	SpaceID     int64
	Slug        *string
	Name        *string
	Description *string
	IconURI     *string
	SkillMD     string // 非空时真实写入当前草稿 SKILL.md（支持完整含 frontmatter 的 Markdown 或纯正文）
	ReleaseNote string // 可选透传字段，发布时由 publish 的 release_note 记录
}

type UpsertFileRequest struct {
	SkillID  int64
	SpaceID  int64
	Path     string
	Content  []byte
	IsBinary bool
}

type PublishSkillRequest struct {
	SkillID     int64
	SpaceID     int64
	Version     string // optional; auto-bumps semver if empty
	ReleaseNote string
	PublisherID int64
}

type ResolvedSkill struct {
	SkillID     int64
	SpaceID     int64
	Slug        string
	Name        string
	Description string
	Version     string
	Frontmatter *entity.Frontmatter
	SkillMD     string
	Files       []*entity.SkillFile // all files (metadata; text content populated)
}

type Service interface {
	CreateSkill(ctx context.Context, req *CreateSkillRequest) (*entity.Skill, error)
	ImportSkill(ctx context.Context, req *ImportSkillRequest) (*entity.Skill, error)
	ExportSkillZip(ctx context.Context, spaceID, skillID int64, version string) (filename string, zipBytes []byte, err error)
	GetSkill(ctx context.Context, id int64) (*entity.Skill, error)
	GetSkillDetail(ctx context.Context, spaceID, id int64) (*entity.Skill, error)
	MGetSkills(ctx context.Context, ids []int64) ([]*entity.Skill, error)
	ListSkills(ctx context.Context, filter repository.ListSkillsFilter) ([]*entity.Skill, int64, error)
	UpdateSkill(ctx context.Context, req *UpdateSkillRequest) (*entity.Skill, error)
	DeleteSkill(ctx context.Context, spaceID, id int64) error

	ListFiles(ctx context.Context, spaceID, skillID int64, version string) ([]*entity.SkillFile, error)
	GetFile(ctx context.Context, spaceID, skillID int64, filePath, version string) (*entity.SkillFile, []byte, error)
	UpsertFile(ctx context.Context, req *UpsertFileRequest) (*entity.SkillFile, error)
	DeleteFile(ctx context.Context, spaceID, skillID int64, filePath string) error
	RenameFile(ctx context.Context, spaceID, skillID int64, oldPath, newPath string) error

	PublishSkill(ctx context.Context, req *PublishSkillRequest) (*entity.SkillVersion, error)
	UnpublishSkill(ctx context.Context, spaceID, skillID int64) (*entity.Skill, error)
	ListVersions(ctx context.Context, spaceID, skillID int64) ([]*entity.SkillVersion, error)
	RestoreVersion(ctx context.Context, spaceID, skillID int64, version string) (*entity.Skill, error)

	ResolveSkillForAgent(ctx context.Context, spaceID, skillID int64, version string, allowDraftFallback bool) (*ResolvedSkill, error)
	ReadFileBytes(ctx context.Context, f *entity.SkillFile) ([]byte, error)
}

type serviceImpl struct {
	repo *repository.Repository
	oss  storage.Storage
}

func NewService(db *gorm.DB, idGen idgen.IDGenerator, oss storage.Storage) Service {
	return &serviceImpl{
		repo: repository.NewRepository(db, idGen),
		oss:  oss,
	}
}

func (s *serviceImpl) storeBinaryIfNeeded(ctx context.Context, spaceID, skillID int64, filePath string, data []byte, isBinary bool) (content, objectKey string, err error) {
	if !isBinary {
		return string(data), "", nil
	}
	if s.oss == nil {
		return "", "", errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", "object storage not configured for binary skill assets"))
	}
	key := fmt.Sprintf("skill/%d/%d/%s/%s", spaceID, skillID, SHA256Hex(data)[:12], filePath)
	if err := s.oss.PutObject(ctx, key, data); err != nil {
		return "", "", fmt.Errorf("failed to upload binary skill file: %w", err)
	}
	return "", key, nil
}

func (s *serviceImpl) ReadFileBytes(ctx context.Context, f *entity.SkillFile) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("skill file is nil")
	}
	if !f.IsBinary {
		return []byte(f.Content), nil
	}
	if f.ObjectKey == "" || s.oss == nil {
		return nil, fmt.Errorf("binary skill file %s has no object storage backing", f.Path)
	}
	return s.oss.GetObject(ctx, f.ObjectKey)
}

func (s *serviceImpl) ensureUniqueSlug(ctx context.Context, spaceID int64, desired string, autoSuffix bool) (string, error) {
	base := strings.TrimSpace(desired)
	if err := ValidateSlug(base); err != nil {
		if !autoSuffix {
			return "", errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
		}
		base = Slugify(base)
	}
	existing, err := s.repo.GetSkillBySlug(ctx, spaceID, base)
	if err != nil {
		return "", err
	}
	if existing == nil {
		return base, nil
	}
	if !autoSuffix {
		return "", errorx.New(errno.ErrSkillConflictCode, errorx.KV("msg", fmt.Sprintf("slug %q already exists in this workspace", base)))
	}
	for i := 2; i <= 100; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if len(candidate) > 64 {
			candidate = fmt.Sprintf("%s-%d", base[:60], i)
		}
		ex, err := s.repo.GetSkillBySlug(ctx, spaceID, candidate)
		if err != nil {
			return "", err
		}
		if ex == nil {
			return candidate, nil
		}
	}
	return "", errorx.New(errno.ErrSkillConflictCode, errorx.KV("msg", "failed to allocate unique skill slug"))
}

func (s *serviceImpl) CreateSkill(ctx context.Context, req *CreateSkillRequest) (*entity.Skill, error) {
	if req == nil || req.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	displayName := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)
	skillMD := strings.TrimSpace(req.SkillMD)

	var (
		parsedFM *entity.Frontmatter
		err      error
	)
	if skillMD != "" {
		parsedFM, _, err = ParseSkillMD(skillMD)
		if err != nil && !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(skillMD, "\uFEFF")), "---") {
			// 兼容纯 Markdown 正文入参（未写 frontmatter）：先补临时 frontmatter 解析，
			// 后续统一用 slug 与 description 重写标准 frontmatter。
			phName := strings.TrimSpace(req.Slug)
			if ValidateSlug(phName) != nil {
				phName = Slugify(displayName)
			}
			if ValidateSlug(phName) != nil {
				phName = "skill"
			}
			phDesc := desc
			if phDesc == "" {
				phDesc = "Skill description"
			}
			yml, mErr := yaml.Marshal(map[string]any{"name": phName, "description": phDesc})
			if mErr != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", mErr.Error()))
			}
			skillMD = fmt.Sprintf("---\n%s---\n\n%s", string(yml), skillMD)
			parsedFM, _, err = ParseSkillMD(skillMD)
		}
		if err != nil {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
		}
		if displayName == "" {
			displayName = parsedFM.Name
		}
		if desc == "" {
			desc = parsedFM.Description
		}
	} else {
		if displayName == "" {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "name is required"))
		}
		if desc == "" {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "description is required"))
		}
	}

	slugInput := strings.TrimSpace(req.Slug)
	autoSuffix := false
	if slugInput == "" {
		if parsedFM != nil && ValidateSlug(parsedFM.Name) == nil {
			slugInput = parsedFM.Name
		} else {
			slugInput = Slugify(displayName)
		}
		autoSuffix = true
	}
	slug, err := s.ensureUniqueSlug(ctx, req.SpaceID, slugInput, autoSuffix)
	if err != nil {
		return nil, err
	}

	// frontmatter.name 必须等于合法 slug，平台显示名（如中文名）单独存于 sk.Name，不占用 frontmatter name。
	var fm *entity.Frontmatter
	if skillMD != "" {
		skillMD, fm, err = UpdateSkillMDFrontmatter(skillMD, slug, desc)
	} else {
		skillMD = GenerateDefaultSkillMD(slug, desc)
		fm, _, err = ParseSkillMD(skillMD)
	}
	if err != nil {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}

	skillBytes := []byte(skillMD)
	sk := &entity.Skill{
		SpaceID:     req.SpaceID,
		Slug:        slug,
		Name:        displayName,
		Description: fm.Description,
		IconURI:     strings.TrimSpace(req.IconURI),
		Frontmatter: fm,
		Status:      entity.StatusDraft,
		CreatorID:   req.CreatorID,
	}
	files := []*entity.SkillFile{
		{
			Path:        entity.SkillMDPath,
			Category:    entity.CategorySkillMD,
			ContentType: "text/markdown",
			SizeBytes:   int64(len(skillBytes)),
			SHA256:      SHA256Hex(skillBytes),
			IsBinary:    false,
			Content:     skillMD,
		},
	}
	return s.repo.CreateSkillWithFiles(ctx, sk, files)
}

func (s *serviceImpl) ImportSkill(ctx context.Context, req *ImportSkillRequest) (*entity.Skill, error) {
	if req == nil || req.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	var rootSlug string
	var rawFiles []*RawImportFile
	var err error

	if len(req.ZipBytes) > 0 {
		rootSlug, rawFiles, err = ParseZipArchive(req.ZipBytes)
		if err != nil {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
		}
	} else if strings.TrimSpace(req.SkillMD) != "" {
		data := []byte(req.SkillMD)
		rawFiles = []*RawImportFile{
			{
				Path:        entity.SkillMDPath,
				Category:    entity.CategorySkillMD,
				ContentType: "text/markdown",
				Data:        data,
				IsBinary:    false,
				SHA256:      SHA256Hex(data),
			},
		}
	} else {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "zip archive or SKILL.md content is required"))
	}

	var skillMDContent string
	for _, rf := range rawFiles {
		if rf.Path == entity.SkillMDPath {
			if rf.IsBinary {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "SKILL.md must be valid UTF-8 text"))
			}
			skillMDContent = string(rf.Data)
			break
		}
	}
	fm, _, err := ParseSkillMD(skillMDContent)
	if err != nil {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}

	slugCandidate := strings.TrimSpace(req.Slug)
	autoSuffix := false
	if slugCandidate == "" {
		autoSuffix = true
		if rootSlug != "" {
			slugCandidate = Slugify(rootSlug)
		} else {
			slugCandidate = Slugify(fm.Name)
		}
	}
	slug, err := s.ensureUniqueSlug(ctx, req.SpaceID, slugCandidate, autoSuffix)
	if err != nil {
		return nil, err
	}

	// 导入落盘时同样保证 SKILL.md frontmatter name 与目录 slug 一致。
	for _, rf := range rawFiles {
		if rf.Path == entity.SkillMDPath && !rf.IsBinary {
			rebuilt, _, uErr := UpdateSkillMDFrontmatter(string(rf.Data), slug, "")
			if uErr != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", uErr.Error()))
			}
			rf.Data = []byte(rebuilt)
			rf.SHA256 = SHA256Hex(rf.Data)
		}
	}

	skillID, err := s.repo.GenID(ctx)
	if err != nil {
		return nil, err
	}

	files := make([]*entity.SkillFile, 0, len(rawFiles))
	for _, rf := range rawFiles {
		content, objKey, upErr := s.storeBinaryIfNeeded(ctx, req.SpaceID, skillID, rf.Path, rf.Data, rf.IsBinary)
		if upErr != nil {
			return nil, upErr
		}
		files = append(files, &entity.SkillFile{
			SkillID:     skillID,
			SpaceID:     req.SpaceID,
			Path:        rf.Path,
			Category:    rf.Category,
			ContentType: rf.ContentType,
			SizeBytes:   int64(len(rf.Data)),
			SHA256:      rf.SHA256,
			IsBinary:    rf.IsBinary,
			Content:     content,
			ObjectKey:   objKey,
		})
	}

	sk := &entity.Skill{
		ID:          skillID,
		SpaceID:     req.SpaceID,
		Slug:        slug,
		Name:        fm.Name,
		Description: fm.Description,
		IconURI:     strings.TrimSpace(req.IconURI),
		Frontmatter: fm,
		Status:      entity.StatusDraft,
		CreatorID:   req.CreatorID,
	}
	return s.repo.CreateSkillWithFiles(ctx, sk, files)
}

func (s *serviceImpl) ExportSkillZip(ctx context.Context, spaceID, skillID int64, version string) (string, []byte, error) {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, skillID)
	if err != nil {
		return "", nil, err
	}
	var files []*entity.SkillFile
	verLabel := "draft"
	if strings.TrimSpace(version) != "" && strings.TrimSpace(version) != entity.VersionDraft {
		ver, err := s.repo.GetVersion(ctx, skillID, strings.TrimSpace(version))
		if err != nil {
			return "", nil, err
		}
		if ver == nil {
			return "", nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("version %q not found", version)))
		}
		files = ver.FilesSnapshot
		verLabel = ver.Version
	} else {
		files, err = s.repo.ListFiles(ctx, skillID, true)
		if err != nil {
			return "", nil, err
		}
	}

	zipSlug := sk.Slug
	if err := ValidateSlug(zipSlug); err != nil {
		zipSlug = Slugify(zipSlug)
	}
	rawFiles := make([]*RawImportFile, 0, len(files))
	for _, f := range files {
		data, readErr := s.ReadFileBytes(ctx, f)
		if readErr != nil {
			return "", nil, readErr
		}
		// 导出包内 SKILL.md 的 frontmatter.name 统一规范为合法 slug（兼容历史快照中中文 name），
		// 目录名同为 <slug>/，其余 description/扩展字段与附加参考文件原样保留。
		if f.Path == entity.SkillMDPath && !f.IsBinary {
			if rebuilt, _, uErr := UpdateSkillMDFrontmatter(string(data), zipSlug, ""); uErr == nil {
				data = []byte(rebuilt)
			}
		}
		rawFiles = append(rawFiles, &RawImportFile{
			Path:        f.Path,
			Category:    f.Category,
			ContentType: f.ContentType,
			Data:        data,
			IsBinary:    f.IsBinary,
			SHA256:      SHA256Hex(data),
		})
	}
	zipBytes, err := BuildZipArchive(zipSlug, rawFiles)
	if err != nil {
		return "", nil, err
	}
	filename := fmt.Sprintf("%s-%s.zip", zipSlug, verLabel)
	return filename, zipBytes, nil
}

func (s *serviceImpl) mustGetSkillInSpace(ctx context.Context, spaceID, id int64) (*entity.Skill, error) {
	sk, err := s.repo.GetSkill(ctx, id)
	if err != nil {
		return nil, err
	}
	if sk == nil || (spaceID > 0 && sk.SpaceID != spaceID) {
		return nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("skill %d not found", id)))
	}
	return sk, nil
}

func (s *serviceImpl) GetSkill(ctx context.Context, id int64) (*entity.Skill, error) {
	return s.repo.GetSkill(ctx, id)
}

func (s *serviceImpl) GetSkillDetail(ctx context.Context, spaceID, id int64) (*entity.Skill, error) {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, id)
	if err != nil {
		return nil, err
	}
	files, err := s.repo.ListFiles(ctx, id, false)
	if err != nil {
		return nil, err
	}
	versions, err := s.repo.ListVersions(ctx, id, false)
	if err != nil {
		return nil, err
	}
	sk.Files = files
	sk.Versions = versions
	return sk, nil
}

func (s *serviceImpl) MGetSkills(ctx context.Context, ids []int64) ([]*entity.Skill, error) {
	return s.repo.MGetSkills(ctx, ids)
}

func (s *serviceImpl) ListSkills(ctx context.Context, filter repository.ListSkillsFilter) ([]*entity.Skill, int64, error) {
	return s.repo.ListSkills(ctx, filter)
}

func (s *serviceImpl) UpdateSkill(ctx context.Context, req *UpdateSkillRequest) (*entity.Skill, error) {
	if req == nil || req.ID <= 0 {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "id is required"))
	}
	sk, err := s.mustGetSkillInSpace(ctx, req.SpaceID, req.ID)
	if err != nil {
		return nil, err
	}

	if req.Slug != nil {
		newSlug := strings.TrimSpace(*req.Slug)
		if newSlug != sk.Slug {
			if err := ValidateSlug(newSlug); err != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
			}
			ex, err := s.repo.GetSkillBySlug(ctx, sk.SpaceID, newSlug)
			if err != nil {
				return nil, err
			}
			if ex != nil && ex.ID != sk.ID {
				return nil, errorx.New(errno.ErrSkillConflictCode, errorx.KV("msg", fmt.Sprintf("slug %q already exists", newSlug)))
			}
			sk.Slug = newSlug
		}
	}
	if req.IconURI != nil && strings.TrimSpace(*req.IconURI) != "" {
		sk.IconURI = strings.TrimSpace(*req.IconURI)
	}

	needSyncSkillMD := strings.TrimSpace(req.SkillMD) != "" || req.Slug != nil
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" && strings.TrimSpace(*req.Name) != sk.Name {
		sk.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil && strings.TrimSpace(*req.Description) != "" {
		if strings.TrimSpace(*req.Description) != sk.Description || strings.TrimSpace(req.SkillMD) == "" {
			needSyncSkillMD = true
		}
		sk.Description = strings.TrimSpace(*req.Description)
	}
	if strings.TrimSpace(sk.Name) == "" {
		sk.Name = sk.Slug
	}

	// 先持久化元数据（slug/显示名/描述/icon），保证随后 UpsertFile 内部重读到的 slug 与显示名一致。
	if err := s.repo.UpdateSkill(ctx, sk); err != nil {
		return nil, err
	}
	if needSyncSkillMD {
		descPtr := ""
		hasDesc := req.Description != nil && strings.TrimSpace(*req.Description) != ""
		if hasDesc {
			descPtr = *req.Description
		}
		updated, err := s.updateSkillMDBody(ctx, sk, req.SkillMD, descPtr, hasDesc)
		if err != nil {
			return nil, err
		}
		return updated, nil
	}
	sk, err = s.mustGetSkillInSpace(ctx, req.SpaceID, req.ID)
	if err != nil {
		return nil, err
	}
	return sk, nil
}

// updateSkillMDBody 处理 skill/update 携带 skill_md 的正文写入：复用 file/upsert 的 UpsertFile 路径落盘草稿。
func (s *serviceImpl) updateSkillMDBody(ctx context.Context, sk *entity.Skill, skillMDIn, explicitDesc string, hasExplicitDesc bool) (*entity.Skill, error) {
	newDesc := sk.Description
	if hasExplicitDesc && strings.TrimSpace(explicitDesc) != "" {
		newDesc = strings.TrimSpace(explicitDesc)
	}

	targetMD := strings.TrimSpace(skillMDIn)
	if targetMD != "" {
		// 兼容直接传纯正文（无 --- frontmatter）的调用方式：用 slug 与描述包裹 frontmatter 保留原 description/扩展字段。
		if _, _, pErr := ParseSkillMD(targetMD); pErr != nil {
			baseDesc := newDesc
			if baseDesc == "" {
				baseDesc = "Skill description"
			}
			yml, mErr := yaml.Marshal(map[string]any{"name": sk.Slug, "description": baseDesc})
			if mErr != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", mErr.Error()))
			}
			targetMD = fmt.Sprintf("---\n%s---\n\n%s\n", string(yml), strings.TrimSpace(skillMDIn))
		}
		descArg := ""
		if hasExplicitDesc {
			descArg = newDesc
		}
		rebuilt, fm, uErr := UpdateSkillMDFrontmatter(targetMD, sk.Slug, descArg)
		if uErr != nil {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", uErr.Error()))
		}
		targetMD = rebuilt
		newDesc = fm.Description
	} else {
		// 未传 skill_md 仅改元数据时，也同步把草稿 frontmatter.name 归一为 slug。
		skillMDFile, fErr := s.repo.GetFile(ctx, sk.ID, entity.SkillMDPath)
		if fErr != nil {
			return nil, fErr
		}
		if skillMDFile != nil {
			rebuilt, fm, uErr := UpdateSkillMDFrontmatter(skillMDFile.Content, sk.Slug, newDesc)
			if uErr != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", uErr.Error()))
			}
			targetMD = rebuilt
			newDesc = fm.Description
		} else {
			targetMD = GenerateDefaultSkillMD(sk.Slug, newDesc)
		}
	}

	if _, err := s.UpsertFile(ctx, &UpsertFileRequest{
		SkillID: sk.ID,
		SpaceID: sk.SpaceID,
		Path:    entity.SkillMDPath,
		Content: []byte(targetMD),
	}); err != nil {
		return nil, err
	}
	return s.mustGetSkillInSpace(ctx, sk.SpaceID, sk.ID)
}

func (s *serviceImpl) DeleteSkill(ctx context.Context, spaceID, id int64) error {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, id)
	if err != nil {
		return err
	}
	if wfSVC := crossworkflow.DefaultSVC(); wfSVC != nil {
		refs, err := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefSkill, id)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return &entity.ResourceInUseError{
				ResourceName:         sk.Name,
				ReferencingWorkflows: refs,
			}
		}
	}
	if err := s.repo.SoftDeleteSkill(ctx, id); err != nil {
		return err
	}
	if starRepo := star.Default(); starRepo != nil {
		_ = starRepo.Delete(ctx, sk.SpaceID, star.ResTypeSkill, id)
	}
	if groupRepo := resourcegroup.Default(); groupRepo != nil {
		_ = groupRepo.RemoveItem(ctx, sk.SpaceID, resourcegroup.ResTypeSkill, id)
	}
	return nil
}

func (s *serviceImpl) ListFiles(ctx context.Context, spaceID, skillID int64, version string) ([]*entity.SkillFile, error) {
	if _, err := s.mustGetSkillInSpace(ctx, spaceID, skillID); err != nil {
		return nil, err
	}
	v := strings.TrimSpace(version)
	if v != "" && v != entity.VersionDraft {
		ver, err := s.repo.GetVersion(ctx, skillID, v)
		if err != nil {
			return nil, err
		}
		if ver == nil {
			return nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("version %q not found", v)))
		}
		// Strip large content from listing response
		out := make([]*entity.SkillFile, 0, len(ver.FilesSnapshot))
		for _, f := range ver.FilesSnapshot {
			cp := *f
			cp.Content = ""
			out = append(out, &cp)
		}
		return out, nil
	}
	return s.repo.ListFiles(ctx, skillID, false)
}

func (s *serviceImpl) GetFile(ctx context.Context, spaceID, skillID int64, filePath, version string) (*entity.SkillFile, []byte, error) {
	if _, err := s.mustGetSkillInSpace(ctx, spaceID, skillID); err != nil {
		return nil, nil, err
	}
	norm, err := NormalizeFilePath(filePath)
	if err != nil {
		return nil, nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	var f *entity.SkillFile
	v := strings.TrimSpace(version)
	if v != "" && v != entity.VersionDraft {
		ver, err := s.repo.GetVersion(ctx, skillID, v)
		if err != nil {
			return nil, nil, err
		}
		if ver == nil {
			return nil, nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("version %q not found", v)))
		}
		for _, item := range ver.FilesSnapshot {
			if item.Path == norm {
				f = item
				break
			}
		}
	} else {
		f, err = s.repo.GetFile(ctx, skillID, norm)
		if err != nil {
			return nil, nil, err
		}
	}
	if f == nil {
		return nil, nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("file %q not found", norm)))
	}
	data, err := s.ReadFileBytes(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	return f, data, nil
}

func (s *serviceImpl) UpsertFile(ctx context.Context, req *UpsertFileRequest) (*entity.SkillFile, error) {
	if req == nil || req.SkillID <= 0 {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "skill_id is required"))
	}
	sk, err := s.mustGetSkillInSpace(ctx, req.SpaceID, req.SkillID)
	if err != nil {
		return nil, err
	}
	norm, err := NormalizeFilePath(req.Path)
	if err != nil {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	isBin := req.IsBinary || IsBinaryData(req.Content)
	if norm == entity.SkillMDPath && isBin {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "SKILL.md must be valid UTF-8 text"))
	}
	if !isBin && int64(len(req.Content)) > MaxTextFileBytes {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "text file exceeds maximum size (2MB)"))
	}
	if isBin && int64(len(req.Content)) > MaxBinaryFileBytes {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "binary file exceeds maximum size (10MB)"))
	}

	// Enforce max file count on new files.
	existing, err := s.repo.GetFile(ctx, sk.ID, norm)
	if err != nil {
		return nil, err
	}
	if existing == nil && sk.FileCount >= MaxSkillFiles {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", fmt.Sprintf("skill cannot exceed %d files", MaxSkillFiles)))
	}

	contentBytes := req.Content
	var updateSkillMeta *entity.Skill
	if norm == entity.SkillMDPath {
		fm, _, parseErr := ParseSkillMD(string(contentBytes))
		if parseErr != nil {
			return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", parseErr.Error()))
		}
		if fm.Name != sk.Slug {
			rebuilt, fm2, uErr := UpdateSkillMDFrontmatter(string(contentBytes), sk.Slug, "")
			if uErr != nil {
				return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", uErr.Error()))
			}
			contentBytes = []byte(rebuilt)
			fm = fm2
		}
		if strings.TrimSpace(sk.Name) == "" {
			sk.Name = sk.Slug
		}
		sk.Description = fm.Description
		sk.Frontmatter = fm
		updateSkillMeta = sk
	}

	content, objKey, err := s.storeBinaryIfNeeded(ctx, sk.SpaceID, sk.ID, norm, contentBytes, isBin)
	if err != nil {
		return nil, err
	}
	f := &entity.SkillFile{
		SkillID:     sk.ID,
		SpaceID:     sk.SpaceID,
		Path:        norm,
		Category:    ClassifyFilePath(norm),
		ContentType: DetectContentType(norm, isBin),
		SizeBytes:   int64(len(contentBytes)),
		SHA256:      SHA256Hex(contentBytes),
		IsBinary:    isBin,
		Content:     content,
		ObjectKey:   objKey,
	}
	return s.repo.UpsertFile(ctx, f, updateSkillMeta)
}

func (s *serviceImpl) DeleteFile(ctx context.Context, spaceID, skillID int64, filePath string) error {
	if _, err := s.mustGetSkillInSpace(ctx, spaceID, skillID); err != nil {
		return err
	}
	norm, err := NormalizeFilePath(filePath)
	if err != nil {
		return errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	if norm == entity.SkillMDPath {
		return errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "SKILL.md is required and cannot be deleted"))
	}
	return s.repo.DeleteFile(ctx, skillID, norm)
}

func (s *serviceImpl) RenameFile(ctx context.Context, spaceID, skillID int64, oldPath, newPath string) error {
	if _, err := s.mustGetSkillInSpace(ctx, spaceID, skillID); err != nil {
		return err
	}
	oldNorm, err := NormalizeFilePath(oldPath)
	if err != nil {
		return errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	newNorm, err := NormalizeFilePath(newPath)
	if err != nil {
		return errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	if oldNorm == entity.SkillMDPath || newNorm == entity.SkillMDPath {
		return errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "SKILL.md cannot be renamed or overwritten"))
	}
	f, err := s.repo.GetFile(ctx, skillID, oldNorm)
	if err != nil {
		return err
	}
	if f == nil {
		return errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("file %q not found", oldNorm)))
	}
	target, err := s.repo.GetFile(ctx, skillID, newNorm)
	if err != nil {
		return err
	}
	if target != nil {
		return errorx.New(errno.ErrSkillConflictCode, errorx.KV("msg", fmt.Sprintf("target path %q already exists", newNorm)))
	}
	return s.repo.RenameFile(ctx, skillID, oldNorm, newNorm, ClassifyFilePath(newNorm), DetectContentType(newNorm, f.IsBinary))
}

func nextPatchVersion(latest string) string {
	latest = strings.TrimSpace(latest)
	if latest == "" {
		return "v0.0.1"
	}
	raw := strings.TrimPrefix(strings.TrimPrefix(latest, "v"), "V")
	parts := strings.Split(raw, ".")
	if len(parts) == 3 {
		patchStr := parts[2]
		if idx := strings.IndexAny(patchStr, "+-"); idx >= 0 {
			patchStr = patchStr[:idx]
		}
		maj, err1 := strconv.Atoi(parts[0])
		min, err2 := strconv.Atoi(parts[1])
		patch, err3 := strconv.Atoi(patchStr)
		if err1 == nil && err2 == nil && err3 == nil {
			return fmt.Sprintf("v%d.%d.%d", maj, min, patch+1)
		}
	}
	return "v0.0.1"
}

func (s *serviceImpl) PublishSkill(ctx context.Context, req *PublishSkillRequest) (*entity.SkillVersion, error) {
	if req == nil || req.SkillID <= 0 {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "skill_id is required"))
	}
	sk, err := s.mustGetSkillInSpace(ctx, req.SpaceID, req.SkillID)
	if err != nil {
		return nil, err
	}
	files, err := s.repo.ListFiles(ctx, sk.ID, true)
	if err != nil {
		return nil, err
	}
	var skillMD string
	for _, f := range files {
		if f.Path == entity.SkillMDPath {
			skillMD = f.Content
			break
		}
	}
	if skillMD == "" {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", "SKILL.md is missing"))
	}
	// 发布快照同样规范 SKILL.md 的 frontmatter name 为 slug，并保留正文与扩展字段。
	normalizedMD, fm, err := UpdateSkillMDFrontmatter(skillMD, sk.Slug, "")
	if err != nil {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	snapshotFiles := make([]*entity.SkillFile, 0, len(files))
	for _, f := range files {
		if f.Path == entity.SkillMDPath {
			cp := *f
			cp.Content = normalizedMD
			cp.SizeBytes = int64(len(normalizedMD))
			cp.SHA256 = SHA256Hex([]byte(cp.Content))
			snapshotFiles = append(snapshotFiles, &cp)
		} else {
			snapshotFiles = append(snapshotFiles, f)
		}
	}
	files = snapshotFiles

	verStr := strings.TrimSpace(req.Version)
	if verStr == "" {
		verStr = nextPatchVersion(sk.LatestVersion)
	}
	if err := ValidateVersion(verStr); err != nil {
		return nil, errorx.New(errno.ErrSkillInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	existing, err := s.repo.GetVersion(ctx, sk.ID, verStr)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		// 已下线 Skill 或已下线历史版本允许原版本号重新上线；当前在线 Skill 的同名在线版本仍拒绝冲突。
		if sk.Status != entity.StatusOffline && existing.Status == entity.VersionStatusActive {
			return nil, errorx.New(errno.ErrSkillConflictCode, errorx.KV("msg", fmt.Sprintf("version %q already exists and is online", verStr)))
		}
		releaseNote := strings.TrimSpace(req.ReleaseNote)
		if err := s.repo.ActivateExistingVersion(ctx, sk.ID, verStr, releaseNote); err != nil {
			return nil, errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", "版本重新上线失败，请稍后重试"))
		}
		if releaseNote != "" {
			existing.ReleaseNote = releaseNote
		}
		existing.Status = entity.VersionStatusActive
		return existing, nil
	}

	v := &entity.SkillVersion{
		SkillID:       sk.ID,
		SpaceID:       sk.SpaceID,
		Version:       verStr,
		ReleaseNote:   strings.TrimSpace(req.ReleaseNote),
		Name:          sk.Name,
		Description:   fm.Description,
		Frontmatter:   fm,
		FilesSnapshot: files,
		Status:        entity.VersionStatusActive,
		PublisherID:   req.PublisherID,
	}
	created, err := s.repo.CreateVersion(ctx, v, true)
	if err != nil {
		return nil, err
	}
	if err := s.repo.SyncActiveVersionStatus(ctx, sk.ID, verStr); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *serviceImpl) UnpublishSkill(ctx context.Context, spaceID, skillID int64) (*entity.Skill, error) {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, skillID)
	if err != nil {
		return nil, err
	}
	sk.Status = entity.StatusOffline
	if err := s.repo.UpdateSkill(ctx, sk); err != nil {
		return nil, err
	}
	if err := s.repo.SetAllVersionsStatus(ctx, sk.ID, entity.VersionStatusOffline); err != nil {
		return nil, err
	}
	return sk, nil
}

func (s *serviceImpl) ListVersions(ctx context.Context, spaceID, skillID int64) ([]*entity.SkillVersion, error) {
	if _, err := s.mustGetSkillInSpace(ctx, spaceID, skillID); err != nil {
		return nil, err
	}
	return s.repo.ListVersions(ctx, skillID, false)
}

func (s *serviceImpl) RestoreVersion(ctx context.Context, spaceID, skillID int64, version string) (*entity.Skill, error) {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, skillID)
	if err != nil {
		return nil, err
	}
	ver, err := s.repo.GetVersion(ctx, skillID, strings.TrimSpace(version))
	if err != nil {
		return nil, err
	}
	if ver == nil {
		return nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("version %q not found", version)))
	}
	files := make([]*entity.SkillFile, 0, len(ver.FilesSnapshot))
	for _, f := range ver.FilesSnapshot {
		cp := *f
		cp.ID = 0
		files = append(files, &cp)
	}
	sk.Name = ver.Name
	sk.Description = ver.Description
	sk.Frontmatter = ver.Frontmatter
	sk.FileCount = len(files)
	if err := s.repo.ReplaceAllFiles(ctx, sk, files); err != nil {
		return nil, err
	}
	sk.Files = files
	return sk, nil
}

func (s *serviceImpl) ResolveSkillForAgent(ctx context.Context, spaceID, skillID int64, version string, allowDraftFallback bool) (*ResolvedSkill, error) {
	sk, err := s.mustGetSkillInSpace(ctx, spaceID, skillID)
	if err != nil {
		return nil, err
	}
	v := strings.TrimSpace(version)

	var (
		resolvedVer string
		name        = sk.Name
		desc        = sk.Description
		fm          = sk.Frontmatter
		files       []*entity.SkillFile
	)

	switch {
	case v == entity.VersionDraft:
		resolvedVer = entity.VersionDraft
		files, err = s.repo.ListFiles(ctx, sk.ID, true)
		if err != nil {
			return nil, err
		}
	case v != "":
		if sk.Status == entity.StatusOffline {
			return nil, errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", fmt.Sprintf("skill %q is offline/unpublished", sk.Name)))
		}
		ver, err := s.repo.GetVersion(ctx, sk.ID, v)
		if err != nil {
			return nil, err
		}
		if ver == nil {
			return nil, errorx.New(errno.ErrSkillNotFoundCode, errorx.KV("msg", fmt.Sprintf("skill %s version %q not found", sk.Slug, v)))
		}
		resolvedVer = ver.Version
		name = ver.Name
		desc = ver.Description
		fm = ver.Frontmatter
		files = ver.FilesSnapshot
	default:
		if sk.Status == entity.StatusOffline {
			return nil, errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", fmt.Sprintf("skill %q is offline/unpublished", sk.Name)))
		}
		if sk.LatestVersion != "" {
			ver, err := s.repo.GetVersion(ctx, sk.ID, sk.LatestVersion)
			if err != nil {
				return nil, err
			}
			if ver != nil {
				resolvedVer = ver.Version
				name = ver.Name
				desc = ver.Description
				fm = ver.Frontmatter
				files = ver.FilesSnapshot
			}
		}
		if len(files) == 0 {
			if !allowDraftFallback {
				return nil, errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", fmt.Sprintf("skill %q has no published version", sk.Name)))
			}
			resolvedVer = entity.VersionDraft
			files, err = s.repo.ListFiles(ctx, sk.ID, true)
			if err != nil {
				return nil, err
			}
		}
	}

	var skillMD string
	for _, f := range files {
		if f.Path == entity.SkillMDPath {
			skillMD = f.Content
			break
		}
	}
	if skillMD == "" {
		return nil, errorx.New(errno.ErrSkillExecFailedCode, errorx.KV("msg", fmt.Sprintf("skill %q is missing SKILL.md", sk.Slug)))
	}
	return &ResolvedSkill{
		SkillID:     sk.ID,
		SpaceID:     sk.SpaceID,
		Slug:        sk.Slug,
		Name:        name,
		Description: desc,
		Version:     resolvedVer,
		Frontmatter: fm,
		SkillMD:     skillMD,
		Files:       files,
	}, nil
}

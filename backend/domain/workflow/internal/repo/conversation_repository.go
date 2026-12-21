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

package repo

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gen"
	"gorm.io/gorm"

	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/repo/dal/model"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const batchSize = 10

func (r *RepositoryImpl) gormDB(ctx context.Context) *gorm.DB {
	return r.query.WorkflowConversationTemplate.UnderlyingDB().WithContext(ctx)
}

func envString(env vo.Env) (string, error) {
	switch env {
	case vo.Draft:
		return "draft", nil
	case vo.Online:
		return "online", nil
	default:
		return "", fmt.Errorf("unknown env %v", env)
	}
}

type convRow struct {
	ID         int64  `gorm:"column:id"`
	SpaceID    int64  `gorm:"column:space_id"`
	WorkflowID int64  `gorm:"column:workflow_id"`
	TemplateID int64  `gorm:"column:template_id"`
	Name       string `gorm:"column:name"`
	SectionID  int64  `gorm:"column:section_id"`
	CreatorID  int64  `gorm:"column:creator_id"`
	ApiKeyID   int64  `gorm:"column:api_key_id"`
}

func (r *RepositoryImpl) CreateDraftConversationTemplate(ctx context.Context, template *vo.CreateConversationTemplateMeta) (int64, error) {
	id, err := r.GenID(ctx)
	if err != nil {
		return 0, vo.WrapError(errno.ErrIDGenError, err)
	}
	m := &model.WorkflowConversationTemplate{
		ID:         id,
		SpaceID:    template.SpaceID,
		WorkflowID: template.AppID,
		Name:       template.Name,
		Version:    "",
		CreatorID:  template.UserID,
	}
	err = r.query.WorkflowConversationTemplate.WithContext(ctx).Create(m)
	if err != nil {
		return 0, vo.WrapError(errno.ErrDatabaseError, err)
	}

	return id, nil
}

func (r *RepositoryImpl) GetConversationTemplate(ctx context.Context, env vo.Env, policy vo.GetConversationTemplatePolicy) (*entity.ConversationTemplate, bool, error) {
	var (
		appID      = policy.AppID
		name       = policy.Name
		version    = policy.Version
		templateID = policy.TemplateID
	)

	t := r.query.WorkflowConversationTemplate
	conditions := make([]gen.Condition, 0)
	if env == vo.Draft {
		conditions = append(conditions, t.Version.Eq(""))
	} else if env == vo.Online {
		if version != nil {
			conditions = append(conditions, t.Version.Eq(*version))
		} else {
			conditions = append(conditions, t.Version.Neq(""))
		}
	} else {
		return nil, false, fmt.Errorf("unknown env %v", env)
	}

	if appID != nil {
		conditions = append(conditions, t.WorkflowID.Eq(*appID))
	}
	if name != nil {
		conditions = append(conditions, t.Name.Eq(*name))
	}
	if templateID != nil {
		conditions = append(conditions, t.ID.Eq(*templateID))
	}

	template, err := t.WithContext(ctx).Where(conditions...).Order(t.CreatedAt.Desc()).First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return &entity.ConversationTemplate{
		SpaceID:    template.SpaceID,
		AppID:      template.WorkflowID,
		Name:       template.Name,
		TemplateID: template.ID,
	}, true, nil
}

func (r *RepositoryImpl) UpdateDraftConversationTemplateName(ctx context.Context, templateID int64, name string) error {
	t := r.query.WorkflowConversationTemplate
	_, err := t.WithContext(ctx).Where(
		t.ID.Eq(templateID),
		t.Version.Eq(""),
	).UpdateColumnSimple(t.Name.Value(name))

	if err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) DeleteDraftConversationTemplate(ctx context.Context, templateID int64) (int64, error) {
	t := r.query.WorkflowConversationTemplate
	resultInfo, err := t.WithContext(ctx).Where(
		t.ID.Eq(templateID),
		t.Version.Eq(""),
	).Delete()

	if err != nil {
		return 0, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return resultInfo.RowsAffected, nil
}

func (r *RepositoryImpl) DeleteDynamicConversation(ctx context.Context, env vo.Env, id int64) (int64, error) {
	envStr, err := envString(env)
	if err != nil {
		return 0, err
	}
	tx := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET status = 2 WHERE id = ? AND env = ? AND template_id = 0`,
		id, envStr,
	)
	if tx.Error != nil {
		return 0, vo.WrapError(errno.ErrDatabaseError, tx.Error)
	}
	return tx.RowsAffected, nil
}

func (r *RepositoryImpl) ListConversationTemplate(ctx context.Context, env vo.Env, policy *vo.ListConversationTemplatePolicy) ([]*entity.ConversationTemplate, error) {
	if env == vo.Draft {
		return r.listDraftConversationTemplate(ctx, policy)
	} else if env == vo.Online {
		return r.listOnlineConversationTemplate(ctx, policy)
	}
	return nil, fmt.Errorf("unknown env %v", env)
}

func (r *RepositoryImpl) listDraftConversationTemplate(ctx context.Context, policy *vo.ListConversationTemplatePolicy) ([]*entity.ConversationTemplate, error) {
	t := r.query.WorkflowConversationTemplate
	conditions := []gen.Condition{
		t.WorkflowID.Eq(policy.AppID),
		t.Version.Eq(""),
	}
	if policy.NameLike != nil {
		conditions = append(conditions, t.Name.Like("%"+*policy.NameLike+"%"))
	}
	dao := t.WithContext(ctx)
	var (
		templates []*model.WorkflowConversationTemplate
		err       error
	)
	if policy.Page != nil {
		templates, err = dao.Where(conditions...).Offset(policy.Page.Offset()).Limit(policy.Page.Limit()).Find()
	} else {
		templates, err = dao.Where(conditions...).Find()
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []*entity.ConversationTemplate{}, nil
		}
		return nil, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return slices.Transform(templates, func(a *model.WorkflowConversationTemplate) *entity.ConversationTemplate {
		return &entity.ConversationTemplate{
			SpaceID:    a.SpaceID,
			AppID:      a.WorkflowID,
			Name:       a.Name,
			TemplateID: a.ID,
		}
	}), nil
}

func (r *RepositoryImpl) listOnlineConversationTemplate(ctx context.Context, policy *vo.ListConversationTemplatePolicy) ([]*entity.ConversationTemplate, error) {
	if policy.Version == nil {
		return nil, fmt.Errorf("list online template fail, version is required")
	}
	t := r.query.WorkflowConversationTemplate
	conditions := []gen.Condition{
		t.WorkflowID.Eq(policy.AppID),
		t.Version.Eq(*policy.Version),
	}
	if policy.NameLike != nil {
		conditions = append(conditions, t.Name.Like("%"+*policy.NameLike+"%"))
	}
	dao := t.WithContext(ctx)
	var (
		templates []*model.WorkflowConversationTemplate
		err       error
	)
	if policy.Page != nil {
		templates, err = dao.Where(conditions...).Offset(policy.Page.Offset()).Limit(policy.Page.Limit()).Find()
	} else {
		templates, err = dao.Where(conditions...).Find()
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []*entity.ConversationTemplate{}, nil
		}
		return nil, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return slices.Transform(templates, func(a *model.WorkflowConversationTemplate) *entity.ConversationTemplate {
		return &entity.ConversationTemplate{
			SpaceID:    a.SpaceID,
			AppID:      a.WorkflowID,
			Name:       a.Name,
			TemplateID: a.ID,
		}
	}), nil
}

func (r *RepositoryImpl) MGetStaticConversation(ctx context.Context, env vo.Env, userID, _ int64, templateIDs []int64) ([]*entity.StaticConversation, error) {
	if len(templateIDs) == 0 {
		return []*entity.StaticConversation{}, nil
	}
	envStr, err := envString(env)
	if err != nil {
		return nil, err
	}
	var rows []convRow
	if err := r.gormDB(ctx).Raw(
		`SELECT id, space_id, workflow_id, template_id, name, section_id, creator_id, api_key_id
		 FROM "conversation"
		 WHERE env = ? AND status = 1 AND template_id IN ? AND (creator_id = ? OR api_key_id = ?)
		 ORDER BY id DESC`,
		envStr, templateIDs, userID, userID,
	).Scan(&rows).Error; err != nil {
		return nil, vo.WrapError(errno.ErrDatabaseError, err)
	}
	seen := make(map[int64]bool, len(rows))
	out := make([]*entity.StaticConversation, 0, len(rows))
	for _, row := range rows {
		if seen[row.TemplateID] {
			continue
		}
		seen[row.TemplateID] = true
		out = append(out, &entity.StaticConversation{
			TemplateID:     row.TemplateID,
			ConversationID: row.ID,
			UserID:         row.CreatorID,
		})
	}
	return out, nil
}

func (r *RepositoryImpl) ListDynamicConversation(ctx context.Context, env vo.Env, policy *vo.ListConversationPolicy) ([]*entity.DynamicConversation, error) {
	envStr, err := envString(env)
	if err != nil {
		return nil, err
	}
	sql := `SELECT id, space_id, workflow_id, template_id, name, section_id, creator_id, api_key_id
	        FROM "conversation"
	        WHERE workflow_id = ? AND env = ? AND template_id = 0 AND status = 1 AND (creator_id = ? OR api_key_id = ?)`
	args := []any{policy.APPID, envStr, policy.UserID, policy.UserID}
	if policy.NameLike != nil && *policy.NameLike != "" {
		sql += ` AND name LIKE ?`
		args = append(args, "%"+*policy.NameLike+"%")
	}
	sql += ` ORDER BY id DESC`
	if policy.Page != nil {
		sql += ` LIMIT ? OFFSET ?`
		args = append(args, policy.Page.Limit(), policy.Page.Offset())
	}
	var rows []convRow
	if err := r.gormDB(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, vo.WrapError(errno.ErrDatabaseError, err)
	}
	out := make([]*entity.DynamicConversation, 0, len(rows))
	for _, row := range rows {
		out = append(out, &entity.DynamicConversation{
			ID:             row.ID,
			Name:           row.Name,
			UserID:         row.CreatorID,
			ConversationID: row.ID,
		})
	}
	return out, nil
}

func (r *RepositoryImpl) GetOrCreateStaticConversation(ctx context.Context, env vo.Env, idGen workflow.ConversationIDGenerator, meta *vo.CreateStaticConversation) (int64, int64, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return 0, 0, false, err
	}
	cs, err := r.MGetStaticConversation(ctx, env, meta.UserID, meta.ConnectorID, []int64{meta.TemplateID})
	if err != nil {
		return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	if len(cs) > 0 {
		cInfo, err := crossconversation.DefaultSVC().GetByID(ctx, cs[0].ConversationID)
		if err != nil {
			return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, err)
		}
		if cInfo == nil {
			return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, fmt.Errorf("conversation not found"))
		}
		return cs[0].ConversationID, cInfo.SectionID, true, nil
	}

	conv, err := idGen(ctx, meta.BizID, meta.UserID, meta.ConnectorID)
	if err != nil {
		return 0, 0, false, err
	}
	if err := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET template_id = ?, env = ?, workflow_id = ? WHERE id = ?`,
		meta.TemplateID, envStr, meta.BizID, conv.ID,
	).Error; err != nil {
		return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return conv.ID, conv.SectionID, false, nil
}

func (r *RepositoryImpl) GetOrCreateDynamicConversation(ctx context.Context, env vo.Env, idGen workflow.ConversationIDGenerator, meta *vo.CreateDynamicConversation) (int64, int64, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return 0, 0, false, err
	}
	var existing convRow
	tx := r.gormDB(ctx).Raw(
		`SELECT id, section_id FROM "conversation"
		 WHERE workflow_id = ? AND env = ? AND template_id = 0 AND status = 1 AND name = ? AND (creator_id = ? OR api_key_id = ?)
		 ORDER BY id DESC LIMIT 1`,
		meta.BizID, envStr, meta.Name, meta.UserID, meta.UserID,
	).Scan(&existing)
	if tx.Error != nil {
		return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, tx.Error)
	}
	if existing.ID > 0 {
		return existing.ID, existing.SectionID, true, nil
	}

	conv, err := idGen(ctx, meta.BizID, meta.UserID, meta.ConnectorID)
	if err != nil {
		return 0, 0, false, err
	}
	if err := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET name = ?, env = ?, workflow_id = ?, template_id = 0 WHERE id = ?`,
		meta.Name, envStr, meta.BizID, conv.ID,
	).Error; err != nil {
		return 0, 0, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return conv.ID, conv.SectionID, false, nil
}

func (r *RepositoryImpl) GetStaticConversationByTemplateID(ctx context.Context, env vo.Env, userID, _, templateID int64) (*entity.StaticConversation, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return nil, false, err
	}
	var row convRow
	if err := r.gormDB(ctx).Raw(
		`SELECT id, template_id, creator_id FROM "conversation"
		 WHERE env = ? AND status = 1 AND template_id = ? AND (creator_id = ? OR api_key_id = ?)
		 ORDER BY id DESC LIMIT 1`,
		envStr, templateID, userID, userID,
	).Scan(&row).Error; err != nil {
		return nil, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	if row.ID == 0 {
		return nil, false, nil
	}
	return &entity.StaticConversation{
		UserID:         row.CreatorID,
		TemplateID:     row.TemplateID,
		ConversationID: row.ID,
	}, true, nil
}

func (r *RepositoryImpl) BatchCreateOnlineConversationTemplate(ctx context.Context, templates []*entity.ConversationTemplate, version string) error {
	if len(templates) == 0 {
		return nil
	}
	ids, err := r.GenMultiIDs(ctx, len(templates))
	if err != nil {
		return vo.WrapError(errno.ErrIDGenError, err)
	}

	objects := make([]*model.WorkflowConversationTemplate, 0, len(templates))
	for idx := range templates {
		template := templates[idx]
		objects = append(objects, &model.WorkflowConversationTemplate{
			ID:         ids[idx],
			SpaceID:    template.SpaceID,
			WorkflowID: template.AppID,
			Name:       template.Name,
			Version:    version,
		})
	}

	err = r.query.WorkflowConversationTemplate.WithContext(ctx).CreateInBatches(objects, batchSize)
	if err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) GetDynamicConversationByName(ctx context.Context, env vo.Env, appID, _, userID int64, name string) (*entity.DynamicConversation, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return nil, false, err
	}
	var row convRow
	if err := r.gormDB(ctx).Raw(
		`SELECT id, name, creator_id FROM "conversation"
		 WHERE workflow_id = ? AND env = ? AND template_id = 0 AND status = 1 AND name = ? AND (creator_id = ? OR api_key_id = ?)
		 ORDER BY id DESC LIMIT 1`,
		appID, envStr, name, userID, userID,
	).Scan(&row).Error; err != nil {
		return nil, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	if row.ID == 0 {
		return nil, false, nil
	}
	return &entity.DynamicConversation{
		ID:             row.ID,
		UserID:         row.CreatorID,
		ConversationID: row.ID,
		Name:           row.Name,
	}, true, nil
}

func (r *RepositoryImpl) UpdateDynamicConversationNameByID(ctx context.Context, env vo.Env, templateID int64, name string) error {
	envStr, err := envString(env)
	if err != nil {
		return err
	}
	if err := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET name = ? WHERE id = ? AND env = ? AND template_id = 0`,
		name, templateID, envStr,
	).Error; err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) UpdateStaticConversation(ctx context.Context, env vo.Env, templateID int64, _ int64, _ int64, newConversationID int64) error {
	envStr, err := envString(env)
	if err != nil {
		return err
	}
	if err := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET template_id = ?, env = ? WHERE id = ?`,
		templateID, envStr, newConversationID,
	).Error; err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) UpdateDynamicConversation(ctx context.Context, env vo.Env, conversationID, newConversationID int64) error {
	envStr, err := envString(env)
	if err != nil {
		return err
	}
	var name string
	_ = r.gormDB(ctx).Raw(`SELECT name FROM "conversation" WHERE id = ?`, conversationID).Scan(&name).Error
	if err := r.gormDB(ctx).Exec(
		`UPDATE "conversation" SET name = ?, env = ?, template_id = 0 WHERE id = ?`,
		name, envStr, newConversationID,
	).Error; err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) CopyTemplateConversationByAppID(ctx context.Context, appID int64, toAppID int64) error {
	t := r.query.WorkflowConversationTemplate
	templates, err := t.WithContext(ctx).Where(t.WorkflowID.Eq(appID), t.Version.Eq(""), t.Name.Neq("Default")).Find()
	if err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}

	if len(templates) == 0 {
		return nil
	}
	copied := make([]*model.WorkflowConversationTemplate, 0, len(templates))
	ids, err := r.GenMultiIDs(ctx, len(templates))
	if err != nil {
		return vo.WrapError(errno.ErrIDGenError, err)
	}
	for i := range templates {
		copiedTemplate := *templates[i]
		copiedTemplate.ID = ids[i]
		copiedTemplate.WorkflowID = toAppID
		copiedTemplate.Version = ""
		copied = append(copied, &copiedTemplate)
	}
	err = t.WithContext(ctx).CreateInBatches(copied, batchSize)
	if err != nil {
		return vo.WrapError(errno.ErrDatabaseError, err)
	}
	return nil
}

func (r *RepositoryImpl) GetStaticConversationByID(ctx context.Context, env vo.Env, bizID, _, conversationID int64) (string, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return "", false, err
	}
	var row convRow
	if err := r.gormDB(ctx).Raw(
		`SELECT template_id FROM "conversation" WHERE id = ? AND env = ? AND template_id > 0 LIMIT 1`,
		conversationID, envStr,
	).Scan(&row).Error; err != nil {
		return "", false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	if row.TemplateID == 0 {
		return "", false, nil
	}
	t := r.query.WorkflowConversationTemplate
	conds := []gen.Condition{t.ID.Eq(row.TemplateID), t.WorkflowID.Eq(bizID)}
	if env == vo.Draft {
		conds = append(conds, t.Version.Eq(""))
	} else {
		conds = append(conds, t.Version.Neq(""))
	}
	template, err := t.WithContext(ctx).Where(conds...).First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", false, nil
		}
		return "", false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	return template.Name, true, nil
}

func (r *RepositoryImpl) GetDynamicConversationByID(ctx context.Context, env vo.Env, bizID, _, conversationID int64) (*entity.DynamicConversation, bool, error) {
	envStr, err := envString(env)
	if err != nil {
		return nil, false, err
	}
	var row convRow
	if err := r.gormDB(ctx).Raw(
		`SELECT id, name, creator_id FROM "conversation"
		 WHERE id = ? AND workflow_id = ? AND env = ? AND template_id = 0 AND status = 1 LIMIT 1`,
		conversationID, bizID, envStr,
	).Scan(&row).Error; err != nil {
		return nil, false, vo.WrapError(errno.ErrDatabaseError, err)
	}
	if row.ID == 0 {
		return nil, false, nil
	}
	return &entity.DynamicConversation{
		ID:             row.ID,
		UserID:         row.CreatorID,
		ConversationID: row.ID,
		Name:           row.Name,
	}, true, nil
}

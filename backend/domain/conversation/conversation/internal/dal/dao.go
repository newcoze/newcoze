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

package dal

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/conversation/common"
	conversation "github.com/newcoze/newcoze/backend/crossdomain/conversation/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/entity"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/internal/dal/model"
	"github.com/newcoze/newcoze/backend/domain/conversation/conversation/internal/dal/query"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
	"github.com/newcoze/newcoze/backend/pkg/lang/slices"
)

type ConversationDAO struct {
	idgen idgen.IDGenerator
	db    *gorm.DB
	query *query.Query
}

func NewConversationDAO(db *gorm.DB, generator idgen.IDGenerator) *ConversationDAO {
	return &ConversationDAO{
		idgen: generator,
		db:    db,
		query: query.Use(db),
	}
}

func (dao *ConversationDAO) Create(ctx context.Context, msg *entity.Conversation) (*entity.Conversation, error) {
	poData := dao.conversationDO2PO(ctx, msg)

	ids, err := dao.idgen.GenMultiIDs(ctx, 2)
	if err != nil {
		return nil, err
	}
	poData.ID = ids[0]
	poData.SectionID = ids[1]

	err = dao.query.Conversation.WithContext(ctx).Create(poData)
	if err != nil {
		return nil, err
	}
	return dao.conversationPO2DO(ctx, poData), nil
}

func (dao *ConversationDAO) GetByID(ctx context.Context, id int64) (*entity.Conversation, error) {
	poData, err := dao.query.Conversation.WithContext(ctx).Debug().Where(dao.query.Conversation.ID.Eq(id)).First()

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}
	return dao.conversationPO2DO(ctx, poData), nil
}

func (dao *ConversationDAO) UpdateSection(ctx context.Context, id int64) (int64, error) {
	updateColumn := make(map[string]interface{})
	table := dao.query.Conversation
	newSectionID, err := dao.idgen.GenID(ctx)
	if err != nil {
		return 0, err
	}
	updateColumn[table.SectionID.ColumnName().String()] = newSectionID
	updateColumn[table.UpdatedAt.ColumnName().String()] = time.Now().UnixMilli()

	_, err = dao.query.Conversation.WithContext(ctx).Where(dao.query.Conversation.ID.Eq(id)).UpdateColumns(updateColumn)
	if err != nil {
		return 0, err
	}
	return newSectionID, nil
}

func (dao *ConversationDAO) Delete(ctx context.Context, id int64) (int64, error) {
	table := dao.query.Conversation

	updateColumn := make(map[string]interface{})
	updateColumn[table.UpdatedAt.ColumnName().String()] = time.Now().UnixMilli()
	updateColumn[table.Status.ColumnName().String()] = conversation.ConversationStatusDeleted

	updateRes, err := dao.query.Conversation.WithContext(ctx).Where(dao.query.Conversation.ID.Eq(id)).UpdateColumns(updateColumn)
	if err != nil {
		return 0, err
	}
	return updateRes.RowsAffected, err
}

func (dao *ConversationDAO) Update(ctx context.Context, req *entity.UpdateMeta) (*entity.Conversation, error) {
	updateColumn := make(map[string]interface{})
	updateColumn[dao.query.Conversation.UpdatedAt.ColumnName().String()] = time.Now().UnixMilli()
	if len(req.Name) > 0 {
		updateColumn[dao.query.Conversation.Name.ColumnName().String()] = req.Name
	}

	_, err := dao.query.Conversation.WithContext(ctx).Where(dao.query.Conversation.ID.Eq(req.ID)).UpdateColumns(updateColumn)
	if err != nil {
		return nil, err
	}
	return dao.GetByID(ctx, req.ID)
}

func (dao *ConversationDAO) Get(ctx context.Context, spaceID, workflowID, creatorID, apiKeyID int64, env string, scene int32) (*entity.Conversation, error) {
	if spaceID <= 0 {
		return nil, nil
	}
	do := dao.query.Conversation.WithContext(ctx).
		Where(dao.query.Conversation.SpaceID.Eq(spaceID)).
		Where(dao.query.Conversation.WorkflowID.Eq(workflowID)).
		Where(dao.query.Conversation.Scene.Eq(scene)).
		Where(dao.query.Conversation.Status.Eq(int32(conversation.ConversationStatusNormal)))
	if env != "" {
		do = do.Where(dao.query.Conversation.Env.Eq(env))
	}
	if apiKeyID > 0 {
		do = do.Where(dao.query.Conversation.ApiKeyID.Eq(apiKeyID))
	} else {
		do = do.Where(dao.query.Conversation.CreatorID.Eq(creatorID))
	}
	po, err := do.Order(dao.query.Conversation.CreatedAt.Desc()).First()

	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return dao.conversationPO2DO(ctx, po), nil
}

func (dao *ConversationDAO) List(ctx context.Context, listMeta *entity.ListMeta) ([]*entity.Conversation, bool, error) {
	var hasMore bool
	if listMeta == nil || listMeta.SpaceID <= 0 {
		return nil, false, nil
	}

	do := dao.query.Conversation.WithContext(ctx).
		Where(dao.query.Conversation.SpaceID.Eq(listMeta.SpaceID)).
		Where(dao.query.Conversation.Status.Eq(int32(conversation.ConversationStatusNormal)))
	if listMeta.WorkflowID > 0 {
		do = do.Where(dao.query.Conversation.WorkflowID.Eq(listMeta.WorkflowID))
	}
	if listMeta.Env != "" {
		do = do.Where(dao.query.Conversation.Env.Eq(listMeta.Env))
	}
	if listMeta.Scene != 0 {
		do = do.Where(dao.query.Conversation.Scene.Eq(int32(listMeta.Scene)))
	}
	if listMeta.ApiKeyID > 0 {
		do = do.Where(dao.query.Conversation.ApiKeyID.Eq(listMeta.ApiKeyID))
	} else if listMeta.CreatorID > 0 {
		do = do.Where(dao.query.Conversation.CreatorID.Eq(listMeta.CreatorID))
	}

	page := listMeta.Page
	if page < 1 {
		page = 1
	}
	do = do.Offset((page - 1) * listMeta.Limit)

	if listMeta.Limit > 0 {
		do = do.Limit(int(listMeta.Limit) + 1)
	}
	if listMeta.OrderBy != nil && ptr.From(listMeta.OrderBy) == "asc" {
		do = do.Order(dao.query.Conversation.CreatedAt.Asc())
	} else {
		do = do.Order(dao.query.Conversation.CreatedAt.Desc())
	}

	poList, err := do.Find()

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, hasMore, nil
	}
	if err != nil {
		return nil, hasMore, err
	}

	if len(poList) == 0 {
		return nil, hasMore, nil
	}
	if listMeta.Limit > 0 && len(poList) > listMeta.Limit {
		hasMore = true
		return dao.conversationBatchPO2DO(ctx, poList[:(len(poList)-1)]), hasMore, nil
	}
	return dao.conversationBatchPO2DO(ctx, poList), hasMore, nil
}

func (dao *ConversationDAO) conversationDO2PO(ctx context.Context, conv *entity.Conversation) *model.Conversation {
	env := conv.Env
	if env == "" {
		env = "draft"
	}
	return &model.Conversation{
		ID:         conv.ID,
		SpaceID:    conv.SpaceID,
		WorkflowID: conv.WorkflowID,
		TemplateID: conv.TemplateID,
		Env:        env,
		Name:       conv.Name,
		Scene:      int32(conv.Scene),
		SectionID:  conv.SectionID,
		CreatorID:  conv.CreatorID,
		ApiKeyID:   conv.ApiKeyID,
		Ext:        conv.Ext,
		Status:     int32(conv.Status),
		CreatedAt:  time.Now().UnixMilli(),
		UpdatedAt:  time.Now().UnixMilli(),
	}
}

func (dao *ConversationDAO) conversationPO2DO(ctx context.Context, c *model.Conversation) *entity.Conversation {
	return &entity.Conversation{
		ID:         c.ID,
		SpaceID:    c.SpaceID,
		WorkflowID: c.WorkflowID,
		TemplateID: c.TemplateID,
		Env:        c.Env,
		Name:       c.Name,
		SectionID:  c.SectionID,
		CreatorID:  c.CreatorID,
		ApiKeyID:   c.ApiKeyID,
		Scene:      common.Scene(c.Scene),
		Status:     conversation.ConversationStatus(c.Status),
		Ext:        c.Ext,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

func (dao *ConversationDAO) conversationBatchPO2DO(ctx context.Context, conversations []*model.Conversation) []*entity.Conversation {
	return slices.Transform(conversations, func(c *model.Conversation) *entity.Conversation {
		return dao.conversationPO2DO(ctx, c)
	})
}

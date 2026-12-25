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
	"strings"

	"gorm.io/gorm"

	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/domain/datasource/repository"
	resourcegroup "github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/errno"
)

const defaultDatabaseIconURI = "default_icon/default_database_icon.png"

// CreateConnectionRequest creates a new external relational DB connection after testing.
type CreateConnectionRequest struct {
	SpaceID      int64
	CreatorID    int64
	Name         string
	Description  string
	IconURI      string
	DBType       string
	Host         string
	Port         int
	DatabaseName string
	Username     string
	Password     string
	Options      extdb.ConnOptions
}

// UpdateConnectionRequest updates an existing connection after mandatory re-testing.
// Empty Password preserves the stored encrypted secret.
type UpdateConnectionRequest struct {
	ID           int64
	Name         string
	Description  string
	IconURI      string
	DBType       string
	Host         string
	Port         int
	DatabaseName string
	Username     string
	Password     string
	Options      extdb.ConnOptions
}

// TestConnectionRequest tests either a raw config or an existing connection (by ConnectionID).
type TestConnectionRequest struct {
	ConnectionID int64
	DBType       string
	Host         string
	Port         int
	DatabaseName string
	Username     string
	Password     string
	Options      extdb.ConnOptions
}

// Service exposes external datasource connection, table selection, and real-time introspection.
type Service interface {
	CreateConnection(ctx context.Context, req *CreateConnectionRequest) (*entity.Connection, error)
	UpdateConnection(ctx context.Context, req *UpdateConnectionRequest) (*entity.Connection, error)
	DeleteConnection(ctx context.Context, id int64) error
	GetConnection(ctx context.Context, id int64) (*entity.Connection, error)
	MGetConnections(ctx context.Context, ids []int64) ([]*entity.Connection, error)
	ListConnections(ctx context.Context, spaceID int64, keyword string, page, pageSize int) ([]*entity.Connection, int64, error)
	TestConnection(ctx context.Context, req *TestConnectionRequest) error
	ListReferences(ctx context.Context, connID, tableID int64) ([]*crossworkflow.ReferencingWorkflow, error)

	BrowseTables(ctx context.Context, connID int64, schema string) ([]entity.BrowseTableView, error)
	SelectTables(ctx context.Context, connID int64, items []entity.SelectedTable) ([]*entity.SelectedTable, error)
	UnselectTable(ctx context.Context, tableID int64) error
	GetTable(ctx context.Context, tableID int64) (*entity.SelectedTable, error)
	MGetTables(ctx context.Context, tableIDs []int64) ([]*entity.SelectedTable, error)
	ListTables(ctx context.Context, spaceID, connID int64) ([]*entity.SelectedTable, error)
	DescribeTable(ctx context.Context, tableID int64, forceRefresh bool) (*entity.SelectedTable, []extdb.ColumnInfo, error)

	BuildConnConfig(ctx context.Context, connID int64) (extdb.ConnConfig, *entity.Connection, error)
	ExtDBManager() *extdb.Manager
}

type serviceImpl struct {
	repo    *repository.Repository
	manager *extdb.Manager
}

func NewService(db *gorm.DB, idGen idgen.IDGenerator, manager *extdb.Manager) Service {
	if manager == nil {
		manager = extdb.NewManager()
	}
	return &serviceImpl{
		repo:    repository.NewRepository(db, idGen),
		manager: manager,
	}
}

func (s *serviceImpl) ExtDBManager() *extdb.Manager { return s.manager }

func validateConnFields(dbTypeStr, host string, port int, dbName, username string) (extdb.DBType, int, error) {
	dt, err := extdb.ParseDBType(dbTypeStr)
	if err != nil {
		return "", 0, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", err.Error()))
	}
	if strings.TrimSpace(host) == "" {
		return "", 0, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "host is required"))
	}
	if port <= 0 {
		port = extdb.DefaultPort(dt)
	}
	if port <= 0 || port > 65535 {
		return "", 0, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "port must be between 1 and 65535"))
	}
	if strings.TrimSpace(dbName) == "" {
		return "", 0, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "database_name is required"))
	}
	if strings.TrimSpace(username) == "" {
		return "", 0, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "username is required"))
	}
	return dt, port, nil
}

func (s *serviceImpl) CreateConnection(ctx context.Context, req *CreateConnectionRequest) (*entity.Connection, error) {
	if req == nil || req.SpaceID <= 0 {
		return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "space_id is required"))
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "name is required"))
	}
	dt, port, err := validateConnFields(req.DBType, req.Host, req.Port, req.DatabaseName, req.Username)
	if err != nil {
		return nil, err
	}

	testCfg := extdb.ConnConfig{
		DBType:   dt,
		Host:     strings.TrimSpace(req.Host),
		Port:     port,
		Database: strings.TrimSpace(req.DatabaseName),
		Username: strings.TrimSpace(req.Username),
		Password: req.Password,
		Options:  req.Options,
	}
	if err := s.manager.Test(ctx, testCfg); err != nil {
		return nil, errorx.New(errno.ErrDatasourceConnTestFailedCode, errorx.KV("msg", err.Error()))
	}

	cipher := ""
	if req.Password != "" {
		cipher, err = secretbox.Encrypt(req.Password)
		if err != nil {
			return nil, fmt.Errorf("encrypt password: %w", err)
		}
	}
	iconURI := strings.TrimSpace(req.IconURI)
	if iconURI == "" {
		iconURI = defaultDatabaseIconURI
	}
	return s.repo.CreateConnection(ctx, &entity.Connection{
		SpaceID:        req.SpaceID,
		Name:           name,
		Description:    strings.TrimSpace(req.Description),
		IconURI:        iconURI,
		DBType:         dt,
		Host:           testCfg.Host,
		Port:           port,
		DatabaseName:   testCfg.Database,
		Username:       testCfg.Username,
		PasswordCipher: cipher,
		Options:        req.Options,
		CreatorID:      req.CreatorID,
	})
}

func (s *serviceImpl) UpdateConnection(ctx context.Context, req *UpdateConnectionRequest) (*entity.Connection, error) {
	if req == nil || req.ID <= 0 {
		return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "id is required"))
	}
	existing, err := s.repo.GetConnection(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errorx.New(errno.ErrDatasourceNotFoundCode)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "name is required"))
	}
	dt, port, err := validateConnFields(req.DBType, req.Host, req.Port, req.DatabaseName, req.Username)
	if err != nil {
		return nil, err
	}

	plainPassword := req.Password
	cipher := existing.PasswordCipher
	if plainPassword == "" && cipher != "" {
		plainPassword, err = secretbox.Decrypt(cipher)
		if err != nil {
			return nil, fmt.Errorf("decrypt stored password: %w", err)
		}
	} else if plainPassword != "" {
		cipher, err = secretbox.Encrypt(plainPassword)
		if err != nil {
			return nil, fmt.Errorf("encrypt password: %w", err)
		}
	}

	testCfg := extdb.ConnConfig{
		ID:       existing.ID,
		DBType:   dt,
		Host:     strings.TrimSpace(req.Host),
		Port:     port,
		Database: strings.TrimSpace(req.DatabaseName),
		Username: strings.TrimSpace(req.Username),
		Password: plainPassword,
		Options:  req.Options,
	}
	if err := s.manager.Test(ctx, testCfg); err != nil {
		return nil, errorx.New(errno.ErrDatasourceConnTestFailedCode, errorx.KV("msg", err.Error()))
	}

	updated, err := s.repo.UpdateConnection(ctx, &entity.Connection{
		ID:             existing.ID,
		Name:           name,
		Description:    strings.TrimSpace(req.Description),
		IconURI:        strings.TrimSpace(req.IconURI),
		DBType:         dt,
		Host:           testCfg.Host,
		Port:           port,
		DatabaseName:   testCfg.Database,
		Username:       testCfg.Username,
		PasswordCipher: cipher,
		Options:        req.Options,
	})
	if err != nil {
		return nil, err
	}
	s.manager.Invalidate(existing.ID)
	return updated, nil
}

func (s *serviceImpl) DeleteConnection(ctx context.Context, id int64) error {
	existing, err := s.repo.GetConnection(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return errorx.New(errno.ErrDatasourceNotFoundCode)
	}
	refs, err := s.collectConnectionRefs(ctx, id)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		return &entity.ResourceInUseError{
			Message:              fmt.Sprintf("连接仍被 %d 个工作流引用（含草稿或已发布版本），请先移除引用并重新发布后再删除", len(refs)),
			ReferencingWorkflows: refs,
		}
	}
	if err := s.repo.DeleteConnection(ctx, id); err != nil {
		return err
	}
	if sr := star.Default(); sr != nil {
		_ = sr.Delete(ctx, existing.SpaceID, star.ResTypeDatabase, id)
	}
	if gr := resourcegroup.Default(); gr != nil {
		_ = gr.Unassign(ctx, existing.SpaceID, resourcegroup.ResTypeDatabase, id)
	}
	s.manager.Invalidate(id)
	return nil
}

func (s *serviceImpl) collectConnectionRefs(ctx context.Context, connID int64) ([]*crossworkflow.ReferencingWorkflow, error) {
	wfSVC := crossworkflow.DefaultSVC()
	if wfSVC == nil {
		return nil, nil
	}
	direct, err := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefDatasourceConn, connID)
	if err != nil {
		return nil, err
	}
	byParent, err := wfSVC.ListReferencingWorkflowsByParent(ctx, crossworkflow.ResourceRefDatasourceTable, connID)
	if err != nil {
		return nil, err
	}
	return mergeReferencingWorkflows(direct, byParent), nil
}

func mergeReferencingWorkflows(lists ...[]*crossworkflow.ReferencingWorkflow) []*crossworkflow.ReferencingWorkflow {
	type agg struct {
		wf        *crossworkflow.ReferencingWorkflow
		draft     bool
		published bool
	}
	byID := make(map[int64]*agg)
	order := make([]int64, 0)
	for _, list := range lists {
		for _, item := range list {
			if item == nil {
				continue
			}
			a, ok := byID[item.WorkflowID]
			if !ok {
				cp := *item
				a = &agg{wf: &cp}
				byID[item.WorkflowID] = a
				order = append(order, item.WorkflowID)
			}
			for _, st := range item.Stages {
				if st == "draft" {
					a.draft = true
				}
				if st == "published" {
					a.published = true
				}
			}
		}
	}
	out := make([]*crossworkflow.ReferencingWorkflow, 0, len(order))
	for _, id := range order {
		a := byID[id]
		stages := make([]string, 0, 2)
		if a.draft {
			stages = append(stages, "draft")
		}
		if a.published {
			stages = append(stages, "published")
		}
		a.wf.Stages = stages
		out = append(out, a.wf)
	}
	return out
}

func (s *serviceImpl) GetConnection(ctx context.Context, id int64) (*entity.Connection, error) {
	return s.repo.GetConnection(ctx, id)
}

func (s *serviceImpl) MGetConnections(ctx context.Context, ids []int64) ([]*entity.Connection, error) {
	return s.repo.MGetConnections(ctx, ids)
}

func (s *serviceImpl) ListConnections(ctx context.Context, spaceID int64, keyword string, page, pageSize int) ([]*entity.Connection, int64, error) {
	return s.repo.ListConnections(ctx, spaceID, keyword, page, pageSize)
}

func (s *serviceImpl) TestConnection(ctx context.Context, req *TestConnectionRequest) error {
	if req == nil {
		return errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "request is required"))
	}
	if req.ConnectionID > 0 && req.Host == "" {
		cfg, _, err := s.BuildConnConfig(ctx, req.ConnectionID)
		if err != nil {
			return err
		}
		if err := s.manager.Test(ctx, cfg); err != nil {
			return errorx.New(errno.ErrDatasourceConnTestFailedCode, errorx.KV("msg", err.Error()))
		}
		return nil
	}
	dt, port, err := validateConnFields(req.DBType, req.Host, req.Port, req.DatabaseName, req.Username)
	if err != nil {
		return err
	}
	pwd := req.Password
	if pwd == "" && req.ConnectionID > 0 {
		existing, err := s.repo.GetConnection(ctx, req.ConnectionID)
		if err != nil {
			return err
		}
		if existing != nil && existing.PasswordCipher != "" {
			pwd, err = secretbox.Decrypt(existing.PasswordCipher)
			if err != nil {
				return fmt.Errorf("decrypt stored password: %w", err)
			}
		}
	}
	cfg := extdb.ConnConfig{
		ID:       req.ConnectionID,
		DBType:   dt,
		Host:     strings.TrimSpace(req.Host),
		Port:     port,
		Database: strings.TrimSpace(req.DatabaseName),
		Username: strings.TrimSpace(req.Username),
		Password: pwd,
		Options:  req.Options,
	}
	if err := s.manager.Test(ctx, cfg); err != nil {
		return errorx.New(errno.ErrDatasourceConnTestFailedCode, errorx.KV("msg", err.Error()))
	}
	return nil
}

func (s *serviceImpl) ListReferences(ctx context.Context, connID, tableID int64) ([]*crossworkflow.ReferencingWorkflow, error) {
	if tableID > 0 {
		wfSVC := crossworkflow.DefaultSVC()
		if wfSVC == nil {
			return nil, nil
		}
		return wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefDatasourceTable, tableID)
	}
	if connID > 0 {
		return s.collectConnectionRefs(ctx, connID)
	}
	return nil, nil
}

func (s *serviceImpl) BuildConnConfig(ctx context.Context, connID int64) (extdb.ConnConfig, *entity.Connection, error) {
	conn, err := s.repo.GetConnection(ctx, connID)
	if err != nil {
		return extdb.ConnConfig{}, nil, err
	}
	if conn == nil {
		return extdb.ConnConfig{}, nil, errorx.New(errno.ErrDatasourceNotFoundCode)
	}
	plain := ""
	if conn.PasswordCipher != "" {
		plain, err = secretbox.Decrypt(conn.PasswordCipher)
		if err != nil {
			return extdb.ConnConfig{}, nil, fmt.Errorf("decrypt datasource password: %w", err)
		}
	}
	cfg := extdb.ConnConfig{
		ID:       conn.ID,
		Version:  conn.UpdatedAt,
		DBType:   conn.DBType,
		Host:     conn.Host,
		Port:     conn.Port,
		Database: conn.DatabaseName,
		Username: conn.Username,
		Password: plain,
		Options:  conn.Options,
	}
	return cfg, conn, nil
}

func (s *serviceImpl) BrowseTables(ctx context.Context, connID int64, schema string) ([]entity.BrowseTableView, error) {
	cfg, _, err := s.BuildConnConfig(ctx, connID)
	if err != nil {
		return nil, err
	}
	live, err := s.manager.BrowseTables(ctx, cfg, schema)
	if err != nil {
		return nil, errorx.New(errno.ErrDatasourceUnavailableCode, errorx.KV("msg", err.Error()))
	}
	selected, err := s.repo.ListTablesByConnection(ctx, connID)
	if err != nil {
		return nil, err
	}
	type key struct{ schema, name string }
	selectedMap := make(map[key]int64, len(selected))
	for _, st := range selected {
		selectedMap[key{st.SchemaName, st.TableName}] = st.ID
	}
	out := make([]entity.BrowseTableView, 0, len(live))
	for _, t := range live {
		tid, ok := selectedMap[key{t.Schema, t.Name}]
		out = append(out, entity.BrowseTableView{
			Schema:     t.Schema,
			Name:       t.Name,
			TableType:  t.TableType,
			Comment:    t.Comment,
			IsSelected: ok,
			TableID:    tid,
		})
	}
	return out, nil
}

func (s *serviceImpl) SelectTables(ctx context.Context, connID int64, items []entity.SelectedTable) ([]*entity.SelectedTable, error) {
	conn, err := s.repo.GetConnection(ctx, connID)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, errorx.New(errno.ErrDatasourceNotFoundCode)
	}
	return s.repo.SelectTables(ctx, conn.ID, conn.SpaceID, items)
}

func (s *serviceImpl) UnselectTable(ctx context.Context, tableID int64) error {
	tbl, err := s.repo.GetTable(ctx, tableID)
	if err != nil {
		return err
	}
	if tbl == nil {
		return errorx.New(errno.ErrDatasourceTableNotFoundCode)
	}
	if wfSVC := crossworkflow.DefaultSVC(); wfSVC != nil {
		refs, err := wfSVC.ListReferencingWorkflows(ctx, crossworkflow.ResourceRefDatasourceTable, tableID)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return &entity.ResourceInUseError{
				Message:              fmt.Sprintf("数据表仍被 %d 个工作流引用（含草稿或已发布版本），请先移除引用并重新发布后再取消勾选", len(refs)),
				ReferencingWorkflows: refs,
			}
		}
	}
	return s.repo.UnselectTable(ctx, tableID)
}

func (s *serviceImpl) GetTable(ctx context.Context, tableID int64) (*entity.SelectedTable, error) {
	return s.repo.GetTable(ctx, tableID)
}

func (s *serviceImpl) MGetTables(ctx context.Context, tableIDs []int64) ([]*entity.SelectedTable, error) {
	return s.repo.MGetTables(ctx, tableIDs)
}

func (s *serviceImpl) ListTables(ctx context.Context, spaceID, connID int64) ([]*entity.SelectedTable, error) {
	if connID > 0 {
		return s.repo.ListTablesByConnection(ctx, connID)
	}
	if spaceID > 0 {
		return s.repo.ListTablesBySpace(ctx, spaceID)
	}
	return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "space_id or connection_id is required"))
}

func (s *serviceImpl) DescribeTable(ctx context.Context, tableID int64, forceRefresh bool) (*entity.SelectedTable, []extdb.ColumnInfo, error) {
	tbl, err := s.repo.GetTable(ctx, tableID)
	if err != nil {
		return nil, nil, err
	}
	if tbl == nil {
		return nil, nil, errorx.New(errno.ErrDatasourceTableNotFoundCode)
	}
	cfg, _, err := s.BuildConnConfig(ctx, tbl.ConnectionID)
	if err != nil {
		return nil, nil, err
	}
	cols, err := s.manager.DescribeTable(ctx, cfg, tbl.SchemaName, tbl.TableName, forceRefresh)
	if err != nil {
		return tbl, nil, mapExtDBErrno(err)
	}
	return tbl, cols, nil
}

func mapExtDBErrno(err error) error {
	if err == nil {
		return nil
	}
	var ce *extdb.Error
	if ok := asExtDBError(err, &ce); ok {
		switch ce.Kind {
		case extdb.ErrKindTimeout:
			return errorx.New(errno.ErrDatasourceTimeoutCode, errorx.KV("msg", ce.Message))
		case extdb.ErrKindObjectNotFound:
			return errorx.New(errno.ErrDatasourceObjectNotFoundCode, errorx.KV("msg", ce.Message))
		case extdb.ErrKindUnavailable:
			return errorx.New(errno.ErrDatasourceUnavailableCode, errorx.KV("msg", ce.Message))
		default:
			return errorx.New(errno.ErrDatasourceExecFailedCode, errorx.KV("msg", ce.Message))
		}
	}
	return errorx.New(errno.ErrDatasourceExecFailedCode, errorx.KV("msg", err.Error()))
}

func asExtDBError(err error, target **extdb.Error) bool {
	if e, ok := err.(*extdb.Error); ok {
		*target = e
		return true
	}
	return false
}

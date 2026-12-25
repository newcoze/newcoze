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
	"errors"
	"fmt"

	crossdatasource "github.com/newcoze/newcoze/backend/crossdomain/datasource"
	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/domain/datasource/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type executorImpl struct {
	svc service.Service
}

func InitDomainService(svc service.Service) crossdatasource.Executor {
	return &executorImpl{svc: svc}
}

func (e *executorImpl) resolveTableAndConn(ctx context.Context, spaceID, connID, tableID int64) (extdb.ConnConfig, extdb.TableRef, error) {
	if tableID <= 0 {
		return extdb.ConnConfig{}, extdb.TableRef{}, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "table_id is required"))
	}
	tbl, err := e.svc.GetTable(ctx, tableID)
	if err != nil {
		return extdb.ConnConfig{}, extdb.TableRef{}, err
	}
	if tbl == nil {
		return extdb.ConnConfig{}, extdb.TableRef{}, errorx.New(errno.ErrDatasourceTableNotFoundCode)
	}
	if connID > 0 && tbl.ConnectionID != connID {
		return extdb.ConnConfig{}, extdb.TableRef{}, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "table does not belong to specified connection"))
	}
	if spaceID > 0 && tbl.SpaceID != spaceID {
		return extdb.ConnConfig{}, extdb.TableRef{}, fmt.Errorf("%w: datasource table %d", permission.ErrSpaceMismatch, tableID)
	}
	cfg, conn, err := e.svc.BuildConnConfig(ctx, tbl.ConnectionID)
	if err != nil {
		return extdb.ConnConfig{}, extdb.TableRef{}, err
	}
	if spaceID > 0 && conn.SpaceID != spaceID {
		return extdb.ConnConfig{}, extdb.TableRef{}, fmt.Errorf("%w: datasource connection %d", permission.ErrSpaceMismatch, conn.ID)
	}
	return cfg, extdb.TableRef{Schema: tbl.SchemaName, Name: tbl.TableName}, nil
}

func mapExecError(err error) error {
	if err == nil {
		return nil
	}
	var ce *extdb.Error
	if errors.As(err, &ce) {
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

func (e *executorImpl) Query(ctx context.Context, req *crossdatasource.QueryRequest) (*extdb.QueryResult, error) {
	cfg, ref, err := e.resolveTableAndConn(ctx, req.SpaceID, req.ConnectionID, req.TableID)
	if err != nil {
		return nil, err
	}
	res, err := e.svc.ExtDBManager().ExecuteSelect(ctx, cfg, extdb.SelectSpec{
		Table:      ref,
		Fields:     req.Fields,
		Distinct:   req.Distinct,
		Conditions: req.Conditions,
		OrderBy:    req.OrderBy,
		Limit:      req.Limit,
		Offset:     req.Offset,
	})
	if err != nil {
		return nil, mapExecError(err)
	}
	return res, nil
}

func (e *executorImpl) Insert(ctx context.Context, req *crossdatasource.InsertRequest) (*extdb.QueryResult, error) {
	cfg, ref, err := e.resolveTableAndConn(ctx, req.SpaceID, req.ConnectionID, req.TableID)
	if err != nil {
		return nil, err
	}
	res, err := e.svc.ExtDBManager().ExecuteInsert(ctx, cfg, extdb.InsertSpec{
		Table:  ref,
		Fields: req.Fields,
	})
	if err != nil {
		return nil, mapExecError(err)
	}
	return res, nil
}

func (e *executorImpl) Update(ctx context.Context, req *crossdatasource.UpdateRequest) (*extdb.QueryResult, error) {
	cfg, ref, err := e.resolveTableAndConn(ctx, req.SpaceID, req.ConnectionID, req.TableID)
	if err != nil {
		return nil, err
	}
	res, err := e.svc.ExtDBManager().ExecuteUpdate(ctx, cfg, extdb.UpdateSpec{
		Table:      ref,
		Fields:     req.Fields,
		Conditions: req.Conditions,
	})
	if err != nil {
		return nil, mapExecError(err)
	}
	return res, nil
}

func (e *executorImpl) Delete(ctx context.Context, req *crossdatasource.DeleteRequest) (*extdb.QueryResult, error) {
	cfg, ref, err := e.resolveTableAndConn(ctx, req.SpaceID, req.ConnectionID, req.TableID)
	if err != nil {
		return nil, err
	}
	res, err := e.svc.ExtDBManager().ExecuteDelete(ctx, cfg, extdb.DeleteSpec{
		Table:      ref,
		Conditions: req.Conditions,
	})
	if err != nil {
		return nil, mapExecError(err)
	}
	return res, nil
}

func (e *executorImpl) CustomSQL(ctx context.Context, req *crossdatasource.CustomSQLRequest) (*extdb.QueryResult, error) {
	if req.ConnectionID <= 0 {
		return nil, errorx.New(errno.ErrDatasourceInvalidParamCode, errorx.KV("msg", "connection_id is required"))
	}
	cfg, conn, err := e.svc.BuildConnConfig(ctx, req.ConnectionID)
	if err != nil {
		return nil, err
	}
	if req.SpaceID > 0 && conn.SpaceID != req.SpaceID {
		return nil, fmt.Errorf("%w: datasource connection %d", permission.ErrSpaceMismatch, req.ConnectionID)
	}
	res, err := e.svc.ExtDBManager().ExecuteCustomSQL(ctx, cfg, req.SQLTemplate, req.Params)
	if err != nil {
		return nil, mapExecError(err)
	}
	return res, nil
}

func (e *executorImpl) MGetConnections(ctx context.Context, ids []int64) ([]*entity.Connection, error) {
	return e.svc.MGetConnections(ctx, ids)
}

func (e *executorImpl) MGetTables(ctx context.Context, tableIDs []int64) ([]*entity.SelectedTable, error) {
	return e.svc.MGetTables(ctx, tableIDs)
}

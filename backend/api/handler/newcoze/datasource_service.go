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

package newcoze

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/newcoze/newcoze/backend/application/base/ctxutil"
	appdatasource "github.com/newcoze/newcoze/backend/application/datasource"
	"github.com/newcoze/newcoze/backend/domain/datasource/entity"
	"github.com/newcoze/newcoze/backend/domain/datasource/service"
	"github.com/newcoze/newcoze/backend/domain/permission"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/pkg/errorx"
	"github.com/newcoze/newcoze/backend/types/errno"
)

type DatasourceConnectionDTO struct {
	ID           string            `json:"id"`
	SpaceID      string            `json:"space_id"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	IconURI      string            `json:"icon_uri"`
	IconURL      string            `json:"icon_url"`
	DBType       string            `json:"db_type"`
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	DatabaseName string            `json:"database_name"`
	Username     string            `json:"username"`
	HasPassword  bool              `json:"has_password"`
	Options      extdb.ConnOptions `json:"options"`
	TableCount   int64             `json:"table_count"`
	CreatorID    string            `json:"creator_id"`
	CreatedAt    int64             `json:"created_at"`
	UpdatedAt    int64             `json:"updated_at"`
}

type DatasourceTableDTO struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connection_id"`
	SpaceID      string `json:"space_id"`
	SchemaName   string `json:"schema_name"`
	TableName    string `json:"table_name"`
	Description  string `json:"description"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

func toConnDTO(ctx context.Context, c *entity.Connection) DatasourceConnectionDTO {
	return DatasourceConnectionDTO{
		ID:           strconv.FormatInt(c.ID, 10),
		SpaceID:      strconv.FormatInt(c.SpaceID, 10),
		Name:         c.Name,
		Description:  c.Description,
		IconURI:      c.IconURI,
		IconURL:      signIconURL(ctx, c.IconURI),
		DBType:       string(c.DBType),
		Host:         c.Host,
		Port:         c.Port,
		DatabaseName: c.DatabaseName,
		Username:     c.Username,
		HasPassword:  c.PasswordCipher != "",
		Options:      c.Options,
		TableCount:   c.TableCount,
		CreatorID:    strconv.FormatInt(c.CreatorID, 10),
		CreatedAt:    c.CreatedAt,
		UpdatedAt:    c.UpdatedAt,
	}
}

func toTableDTO(t *entity.SelectedTable) DatasourceTableDTO {
	return DatasourceTableDTO{
		ID:           strconv.FormatInt(t.ID, 10),
		ConnectionID: strconv.FormatInt(t.ConnectionID, 10),
		SpaceID:      strconv.FormatInt(t.SpaceID, 10),
		SchemaName:   t.SchemaName,
		TableName:    t.TableName,
		Description:  t.Description,
		CreatedAt:    t.CreatedAt,
		UpdatedAt:    t.UpdatedAt,
	}
}

func parseIDStr(s string) int64 {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func writeDatasourceErr(c *app.RequestContext, err error) {
	var inUse *entity.ResourceInUseError
	if errors.As(err, &inUse) {
		c.JSON(http.StatusOK, map[string]any{
			"code": errno.ErrDatasourceInUseCode,
			"msg":  inUse.Error(),
			"data": map[string]any{
				"referencing_workflows": inUse.ReferencingWorkflows,
			},
		})
		return
	}
	var statusErr errorx.StatusError
	if errors.As(err, &statusErr) {
		c.JSON(http.StatusOK, map[string]any{
			"code": statusErr.Code(),
			"msg":  statusErr.Msg(),
		})
		return
	}
	if errors.Is(err, permission.ErrForbidden) || errors.Is(err, permission.ErrSpaceMismatch) {
		errJSON(c, http.StatusForbidden, err.Error())
		return
	}
	errJSON(c, http.StatusBadRequest, err.Error())
}

func requireDatasourceConnAccess(ctx context.Context, connID int64, action permission.Action) (*entity.Connection, error) {
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil {
		return nil, permission.ErrForbidden
	}
	conn, err := appdatasource.DatasourceSVC.DomainSVC.GetConnection(ctx, connID)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, errorx.New(errno.ErrDatasourceNotFoundCode)
	}
	if err := permission.RequireSpaceRole(ctx, conn.SpaceID, *uid, action); err != nil {
		return nil, err
	}
	return conn, nil
}

func requireDatasourceTableAccess(ctx context.Context, tableID int64, action permission.Action) (*entity.SelectedTable, error) {
	uid := ctxutil.GetUIDFromCtx(ctx)
	if uid == nil {
		return nil, permission.ErrForbidden
	}
	tbl, err := appdatasource.DatasourceSVC.DomainSVC.GetTable(ctx, tableID)
	if err != nil {
		return nil, err
	}
	if tbl == nil {
		return nil, errorx.New(errno.ErrDatasourceTableNotFoundCode)
	}
	if err := permission.RequireSpaceRole(ctx, tbl.SpaceID, *uid, action); err != nil {
		return nil, err
	}
	return tbl, nil
}

func DatasourceCreateConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID      string            `json:"space_id"`
		Name         string            `json:"name"`
		Description  string            `json:"description"`
		IconURI      string            `json:"icon_uri"`
		DBType       string            `json:"db_type"`
		Host         string            `json:"host"`
		Port         int               `json:"port"`
		DatabaseName string            `json:"database_name"`
		Username     string            `json:"username"`
		Password     string            `json:"password"`
		Options      extdb.ConnOptions `json:"options"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	uid := ctxutil.GetUIDFromCtx(ctx)
	spaceID := parseIDStr(req.SpaceID)
	if uid == nil || spaceID <= 0 {
		errJSON(c, http.StatusBadRequest, "space_id is required")
		return
	}
	if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	conn, err := appdatasource.DatasourceSVC.DomainSVC.CreateConnection(ctx, &service.CreateConnectionRequest{
		SpaceID:      spaceID,
		CreatorID:    *uid,
		Name:         req.Name,
		Description:  req.Description,
		IconURI:      req.IconURI,
		DBType:       req.DBType,
		Host:         req.Host,
		Port:         req.Port,
		DatabaseName: req.DatabaseName,
		Username:     req.Username,
		Password:     req.Password,
		Options:      req.Options,
	})
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"connection": toConnDTO(ctx, conn)})
}

func DatasourceUpdateConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		Description  string            `json:"description"`
		IconURI      string            `json:"icon_uri"`
		DBType       string            `json:"db_type"`
		Host         string            `json:"host"`
		Port         int               `json:"port"`
		DatabaseName string            `json:"database_name"`
		Username     string            `json:"username"`
		Password     string            `json:"password"`
		Options      extdb.ConnOptions `json:"options"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ID)
	if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	conn, err := appdatasource.DatasourceSVC.DomainSVC.UpdateConnection(ctx, &service.UpdateConnectionRequest{
		ID:           connID,
		Name:         req.Name,
		Description:  req.Description,
		IconURI:      req.IconURI,
		DBType:       req.DBType,
		Host:         req.Host,
		Port:         req.Port,
		DatabaseName: req.DatabaseName,
		Username:     req.Username,
		Password:     req.Password,
		Options:      req.Options,
	})
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"connection": toConnDTO(ctx, conn)})
}

func DatasourceDeleteConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ID string `json:"id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ID)
	if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	if err := appdatasource.DatasourceSVC.DomainSVC.DeleteConnection(ctx, connID); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"deleted": true})
}

func DatasourceGetConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ID string `json:"id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	conn, err := requireDatasourceConnAccess(ctx, parseIDStr(req.ID), permission.ActionRead)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"connection": toConnDTO(ctx, conn)})
}

func DatasourceListConnections(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID  string `json:"space_id"`
		Keyword  string `json:"keyword"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	uid := ctxutil.GetUIDFromCtx(ctx)
	spaceID := parseIDStr(req.SpaceID)
	if uid == nil || spaceID <= 0 {
		errJSON(c, http.StatusBadRequest, "space_id is required")
		return
	}
	if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionRead); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	rows, total, err := appdatasource.DatasourceSVC.DomainSVC.ListConnections(ctx, spaceID, req.Keyword, req.Page, req.PageSize)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	list := make([]DatasourceConnectionDTO, 0, len(rows))
	for _, r := range rows {
		list = append(list, toConnDTO(ctx, r))
	}
	okJSON(c, map[string]any{"list": list, "total": total})
}

func DatasourceTestConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID      string            `json:"space_id"`
		ConnectionID string            `json:"connection_id"`
		DBType       string            `json:"db_type"`
		Host         string            `json:"host"`
		Port         int               `json:"port"`
		DatabaseName string            `json:"database_name"`
		Username     string            `json:"username"`
		Password     string            `json:"password"`
		Options      extdb.ConnOptions `json:"options"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ConnectionID)
	if connID > 0 {
		if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionWrite); err != nil {
			writeDatasourceErr(c, err)
			return
		}
	} else {
		uid := ctxutil.GetUIDFromCtx(ctx)
		spaceID := parseIDStr(req.SpaceID)
		if uid == nil || spaceID <= 0 {
			errJSON(c, http.StatusBadRequest, "space_id or connection_id is required")
			return
		}
		if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionWrite); err != nil {
			writeDatasourceErr(c, err)
			return
		}
	}
	if err := appdatasource.DatasourceSVC.DomainSVC.TestConnection(ctx, &service.TestConnectionRequest{
		ConnectionID: connID,
		DBType:       req.DBType,
		Host:         req.Host,
		Port:         req.Port,
		DatabaseName: req.DatabaseName,
		Username:     req.Username,
		Password:     req.Password,
		Options:      req.Options,
	}); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"ok": true})
}

func DatasourceConnectionReferences(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ConnectionID string `json:"connection_id"`
		TableID      string `json:"table_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ConnectionID)
	tableID := parseIDStr(req.TableID)
	if tableID > 0 {
		if _, err := requireDatasourceTableAccess(ctx, tableID, permission.ActionRead); err != nil {
			writeDatasourceErr(c, err)
			return
		}
	} else if connID > 0 {
		if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionRead); err != nil {
			writeDatasourceErr(c, err)
			return
		}
	}
	refs, err := appdatasource.DatasourceSVC.DomainSVC.ListReferences(ctx, connID, tableID)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"referencing_workflows": refs})
}

func DatasourceBrowseTables(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ConnectionID string `json:"connection_id"`
		SchemaName   string `json:"schema_name"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ConnectionID)
	if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	tables, err := appdatasource.DatasourceSVC.DomainSVC.BrowseTables(ctx, connID, req.SchemaName)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"tables": tables})
}

func DatasourceSelectTables(ctx context.Context, c *app.RequestContext) {
	var req struct {
		ConnectionID string `json:"connection_id"`
		Tables       []struct {
			SchemaName  string `json:"schema_name"`
			TableName   string `json:"table_name"`
			Description string `json:"description"`
		} `json:"tables"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ConnectionID)
	if _, err := requireDatasourceConnAccess(ctx, connID, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	items := make([]entity.SelectedTable, 0, len(req.Tables))
	for _, t := range req.Tables {
		items = append(items, entity.SelectedTable{
			SchemaName:  t.SchemaName,
			TableName:   t.TableName,
			Description: t.Description,
		})
	}
	selected, err := appdatasource.DatasourceSVC.DomainSVC.SelectTables(ctx, connID, items)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	list := make([]DatasourceTableDTO, 0, len(selected))
	for _, s := range selected {
		list = append(list, toTableDTO(s))
	}
	okJSON(c, map[string]any{"tables": list})
}

func DatasourceUnselectTable(ctx context.Context, c *app.RequestContext) {
	var req struct {
		TableID string `json:"table_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	tableID := parseIDStr(req.TableID)
	if _, err := requireDatasourceTableAccess(ctx, tableID, permission.ActionWrite); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	if err := appdatasource.DatasourceSVC.DomainSVC.UnselectTable(ctx, tableID); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	okJSON(c, map[string]any{"deleted": true})
}

func DatasourceListTables(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID      string `json:"space_id"`
		ConnectionID string `json:"connection_id"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	connID := parseIDStr(req.ConnectionID)
	spaceID := parseIDStr(req.SpaceID)
	if connID > 0 {
		conn, err := requireDatasourceConnAccess(ctx, connID, permission.ActionRead)
		if err != nil {
			writeDatasourceErr(c, err)
			return
		}
		spaceID = conn.SpaceID
	} else if spaceID > 0 {
		uid := ctxutil.GetUIDFromCtx(ctx)
		if uid == nil {
			writeDatasourceErr(c, permission.ErrForbidden)
			return
		}
		if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionRead); err != nil {
			writeDatasourceErr(c, err)
			return
		}
	}
	rows, err := appdatasource.DatasourceSVC.DomainSVC.ListTables(ctx, spaceID, connID)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	list := make([]DatasourceTableDTO, 0, len(rows))
	for _, r := range rows {
		list = append(list, toTableDTO(r))
	}
	okJSON(c, map[string]any{"tables": list})
}

func DatasourceDescribeTable(ctx context.Context, c *app.RequestContext) {
	var req struct {
		TableID      string `json:"table_id"`
		ForceRefresh bool   `json:"force_refresh"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	tableID := parseIDStr(req.TableID)
	if _, err := requireDatasourceTableAccess(ctx, tableID, permission.ActionRead); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	tbl, cols, err := appdatasource.DatasourceSVC.DomainSVC.DescribeTable(ctx, tableID, req.ForceRefresh)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	conn, _ := appdatasource.DatasourceSVC.DomainSVC.GetConnection(ctx, tbl.ConnectionID)
	var connDTO *DatasourceConnectionDTO
	if conn != nil {
		dto := toConnDTO(ctx, conn)
		connDTO = &dto
	}
	okJSON(c, map[string]any{
		"table":      toTableDTO(tbl),
		"connection": connDTO,
		"columns":    cols,
	})
}

func DatasourceMGetTables(ctx context.Context, c *app.RequestContext) {
	var req struct {
		SpaceID  string   `json:"space_id"`
		TableIDs []string `json:"table_ids"`
	}
	if err := c.BindJSON(&req); err != nil {
		errJSON(c, http.StatusBadRequest, err.Error())
		return
	}
	uid := ctxutil.GetUIDFromCtx(ctx)
	spaceID := parseIDStr(req.SpaceID)
	if uid == nil || spaceID <= 0 {
		errJSON(c, http.StatusBadRequest, "space_id is required")
		return
	}
	if err := permission.RequireSpaceRole(ctx, spaceID, *uid, permission.ActionRead); err != nil {
		writeDatasourceErr(c, err)
		return
	}
	ids := make([]int64, 0, len(req.TableIDs))
	for _, s := range req.TableIDs {
		if id := parseIDStr(s); id > 0 {
			ids = append(ids, id)
		}
	}
	rows, err := appdatasource.DatasourceSVC.DomainSVC.MGetTables(ctx, ids)
	if err != nil {
		writeDatasourceErr(c, err)
		return
	}
	list := make([]DatasourceTableDTO, 0, len(rows))
	for _, r := range rows {
		if r.SpaceID == spaceID {
			list = append(list, toTableDTO(r))
		}
	}
	okJSON(c, map[string]any{"tables": list})
}

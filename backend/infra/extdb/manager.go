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
	"container/list"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	defaultMaxPools        = 256
	defaultDescribeTTL     = 5 * time.Second
	defaultConnMaxIdleTime = 5 * time.Minute
	defaultConnMaxLifetime = 30 * time.Minute
)

type poolEntry struct {
	connID  int64
	version int64
	db      *sql.DB
	dialect Dialect
	elem    *list.Element
}

type describeCacheEntry struct {
	cols      []ColumnInfo
	expiresAt time.Time
}

// Manager manages isolated per-connection *sql.DB pools, circuit breakers,
// singleflight real-time schema introspection, and protected execution.
type Manager struct {
	mu          sync.Mutex
	pools       map[int64]*poolEntry
	lru         *list.List
	maxPools    int
	breakers    map[int64]*circuitBreaker
	sf          singleflight.Group
	descCacheMu sync.RWMutex
	descCache   map[string]describeCacheEntry
}

// NewManager creates a Manager with bounded LRU pool caching.
func NewManager() *Manager {
	return &Manager{
		pools:     make(map[int64]*poolEntry),
		lru:       list.New(),
		maxPools:  defaultMaxPools,
		breakers:  make(map[int64]*circuitBreaker),
		descCache: make(map[string]describeCacheEntry),
	}
}

func (m *Manager) getBreaker(connID int64) *circuitBreaker {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.breakers[connID]
	if !ok {
		b = newCircuitBreaker()
		m.breakers[connID] = b
	}
	return b
}

func (m *Manager) getOrOpenPool(cfg ConnConfig) (*sql.DB, Dialect, error) {
	dialect, err := GetDialect(cfg.DBType)
	if err != nil {
		return nil, nil, err
	}

	m.mu.Lock()
	if entry, ok := m.pools[cfg.ID]; ok {
		if entry.version == cfg.Version {
			m.lru.MoveToFront(entry.elem)
			m.mu.Unlock()
			return entry.db, entry.dialect, nil
		}
		// Config changed; evict stale pool immediately.
		delete(m.pools, cfg.ID)
		m.lru.Remove(entry.elem)
		_ = entry.db.Close()
	}
	m.mu.Unlock()

	db, err := dialect.OpenDB(cfg)
	if err != nil {
		return nil, dialect, err
	}
	maxOpen := cfg.Options.EffectiveMaxOpenConns()
	db.SetMaxOpenConns(maxOpen)
	if maxOpen < DefaultMaxIdleConns {
		db.SetMaxIdleConns(maxOpen)
	} else {
		db.SetMaxIdleConns(DefaultMaxIdleConns)
	}
	db.SetConnMaxIdleTime(defaultConnMaxIdleTime)
	db.SetConnMaxLifetime(defaultConnMaxLifetime)

	m.mu.Lock()
	// Another goroutine may have won the race.
	if existing, ok := m.pools[cfg.ID]; ok && existing.version == cfg.Version {
		m.lru.MoveToFront(existing.elem)
		m.mu.Unlock()
		_ = db.Close()
		return existing.db, existing.dialect, nil
	}
	entry := &poolEntry{
		connID:  cfg.ID,
		version: cfg.Version,
		db:      db,
		dialect: dialect,
	}
	entry.elem = m.lru.PushFront(entry)
	m.pools[cfg.ID] = entry

	for m.lru.Len() > m.maxPools {
		back := m.lru.Back()
		if back == nil {
			break
		}
		old := back.Value.(*poolEntry)
		m.lru.Remove(back)
		delete(m.pools, old.connID)
		go func(d *sql.DB) { _ = d.Close() }(old.db)
	}
	m.mu.Unlock()

	return db, dialect, nil
}

// Invalidate closes and drops the cached pool and resets the circuit breaker for connID.
func (m *Manager) Invalidate(connID int64) {
	m.mu.Lock()
	var oldDB *sql.DB
	if entry, ok := m.pools[connID]; ok {
		oldDB = entry.db
		delete(m.pools, connID)
		m.lru.Remove(entry.elem)
	}
	if b, ok := m.breakers[connID]; ok {
		b.Reset()
	}
	m.mu.Unlock()

	if oldDB != nil {
		_ = oldDB.Close()
	}
	m.invalidateDescribeCache(connID)
}

func (m *Manager) invalidateDescribeCache(connID int64) {
	prefix := fmt.Sprintf("%d:", connID)
	m.descCacheMu.Lock()
	for k := range m.descCache {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(m.descCache, k)
		}
	}
	m.descCacheMu.Unlock()
}

// CloseAll gracefully closes every cached external database pool.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	dbs := make([]*sql.DB, 0, len(m.pools))
	for id, entry := range m.pools {
		dbs = append(dbs, entry.db)
		delete(m.pools, id)
	}
	m.lru.Init()
	m.mu.Unlock()

	for _, db := range dbs {
		_ = db.Close()
	}
}

// Test verifies connectivity using a one-shot connection that is NEVER placed in the pool.
func (m *Manager) Test(ctx context.Context, cfg ConnConfig) error {
	dialect, err := GetDialect(cfg.DBType)
	if err != nil {
		return NewClassifiedError(ErrKindUnavailable, err.Error(), cfg.secrets()...)
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	_, err = Protect(ctx, dialect, cfg.secrets(), func(pCtx context.Context) (struct{}, error) {
		db, openErr := dialect.OpenDB(cfg)
		if openErr != nil {
			return struct{}{}, openErr
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(0)
		var dummy any
		if qErr := db.QueryRowContext(pCtx, dialect.PingSQL()).Scan(&dummy); qErr != nil {
			return struct{}{}, qErr
		}
		return struct{}{}, nil
	})
	return err
}

func (m *Manager) runProtected(ctx context.Context, cfg ConnConfig, fn func(pCtx context.Context, db *sql.DB, dialect Dialect) (*QueryResult, error)) (*QueryResult, error) {
	dialect, err := GetDialect(cfg.DBType)
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, err.Error(), cfg.secrets()...)
	}
	breaker := m.getBreaker(cfg.ID)
	if !breaker.Allow() {
		return nil, NewClassifiedError(ErrKindUnavailable, "circuit breaker open; target database temporarily unavailable")
	}
	res, err := Protect(ctx, dialect, cfg.secrets(), func(pCtx context.Context) (*QueryResult, error) {
		db, d, openErr := m.getOrOpenPool(cfg)
		if openErr != nil {
			return nil, openErr
		}
		return fn(pCtx, db, d)
	})
	if err != nil {
		if errors.Is(err, ErrDBUnavailable) {
			breaker.RecordUnavailableFailure()
		} else {
			breaker.ReleaseHalfOpenProbe()
		}
		return nil, err
	}
	breaker.RecordSuccess()
	return res, nil
}

// BrowseTables lists tables/views in the external database schema in real time.
func (m *Manager) BrowseTables(ctx context.Context, cfg ConnConfig, schema string) ([]TableInfo, error) {
	dialect, err := GetDialect(cfg.DBType)
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, err.Error(), cfg.secrets()...)
	}
	if strings.TrimSpace(schema) == "" {
		schema = cfg.Options.DefaultSchema
	}
	return Protect(ctx, dialect, cfg.secrets(), func(pCtx context.Context) ([]TableInfo, error) {
		db, d, openErr := m.getOrOpenPool(cfg)
		if openErr != nil {
			return nil, openErr
		}
		return d.BrowseTables(pCtx, db, schema)
	})
}

// DescribeTable introspects a table's columns in real time using singleflight coalescing
// and a short 5-second micro-cache (bypassed when forceRefresh is true).
func (m *Manager) DescribeTable(ctx context.Context, cfg ConnConfig, schema, table string, forceRefresh bool) ([]ColumnInfo, error) {
	dialect, err := GetDialect(cfg.DBType)
	if err != nil {
		return nil, NewClassifiedError(ErrKindUnavailable, err.Error(), cfg.secrets()...)
	}
	if strings.TrimSpace(schema) == "" {
		schema = cfg.Options.DefaultSchema
	}
	cacheKey := fmt.Sprintf("%d:%d:%s:%s", cfg.ID, cfg.Version, schema, table)
	if !forceRefresh {
		m.descCacheMu.RLock()
		entry, ok := m.descCache[cacheKey]
		m.descCacheMu.RUnlock()
		if ok && time.Now().Before(entry.expiresAt) {
			return entry.cols, nil
		}
	}

	val, err, _ := m.sf.Do(cacheKey, func() (any, error) {
		return Protect(ctx, dialect, cfg.secrets(), func(pCtx context.Context) ([]ColumnInfo, error) {
			db, d, openErr := m.getOrOpenPool(cfg)
			if openErr != nil {
				return nil, openErr
			}
			return d.DescribeTable(pCtx, db, schema, table)
		})
	})
	if err != nil {
		return nil, err
	}
	cols := val.([]ColumnInfo)
	m.descCacheMu.Lock()
	m.descCache[cacheKey] = describeCacheEntry{
		cols:      cols,
		expiresAt: time.Now().Add(defaultDescribeTTL),
	}
	m.descCacheMu.Unlock()
	return cols, nil
}

// ExecuteSelect runs a structured SELECT query inside Protect with streaming truncation.
func (m *Manager) ExecuteSelect(ctx context.Context, cfg ConnConfig, spec SelectSpec) (*QueryResult, error) {
	return m.runProtected(ctx, cfg, func(pCtx context.Context, db *sql.DB, d Dialect) (*QueryResult, error) {
		querySQL, args, err := d.BuildSelect(spec)
		if err != nil {
			return nil, err
		}
		maxRows := cfg.Options.EffectiveMaxRows()
		if spec.Limit > 0 && spec.Limit < maxRows {
			maxRows = spec.Limit
		}
		return execQueryWithOptionalTx(pCtx, db, d, querySQL, args, maxRows, cfg.Options.EffectiveMaxBytes())
	})
}

// ExecuteInsert runs a structured INSERT statement inside Protect.
func (m *Manager) ExecuteInsert(ctx context.Context, cfg ConnConfig, spec InsertSpec) (*QueryResult, error) {
	return m.runProtected(ctx, cfg, func(pCtx context.Context, db *sql.DB, d Dialect) (*QueryResult, error) {
		sqlStr, args, err := d.BuildInsert(spec)
		if err != nil {
			return nil, err
		}
		return execNonQueryWithOptionalTx(pCtx, db, d, sqlStr, args)
	})
}

// ExecuteUpdate runs a structured UPDATE statement inside Protect.
func (m *Manager) ExecuteUpdate(ctx context.Context, cfg ConnConfig, spec UpdateSpec) (*QueryResult, error) {
	return m.runProtected(ctx, cfg, func(pCtx context.Context, db *sql.DB, d Dialect) (*QueryResult, error) {
		sqlStr, args, err := d.BuildUpdate(spec)
		if err != nil {
			return nil, err
		}
		return execNonQueryWithOptionalTx(pCtx, db, d, sqlStr, args)
	})
}

// ExecuteDelete runs a structured DELETE statement inside Protect.
func (m *Manager) ExecuteDelete(ctx context.Context, cfg ConnConfig, spec DeleteSpec) (*QueryResult, error) {
	return m.runProtected(ctx, cfg, func(pCtx context.Context, db *sql.DB, d Dialect) (*QueryResult, error) {
		sqlStr, args, err := d.BuildDelete(spec)
		if err != nil {
			return nil, err
		}
		return execNonQueryWithOptionalTx(pCtx, db, d, sqlStr, args)
	})
}

// ExecuteCustomSQL renders all {{var}} templates as bound parameters and runs the SQL safely.
func (m *Manager) ExecuteCustomSQL(ctx context.Context, cfg ConnConfig, sqlTemplate string, params map[string]any) (*QueryResult, error) {
	return m.runProtected(ctx, cfg, func(pCtx context.Context, db *sql.DB, d Dialect) (*QueryResult, error) {
		renderedSQL, args, err := RenderCustomSQL(d, sqlTemplate, params)
		if err != nil {
			return nil, err
		}
		if d.RequiresTxForTimeout() {
			tx, err := db.BeginTx(pCtx, nil)
			if err != nil {
				return nil, err
			}
			defer func() { _ = tx.Rollback() }()
			_ = d.ApplyTimeout(pCtx, tx)
			res, err := execAnySQL(pCtx, tx.QueryContext, tx.ExecContext, renderedSQL, args, cfg.Options.EffectiveMaxRows(), cfg.Options.EffectiveMaxBytes())
			if err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			return res, nil
		}
		return execAnySQL(pCtx, db.QueryContext, db.ExecContext, renderedSQL, args, cfg.Options.EffectiveMaxRows(), cfg.Options.EffectiveMaxBytes())
	})
}

func execQueryWithOptionalTx(ctx context.Context, db *sql.DB, d Dialect, querySQL string, args []any, maxRows, maxBytes int) (*QueryResult, error) {
	if d.RequiresTxForTimeout() {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		_ = d.ApplyTimeout(ctx, tx)
		rows, err := tx.QueryContext(ctx, querySQL, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		res, err := ScanRows(rows, maxRows, maxBytes)
		if err != nil {
			return nil, err
		}
		_ = tx.Commit()
		return res, nil
	}
	rows, err := db.QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return ScanRows(rows, maxRows, maxBytes)
}

func execNonQueryWithOptionalTx(ctx context.Context, db *sql.DB, d Dialect, sqlStr string, args []any) (*QueryResult, error) {
	var affected int64
	if d.RequiresTxForTimeout() {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		_ = d.ApplyTimeout(ctx, tx)
		res, err := tx.ExecContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		affected, _ = res.RowsAffected()
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	} else {
		res, err := db.ExecContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		affected, _ = res.RowsAffected()
	}
	return &QueryResult{Rows: []map[string]any{}, RowNum: affected}, nil
}

func isRowReturningSQL(sqlStr string) bool {
	s := sqlStr
	for {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "--") {
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = s[idx+1:]
				continue
			}
			return false
		}
		if strings.HasPrefix(s, "/*") {
			if idx := strings.Index(s, "*/"); idx >= 0 {
				s = s[idx+2:]
				continue
			}
			return false
		}
		break
	}
	upper := strings.ToUpper(s)
	for _, kw := range []string{"SELECT", "WITH", "SHOW", "EXPLAIN", "DESC", "DESCRIBE", "VALUES", "PRAGMA"} {
		if strings.HasPrefix(upper, kw) {
			if len(upper) == len(kw) || upper[len(kw)] == ' ' || upper[len(kw)] == '\t' || upper[len(kw)] == '\n' || upper[len(kw)] == '\r' || upper[len(kw)] == '(' {
				return true
			}
		}
	}
	return strings.Contains(upper, " RETURNING ") || strings.Contains(upper, "\nRETURNING ") || strings.Contains(upper, "\tRETURNING ")
}

func execAnySQL(
	ctx context.Context,
	queryFn func(ctx context.Context, query string, args ...any) (*sql.Rows, error),
	execFn func(ctx context.Context, query string, args ...any) (sql.Result, error),
	querySQL string,
	args []any,
	maxRows, maxBytes int,
) (*QueryResult, error) {
	if !isRowReturningSQL(querySQL) {
		res, err := execFn(ctx, querySQL, args...)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		return &QueryResult{Rows: []map[string]any{}, RowNum: affected}, nil
	}
	rows, err := queryFn(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err == nil && len(cols) > 0 {
		return ScanRows(rows, maxRows, maxBytes)
	}
	return &QueryResult{Rows: []map[string]any{}, RowNum: 0}, rows.Err()
}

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

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"github.com/newcoze/newcoze/backend/infra/orm/impl/postgres"
	"github.com/newcoze/newcoze/backend/migrations"
)

const migrationLockKey = "newcoze_schema_migrate"

type migrationFile struct {
	Version string
	SQL     string
}

func main() {
	loadEnv()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	dsn := postgres.BuildDSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("[migrate] open postgres failed: %v", err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("[migrate] ping postgres failed: %v", err)
	}

	files, err := loadMigrations(migrations.FS)
	if err != nil {
		log.Fatalf("[migrate] load embedded migrations failed: %v", err)
	}

	applied, err := runMigrations(ctx, db, files)
	if err != nil {
		log.Fatalf("[migrate] migration failed: %v", err)
	}

	log.Printf("[migrate] completed successfully (%d new migration(s) applied, %d total)", applied, len(files))
}

func loadEnv() {
	appEnv := os.Getenv("APP_ENV")
	fileName := ".env"
	if appEnv != "" {
		fileName = ".env." + appEnv
	}
	if err := godotenv.Load(fileName); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("[migrate] warning: load env file (%s): %v", fileName, err)
	}
}

func loadMigrations(fsys fs.FS) ([]migrationFile, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".up.sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	out := make([]migrationFile, 0, len(names))
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		version := strings.TrimSuffix(name, ".up.sql")
		out = append(out, migrationFile{
			Version: version,
			SQL:     string(raw),
		})
	}
	return out, nil
}

func runMigrations(ctx context.Context, db *sql.DB, files []migrationFile) (int, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext($1))", migrationLockKey); err != nil {
		return 0, fmt.Errorf("acquire advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, uerr := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock(hashtext($1))", migrationLockKey); uerr != nil {
			log.Printf("[migrate] warning: release advisory lock failed: %v", uerr)
		}
	}()

	const createTableSQL = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`
	if _, err := conn.ExecContext(ctx, createTableSQL); err != nil {
		return 0, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	appliedSet := make(map[string]bool)
	rows, err := conn.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return 0, fmt.Errorf("query schema_migrations: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan schema_migrations: %w", err)
		}
		appliedSet[v] = true
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close schema_migrations rows: %w", err)
	}

	appliedCount := 0
	for _, mf := range files {
		if appliedSet[mf.Version] {
			log.Printf("[migrate] skip already applied: %s", mf.Version)
			continue
		}
		log.Printf("[migrate] applying: %s", mf.Version)
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return appliedCount, fmt.Errorf("begin tx for %s: %w", mf.Version, err)
		}
		if _, err := tx.ExecContext(ctx, mf.SQL); err != nil {
			_ = tx.Rollback()
			return appliedCount, fmt.Errorf("execute migration %s: %w", mf.Version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", mf.Version); err != nil {
			_ = tx.Rollback()
			return appliedCount, fmt.Errorf("record migration %s: %w", mf.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return appliedCount, fmt.Errorf("commit migration %s: %w", mf.Version, err)
		}
		appliedCount++
	}
	return appliedCount, nil
}

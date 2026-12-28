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
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/newcoze/newcoze/backend/sandboxd"
)

func main() {
	listenAddr := envOrDefault("SANDBOX_LISTEN_ADDR", ":9000")
	maxConc := envIntOrDefault("SANDBOX_MAX_CONCURRENCY", 8)
	maxCacheMB := envInt64OrDefault("SANDBOX_CACHE_MAX_MB", 2048)

	runner, err := sandboxd.NewRunner(sandboxd.Config{
		WorkRoot:               envOrDefault("SANDBOX_WORK_ROOT", "/tmp/newcoze-sandbox-runs"),
		CacheDir:               envOrDefault("SANDBOX_CACHE_DIR", "/var/cache/newcoze-sandbox"),
		MaxCacheBytes:          maxCacheMB * 1024 * 1024,
		MaxConcurrency:         maxConc,
		PythonPath:             strings.TrimSpace(os.Getenv("SANDBOX_PYTHON_PATH")),
		NodePath:               strings.TrimSpace(os.Getenv("SANDBOX_NODE_PATH")),
		BwrapPath:              strings.TrimSpace(os.Getenv("SANDBOX_BWRAP_PATH")),
		AllowUnisolatedForTest: os.Getenv("SANDBOX_ALLOW_UNISOLATED_TEST") == "1",
	})
	if err != nil {
		log.Fatalf("[newcoze-sandbox] init failed: %v", err)
	}

	h := runner.Health()
	log.Printf("[newcoze-sandbox] starting on %s (isolation=%s, python=%v, node=%v, max_concurrency=%d)",
		listenAddr, h.IsolationMode, h.PythonAvailable, h.NodeAvailable, h.MaxConcurrency)

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           sandboxd.NewServer(runner, os.Getenv("SANDBOX_AUTH_TOKEN")),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      330 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[newcoze-sandbox] listen failed: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	log.Printf("[newcoze-sandbox] shutting down...")
	_ = srv.Shutdown(ctx)
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envIntOrDefault(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func envInt64OrDefault(key string, def int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return def
}

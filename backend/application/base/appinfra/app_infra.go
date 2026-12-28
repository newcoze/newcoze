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
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */

package appinfra

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/bizpkg/llm/modelbuilder"
	"github.com/newcoze/newcoze/backend/infra/cache"
	cacheredis "github.com/newcoze/newcoze/backend/infra/cache/impl/redis"
	coderunner "github.com/newcoze/newcoze/backend/infra/coderunner/impl"
	messages2query "github.com/newcoze/newcoze/backend/infra/document/messages2query/impl"
	ocr "github.com/newcoze/newcoze/backend/infra/document/ocr/impl"
	parser "github.com/newcoze/newcoze/backend/infra/document/parser/impl"
	rerank "github.com/newcoze/newcoze/backend/infra/document/rerank/impl"
	searchstore "github.com/newcoze/newcoze/backend/infra/document/searchstore/impl"
	searchstorepgvector "github.com/newcoze/newcoze/backend/infra/document/searchstore/impl/pgvector"
	eventbus "github.com/newcoze/newcoze/backend/infra/eventbus/impl"
	eventbuspostgres "github.com/newcoze/newcoze/backend/infra/eventbus/impl/postgres"
	"github.com/newcoze/newcoze/backend/infra/idgen/impl/idgen"
	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/infra/orm/impl/postgres"
	storage "github.com/newcoze/newcoze/backend/infra/storage/impl"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const ConfigReloadChannel = "newcoze:config:reload"

// ReloadHook is invoked during ReloadDynamicComponents so higher-level services
// (e.g. Knowledge SearchStoreManagers / Reranker / OCR) can hot-reload across nodes.
type ReloadHook func(ctx context.Context, deps *AppDependencies) error

type AppDependencies struct {
	DB                       *gorm.DB
	CacheCli                 cache.Cmdable
	RedisClient              *redis.Client
	IDGenSVC                 idgen.IDGenerator
	ImageXClient             imagex.ImageX
	OSS                      storage.Storage
	DynamicOSS               *storage.DynamicStorage
	KnowledgeEventProducer   eventbus.Producer
	CodeRunner               coderunner.Runner
	DynamicCodeRunner        *coderunner.DynamicRunner
	ParserManager            parser.Manager
	SearchStoreManagers      []searchstore.Manager
	Reranker                 rerank.Reranker
	Rewriter                 messages2query.MessagesToQuery
	WorkflowBuildInChatModel modelbuilder.BaseChatModel
}

var (
	healthMu         sync.RWMutex
	healthDB         *gorm.DB
	healthCache      cache.Cmdable
	activeDeps       atomic.Pointer[AppDependencies]
	loadedConfigVer  atomic.Int64
	configReloadOnce sync.Once
	reloadMu         sync.Mutex
	reloadHooksMu    sync.RWMutex
	reloadHooks      []ReloadHook
)

func configReloadChannel() string {
	return cache.FormatKey("config", "reload")
}

// RegisterReloadHook registers a callback executed whenever ReloadDynamicComponents
// observes a newer config_version.
func RegisterReloadHook(fn ReloadHook) {
	if fn == nil {
		return
	}
	reloadHooksMu.Lock()
	reloadHooks = append(reloadHooks, fn)
	reloadHooksMu.Unlock()
}

// Close releases underlying Redis and PostgreSQL connections during graceful shutdown.
func Close(ctx context.Context) {
	deps := activeDeps.Load()
	if deps == nil {
		return
	}
	if deps.RedisClient != nil {
		if err := deps.RedisClient.Close(); err != nil {
			logs.CtxWarnf(ctx, "close redis client failed: %v", err)
		}
	}
	if deps.DB != nil {
		if sqlDB, err := deps.DB.DB(); err == nil {
			if err := sqlDB.Close(); err != nil {
				logs.CtxWarnf(ctx, "close postgres db failed: %v", err)
			}
		}
	}
}

// CheckHealth verifies live connectivity to PostgreSQL and Redis for readiness probes.
func CheckHealth(ctx context.Context) error {
	healthMu.RLock()
	db := healthDB
	cacheCli := healthCache
	healthMu.RUnlock()

	if db == nil {
		return fmt.Errorf("postgres is not initialized")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("postgres handle error: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("postgres ping failed: %w", err)
	}
	if cacheCli == nil {
		return fmt.Errorf("redis is not initialized")
	}
	if pinger, ok := cacheCli.(interface{ Ping(context.Context) error }); ok {
		if err := pinger.Ping(ctx); err != nil {
			return fmt.Errorf("redis ping failed: %w", err)
		}
	}
	return nil
}

// ActiveDeps returns the initialized AppDependencies singleton.
func ActiveDeps() *AppDependencies {
	return activeDeps.Load()
}

func Init(ctx context.Context) (*AppDependencies, error) {
	// Fail fast when CONFIG_ENCRYPT_KEY is absent or invalid.
	if err := secretbox.InitFromEnv(); err != nil {
		return nil, fmt.Errorf("init secretbox failed: %w", err)
	}

	deps := &AppDependencies{}
	var err error

	deps.DB, err = initDB()
	if err != nil {
		return nil, fmt.Errorf("init db failed, err=%w", err)
	}
	eventbuspostgres.SetDefaultDB(deps.DB)
	searchstorepgvector.SetDefaultDB(deps.DB)

	deps.CacheCli, deps.RedisClient, err = initCache(ctx)
	if err != nil {
		return nil, fmt.Errorf("init redis cache failed, err=%w", err)
	}

	healthMu.Lock()
	healthDB = deps.DB
	healthCache = deps.CacheCli
	healthMu.Unlock()

	deps.IDGenSVC, err = initIDGen(deps.DB)
	if err != nil {
		return nil, fmt.Errorf("init id gen svc failed, err=%w", err)
	}

	sysStore := config.InitSystem(deps.DB)

	// Serialize initial storage secret generation, default asset seeding, and config/model
	// initialization across instances.
	err = postgres.WithAdvisoryLock(ctx, deps.DB, "newcoze_init", func() error {
		storageCfg, sErr := sysStore.GetStorageConfig(ctx)
		if sErr != nil {
			return fmt.Errorf("load storage config failed, err=%w", sErr)
		}
		dynOSS, dErr := storage.NewDynamic(ctx, storageCfg)
		if dErr != nil {
			return fmt.Errorf("init dynamic storage failed, err=%w", dErr)
		}
		deps.DynamicOSS = dynOSS
		deps.OSS = dynOSS
		deps.ImageXClient = dynOSS

		if seedErr := storage.SeedDefaultAssets(ctx, deps.OSS); seedErr != nil {
			logs.CtxWarnf(ctx, "seed default static assets failed, err=%v", seedErr)
		}
		return config.Init(ctx, deps.DB, deps.OSS)
	})
	if err != nil {
		return nil, fmt.Errorf("init config failed, err=%w", err)
	}

	// Warm up system & security settings and wire dynamic SSRF policies.
	if _, err := config.System().GetSettings(ctx); err != nil {
		logs.CtxWarnf(ctx, "load system settings failed, err=%v", err)
	}
	if _, err := config.System().GetSecuritySettings(ctx); err != nil {
		logs.CtxWarnf(ctx, "load security settings failed, err=%v", err)
	}
	ssrf.SetPolicyProvider(func() ssrf.SSRFPolicy {
		st := config.System().GetCachedSecuritySettings()
		return ssrf.SSRFPolicy{
			AllowPrivateNetwork: st.SSRFAllowPrivateNetwork,
			AllowHosts:          st.SSRFAllowHosts,
			AllowCIDRs:          st.SSRFAllowCIDRs,
		}
	})
	ssrf.SetExtDBPolicyProvider(func() ssrf.SSRFPolicy {
		st := config.System().GetCachedSecuritySettings()
		return ssrf.SSRFPolicy{
			AllowPrivateNetwork: st.ExtDBAllowPrivateNetwork,
			AllowHosts:          st.ExtDBAllowHosts,
			AllowCIDRs:          st.ExtDBAllowCIDRs,
		}
	})

	if ver, err := config.System().GetVersion(ctx); err == nil {
		loadedConfigVer.Store(ver)
	}

	knowledgeConfig, err := config.Knowledge().GetKnowledgeConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("get knowledge config failed, err=%w", err)
	}
	sandboxSettings, err := config.System().GetSandboxSettings(ctx)
	if err != nil {
		logs.CtxWarnf(ctx, "load sandbox settings failed, using defaults: %v", err)
	}

	deps.KnowledgeEventProducer, err = eventbus.InitKnowledgeEventBusProducer()
	if err != nil {
		return nil, fmt.Errorf("init knowledge event bus producer failed, err=%w", err)
	}

	deps.Reranker = rerank.New(knowledgeConfig)
	deps.Rewriter, err = messages2query.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("init rewriter failed, err=%w", err)
	}

	dynRunner := coderunner.NewDynamic(sandboxSettings)
	deps.DynamicCodeRunner = dynRunner
	deps.CodeRunner = dynRunner

	ocrIns := ocr.New(knowledgeConfig)
	// Unified builtin model (no separate WKR_/IA_ env prefixes).
	deps.WorkflowBuildInChatModel, _, _ = modelbuilder.GetBuiltinChatModel(ctx, "")

	deps.ParserManager, err = parser.New(ctx, knowledgeConfig, deps.OSS, ocrIns)
	if err != nil {
		return nil, fmt.Errorf("init parser manager failed, err=%w", err)
	}
	deps.SearchStoreManagers, err = searchstore.New(ctx, knowledgeConfig)
	if err != nil {
		return nil, fmt.Errorf("init search store managers failed, err=%w", err)
	}

	activeDeps.Store(deps)
	startConfigReloader(ctx, deps)
	return deps, nil
}

// NotifyConfigReload broadcasts a config reload notification to all instances
// and reloads the local instance immediately.
func NotifyConfigReload(ctx context.Context) {
	deps := activeDeps.Load()
	if deps == nil {
		return
	}
	if err := ReloadDynamicComponents(ctx, deps); err != nil {
		logs.CtxWarnf(ctx, "[config-reload] local reload failed: %v", err)
	}
	if deps.RedisClient != nil {
		_ = deps.RedisClient.Publish(ctx, configReloadChannel(), "reload").Err()
	}
}

// ReloadDynamicComponents refreshes cached system settings, object storage backend
// (seeding default icons before swapping), code runner, and any registered hooks from DB.
func ReloadDynamicComponents(ctx context.Context, deps *AppDependencies) error {
	if deps == nil || config.System() == nil {
		return nil
	}

	reloadMu.Lock()
	defer reloadMu.Unlock()

	ver, err := config.System().GetVersion(ctx)
	if err != nil {
		return err
	}
	if ver <= loadedConfigVer.Load() {
		return nil
	}

	if _, err := config.System().GetSettings(ctx); err != nil {
		return err
	}
	if _, err := config.System().GetSecuritySettings(ctx); err != nil {
		return err
	}
	storageCfg, err := config.System().GetStorageConfig(ctx)
	if err != nil {
		return err
	}
	if deps.DynamicOSS != nil {
		if err := deps.DynamicOSS.Apply(ctx, storageCfg, true); err != nil {
			return fmt.Errorf("reload storage: %w", err)
		}
		config.SetModelOSS(deps.DynamicOSS)
	}
	if sbCfg, err := config.System().GetSandboxSettings(ctx); err == nil && deps.DynamicCodeRunner != nil {
		deps.DynamicCodeRunner.Swap(coderunner.New(sbCfg))
	}

	reloadHooksMu.RLock()
	hooks := append([]ReloadHook(nil), reloadHooks...)
	reloadHooksMu.RUnlock()
	for _, hook := range hooks {
		if hErr := hook(ctx, deps); hErr != nil {
			logs.CtxWarnf(ctx, "[config-reload] reload hook failed: %v", hErr)
		}
	}

	loadedConfigVer.Store(ver)
	return nil
}

// startConfigReloader combines Redis Pub/Sub (instant reload) with a 15-second
// config_version poll fallback so missed Pub/Sub messages self-heal.
func startConfigReloader(ctx context.Context, deps *AppDependencies) {
	configReloadOnce.Do(func() {
		if deps.RedisClient != nil {
			go func() {
				sub := deps.RedisClient.Subscribe(ctx, configReloadChannel())
				defer func() { _ = sub.Close() }()
				ch := sub.Channel()
				for {
					select {
					case <-ctx.Done():
						return
					case _, ok := <-ch:
						if !ok {
							return
						}
						rctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
						if err := ReloadDynamicComponents(rctx, deps); err != nil {
							logs.Warnf("[config-reload] pubsub reload failed: %v", err)
						}
						cancel()
					}
				}
			}()
		}

		go func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					pctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					ver, err := config.System().GetVersion(pctx)
					if err == nil && ver > loadedConfigVer.Load() {
						if rErr := ReloadDynamicComponents(pctx, deps); rErr != nil {
							logs.Warnf("[config-reload] poll reload failed: %v", rErr)
						}
					}
					cancel()
				}
			}
		}()
	})
}

func initCache(ctx context.Context) (cache.Cmdable, *redis.Client, error) {
	target := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if target == "" {
		target = strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	}
	if target == "" {
		return nil, nil, fmt.Errorf("REDIS_ADDR or REDIS_URL is required (redis is a mandatory dependency)")
	}
	cli := cacheredis.NewWithAddrAndPassword(target, os.Getenv("REDIS_PASSWORD"))
	if pinger, ok := cli.(interface{ Ping(context.Context) error }); ok {
		pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := pinger.Ping(pctx); err != nil {
			return nil, nil, fmt.Errorf("ping redis %s failed: %w", target, err)
		}
	}
	var rdb *redis.Client
	if getter, ok := cli.(interface{ Client() *redis.Client }); ok {
		rdb = getter.Client()
	}
	return cli, rdb, nil
}

func initIDGen(db *gorm.DB) (idgen.IDGenerator, error) {
	return idgen.NewPostgres(db, os.Getenv("IDGEN_BIZ_TAG"))
}

func initDB() (*gorm.DB, error) {
	return postgres.New()
}

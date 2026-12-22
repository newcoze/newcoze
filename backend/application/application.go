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

package application

import (
	"context"
	"fmt"
	"os"

	"github.com/newcoze/newcoze/backend/application/base/appinfra"
	"github.com/newcoze/newcoze/backend/application/connector"
	"github.com/newcoze/newcoze/backend/application/conversation"
	"github.com/newcoze/newcoze/backend/application/knowledge"
	"github.com/newcoze/newcoze/backend/application/memory"
	"github.com/newcoze/newcoze/backend/application/modelmgr"
	"github.com/newcoze/newcoze/backend/application/openauth"
	"github.com/newcoze/newcoze/backend/application/permission"
	"github.com/newcoze/newcoze/backend/application/plugin"
	"github.com/newcoze/newcoze/backend/application/prompt"
	"github.com/newcoze/newcoze/backend/application/template"
	"github.com/newcoze/newcoze/backend/application/upload"
	"github.com/newcoze/newcoze/backend/application/user"
	"github.com/newcoze/newcoze/backend/application/workflow"
	crossagentrun "github.com/newcoze/newcoze/backend/crossdomain/agentrun"
	agentrunImpl "github.com/newcoze/newcoze/backend/crossdomain/agentrun/impl"
	crossconnector "github.com/newcoze/newcoze/backend/crossdomain/connector"
	connectorImpl "github.com/newcoze/newcoze/backend/crossdomain/connector/impl"
	crossconversation "github.com/newcoze/newcoze/backend/crossdomain/conversation"
	conversationImpl "github.com/newcoze/newcoze/backend/crossdomain/conversation/impl"
	crossdatabase "github.com/newcoze/newcoze/backend/crossdomain/database"
	databaseImpl "github.com/newcoze/newcoze/backend/crossdomain/database/impl"
	crossknowledge "github.com/newcoze/newcoze/backend/crossdomain/knowledge"
	knowledgeImpl "github.com/newcoze/newcoze/backend/crossdomain/knowledge/impl"
	crossmessage "github.com/newcoze/newcoze/backend/crossdomain/message"
	messageImpl "github.com/newcoze/newcoze/backend/crossdomain/message/impl"
	crosspermission "github.com/newcoze/newcoze/backend/crossdomain/permission"
	permissionImpl "github.com/newcoze/newcoze/backend/crossdomain/permission/impl"
	crossplugin "github.com/newcoze/newcoze/backend/crossdomain/plugin"
	pluginImpl "github.com/newcoze/newcoze/backend/crossdomain/plugin/impl"
	crossupload "github.com/newcoze/newcoze/backend/crossdomain/upload"
	uploadImpl "github.com/newcoze/newcoze/backend/crossdomain/upload/impl"
	crossuser "github.com/newcoze/newcoze/backend/crossdomain/user"
	crossuserImpl "github.com/newcoze/newcoze/backend/crossdomain/user/impl"
	crossvariables "github.com/newcoze/newcoze/backend/crossdomain/variables"
	variablesImpl "github.com/newcoze/newcoze/backend/crossdomain/variables/impl"
	crossworkflow "github.com/newcoze/newcoze/backend/crossdomain/workflow"
	workflowImpl "github.com/newcoze/newcoze/backend/crossdomain/workflow/impl"
	resourcegroup "github.com/newcoze/newcoze/backend/domain/group"
	"github.com/newcoze/newcoze/backend/domain/star"
	"github.com/newcoze/newcoze/backend/infra/checkpoint"
	"github.com/newcoze/newcoze/backend/infra/document/progressbar"
	progressBarImpl "github.com/newcoze/newcoze/backend/infra/document/progressbar/impl/progressbar"
	"github.com/newcoze/newcoze/backend/infra/eventbus"
	implEventbus "github.com/newcoze/newcoze/backend/infra/eventbus/impl"
	"github.com/newcoze/newcoze/backend/infra/orm/impl/postgres"
	"github.com/newcoze/newcoze/backend/infra/sqlparser"
	sqlparserImpl "github.com/newcoze/newcoze/backend/infra/sqlparser/impl/sqlparser"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
)

func Init(ctx context.Context) error {
	ctx = ctxcache.Init(ctx)
	infra, err := appinfra.Init(ctx)
	if err != nil {
		return err
	}

	progressbar.New = progressBarImpl.NewProgressBar
	sqlparser.New = sqlparserImpl.NewPostgresSQLParser
	eventbus.SetDefaultSVC(implEventbus.NewConsumerService())
	star.SetDefault(star.NewRepo(infra.DB))
	resourcegroup.SetDefault(resourcegroup.NewRepo(infra.DB))

	// Basic services
	uploadSVC := upload.InitService(&upload.UploadComponents{
		Cache: infra.CacheCli,
		Oss:   infra.OSS,
		DB:    infra.DB,
		Idgen: infra.IDGenSVC,
	})
	openauth.InitService(infra.DB, infra.IDGenSVC)
	prompt.InitService(infra.DB, infra.IDGenSVC)
	modelmgr.InitService(infra.OSS)
	connectorSVC := connector.InitService(infra.OSS)
	userSVC := user.InitService(ctx, infra.DB, infra.OSS, infra.IDGenSVC, infra.RedisClient)
	template.InitService(ctx, &template.ServiceComponents{
		DB:      infra.DB,
		IDGen:   infra.IDGenSVC,
		Storage: infra.OSS,
	})
	permissionSVC := permission.InitService(&permission.ServiceComponents{})

	// Ensure a single initial admin account exists on greenfield boot (no personal space).
	if err := postgres.WithAdvisoryLock(ctx, infra.DB, "newcoze_init_admin", func() error {
		return userSVC.DomainSVC.EnsureInitialAdmin(
			ctx,
			os.Getenv("INIT_ADMIN_EMAIL"),
			os.Getenv("INIT_ADMIN_PASSWORD"),
			os.Getenv("INIT_ADMIN_NAME"),
		)
	}); err != nil {
		return fmt.Errorf("ensure initial admin failed: %w", err)
	}

	// Primary resource services (no search side-table eventbus)
	pluginSVC, err := plugin.InitService(ctx, &plugin.ServiceComponents{
		IDGen:    infra.IDGenSVC,
		DB:       infra.DB,
		OSS:      infra.OSS,
		UserSVC:  userSVC.DomainSVC,
		CacheCli: infra.CacheCli,
	})
	if err != nil {
		return err
	}

	memorySVC := memory.InitService(&memory.ServiceComponents{
		IDGen:     infra.IDGenSVC,
		DB:        infra.DB,
		TosClient: infra.OSS,
		CacheCli:  infra.CacheCli,
	})

	knowledgeSVC, err := knowledge.InitService(ctx, &knowledge.ServiceComponents{
		DB:                  infra.DB,
		IDGen:               infra.IDGenSVC,
		RDB:                 memorySVC.RDBDomainSVC,
		Producer:            infra.KnowledgeEventProducer,
		SearchStoreManagers: infra.SearchStoreManagers,
		ParseManager:        infra.ParserManager,
		Storage:             infra.OSS,
		Rewriter:            infra.Rewriter,
		Reranker:            infra.Reranker,
		NL2Sql:              infra.NL2SQL,
		CacheCli:            infra.CacheCli,
	})
	if err != nil {
		return err
	}

	workflowSVC, err := workflow.InitService(ctx, &workflow.ServiceComponents{
		IDGen:                    infra.IDGenSVC,
		DB:                       infra.DB,
		Cache:                    infra.CacheCli,
		Tos:                      infra.OSS,
		ImageX:                   infra.ImageXClient,
		DatabaseDomainSVC:        memorySVC.DatabaseDomainSVC,
		VariablesDomainSVC:       memorySVC.VariablesDomainSVC,
		PluginDomainSVC:          pluginSVC.DomainSVC,
		KnowledgeDomainSVC:       knowledgeSVC.DomainSVC,
		CPStore:                  checkpoint.NewRedisStore(infra.CacheCli),
		CodeRunner:               infra.CodeRunner,
		WorkflowBuildInChatModel: infra.WorkflowBuildInChatModel,
	})
	if err != nil {
		return err
	}

	// Conversation / message / run_record infrastructure (used strictly by Chatflow)
	conversationSVC := conversation.InitService(&conversation.ServiceComponents{
		DB:        infra.DB,
		IDGen:     infra.IDGenSVC,
		TosClient: infra.OSS,
		ImageX:    infra.ImageXClient,
	})

	crosspermission.SetDefaultSVC(permissionImpl.InitDomainService(permissionSVC.DomainSVC))
	crossconnector.SetDefaultSVC(connectorImpl.InitDomainService(connectorSVC.DomainSVC))
	crossdatabase.SetDefaultSVC(databaseImpl.InitDomainService(memorySVC.DatabaseDomainSVC))
	crossknowledge.SetDefaultSVC(knowledgeImpl.InitDomainService(knowledgeSVC.DomainSVC))
	crossplugin.SetDefaultSVC(pluginImpl.InitDomainService(pluginSVC.DomainSVC, infra.OSS))
	crossvariables.SetDefaultSVC(variablesImpl.InitDomainService(memorySVC.VariablesDomainSVC))
	crossworkflow.SetDefaultSVC(workflowImpl.InitDomainService(workflowSVC.DomainSVC))
	crossconversation.SetDefaultSVC(conversationImpl.InitDomainService(conversationSVC.ConversationDomainSVC))
	crossmessage.SetDefaultSVC(messageImpl.InitDomainService(conversationSVC.MessageDomainSVC))
	crossagentrun.SetDefaultSVC(agentrunImpl.InitDomainService(conversationSVC.AgentRunDomainSVC))
	crossuser.SetDefaultSVC(crossuserImpl.InitDomainService(userSVC.DomainSVC))
	crossupload.SetDefaultSVC(uploadImpl.InitDomainService(uploadSVC.UploadSVC))

	return nil
}

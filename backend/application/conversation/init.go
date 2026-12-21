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

package conversation

import (
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/conversation/agentrun/repository"
	agentrun "github.com/newcoze/newcoze/backend/domain/conversation/agentrun/service"
	convRepo "github.com/newcoze/newcoze/backend/domain/conversation/conversation/repository"
	conversation "github.com/newcoze/newcoze/backend/domain/conversation/conversation/service"
	msgRepo "github.com/newcoze/newcoze/backend/domain/conversation/message/repository"
	message "github.com/newcoze/newcoze/backend/domain/conversation/message/service"
	uploadService "github.com/newcoze/newcoze/backend/domain/upload/service"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type ServiceComponents struct {
	IDGen     idgen.IDGenerator
	DB        *gorm.DB
	TosClient storage.Storage
	ImageX    imagex.ImageX
}

func InitService(s *ServiceComponents) *ConversationApplicationService {
	mDomainComponents := &message.Components{
		MessageRepo: msgRepo.NewMessageRepo(s.DB, s.IDGen),
	}
	messageDomainSVC := message.NewService(mDomainComponents)

	cDomainComponents := &conversation.Components{
		ConversationRepo: convRepo.NewConversationRepo(s.DB, s.IDGen),
	}
	conversationDomainSVC := conversation.NewService(cDomainComponents)

	arDomainComponents := &agentrun.Components{
		RunRecordRepo: repository.NewRunRecordRepo(s.DB, s.IDGen),
		ImagexSVC:     s.ImageX,
	}
	agentRunDomainSVC := agentrun.NewService(arDomainComponents)

	ConversationSVC.AgentRunDomainSVC = agentRunDomainSVC
	ConversationSVC.MessageDomainSVC = messageDomainSVC
	ConversationSVC.ConversationDomainSVC = conversationDomainSVC
	ConversationSVC.appContext = s

	uploadSVC := uploadService.NewUploadSVC(s.DB, s.IDGen, s.TosClient)
	ConversationOpenAPISVC.UploaodDomainSVC = uploadSVC
	OpenapiMessageSVC.UploaodDomainSVC = uploadSVC

	return ConversationSVC
}

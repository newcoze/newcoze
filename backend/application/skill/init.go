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

package skill

import (
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/skill/service"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type ServiceComponents struct {
	DB      *gorm.DB
	IDGen   idgen.IDGenerator
	Storage storage.Storage
}

type ApplicationService struct {
	DomainSVC service.Service
}

var SkillApplicationSVC *ApplicationService

func InitService(c *ServiceComponents) *ApplicationService {
	svc := service.NewService(c.DB, c.IDGen, c.Storage)
	app := &ApplicationService{
		DomainSVC: svc,
	}
	SkillApplicationSVC = app
	return app
}

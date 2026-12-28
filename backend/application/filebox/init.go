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

package filebox

import (
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/filebox/service"
	"github.com/newcoze/newcoze/backend/infra/idgen"
	"github.com/newcoze/newcoze/backend/infra/storage"
)

type ServiceComponents struct {
	IDGen   idgen.IDGenerator
	DB      *gorm.DB
	Storage storage.Storage
}

type ApplicationService struct {
	DomainSVC service.Service
}

var SVC = &ApplicationService{}

func InitService(c *ServiceComponents) *ApplicationService {
	SVC.DomainSVC = service.NewService(c.DB, c.IDGen, c.Storage)
	return SVC
}

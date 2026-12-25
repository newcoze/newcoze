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

package datasource

import (
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/datasource/service"
	"github.com/newcoze/newcoze/backend/infra/extdb"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type ServiceComponents struct {
	DB      *gorm.DB
	IDGen   idgen.IDGenerator
	Manager *extdb.Manager
}

type DatasourceApplicationService struct {
	DomainSVC service.Service
}

var DatasourceSVC = &DatasourceApplicationService{}

func InitService(c *ServiceComponents) *DatasourceApplicationService {
	svc := service.NewService(c.DB, c.IDGen, c.Manager)
	DatasourceSVC.DomainSVC = svc
	return DatasourceSVC
}

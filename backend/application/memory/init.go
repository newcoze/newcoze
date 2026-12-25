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
 */

package memory

import (
	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/domain/memory/variables/repository"
	variables "github.com/newcoze/newcoze/backend/domain/memory/variables/service"
	"github.com/newcoze/newcoze/backend/infra/idgen"
)

type MemoryApplicationServices struct {
	VariablesDomainSVC variables.Variables
}

type ServiceComponents struct {
	IDGen idgen.IDGenerator
	DB    *gorm.DB
}

func InitService(c *ServiceComponents) *MemoryApplicationServices {
	repo := repository.NewVariableRepo(c.DB, c.IDGen)
	variablesDomainSVC := variables.NewService(repo)

	VariableApplicationSVC.DomainSVC = variablesDomainSVC

	return &MemoryApplicationServices{
		VariablesDomainSVC: variablesDomainSVC,
	}
}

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

package knowledge

import (
	"context"

	bizConf "github.com/newcoze/newcoze/backend/bizpkg/config"
	"github.com/newcoze/newcoze/backend/infra/document/searchstore"
	searchstoreimpl "github.com/newcoze/newcoze/backend/infra/document/searchstore/impl"
)

// ReloadSearchStoreManagers rebuilds the pgvector/full-text managers from the
// latest stored knowledge config and swaps them into the live domain service,
// so saving the embedding configuration takes effect without a restart.
func (k *KnowledgeApplicationService) ReloadSearchStoreManagers(ctx context.Context) error {
	conf, err := bizConf.Knowledge().GetKnowledgeConfig(ctx)
	if err != nil {
		return err
	}
	managers, err := searchstoreimpl.New(ctx, conf)
	if err != nil {
		return err
	}
	if setter, ok := k.DomainSVC.(interface {
		SetSearchStoreManagers([]searchstore.Manager)
	}); ok {
		setter.SetSearchStoreManagers(managers)
	}
	return nil
}

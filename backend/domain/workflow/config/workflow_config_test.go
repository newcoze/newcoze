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

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkflowConfig(t *testing.T) {
	t.Run("nil node of code config", func(t *testing.T) {
		cfg := &WorkflowConfig{}
		assert.Nil(t, cfg.GetNodeOfCodeConfig())
	})

	t.Run("non-nil node of code config", func(t *testing.T) {
		codeCfg := &NodeOfCodeConfig{
			SupportThirdPartModules: []string{"httpx", "numpy"},
		}
		cfg := &WorkflowConfig{NodeOfCodeConfig: codeCfg}
		assert.Equal(t, codeCfg, cfg.GetNodeOfCodeConfig())
		assert.Equal(t, []string{"httpx", "numpy"}, cfg.GetNodeOfCodeConfig().GetSupportThirdPartModules())
	})

	t.Run("empty third party modules", func(t *testing.T) {
		codeCfg := &NodeOfCodeConfig{}
		assert.Nil(t, codeCfg.GetSupportThirdPartModules())
	})
}

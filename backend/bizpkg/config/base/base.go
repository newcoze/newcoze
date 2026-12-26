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

package base

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const (
	baseConfigKey     = "basic_config"
	defaultServerHost = "http://127.0.0.1:8888"
)

type BaseConfig struct {
	base               *kvstore.KVStore[config.BasicConfiguration]
	serverHostProvider func(context.Context) (string, error)
}

func NewBaseConfig(db *gorm.DB) *BaseConfig {
	return &BaseConfig{
		base: kvstore.New[config.BasicConfiguration](db),
	}
}

// SetServerHostProvider wires ServerHost resolution to system settings (/admin/system),
// eliminating the split-brain between basic_config and system_settings.
func (c *BaseConfig) SetServerHostProvider(fn func(context.Context) (string, error)) {
	c.serverHostProvider = fn
}

func (c *BaseConfig) GetBaseConfig(ctx context.Context) (*config.BasicConfiguration, error) {
	conf, err := c.base.Get(ctx, consts.BaseConfigNameSpace, baseConfigKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return defaultBasicConfiguration(), nil
		}

		return nil, err
	}

	if conf.PluginConfiguration != nil && conf.PluginConfiguration.NewcozeAPIToken != "" {
		dec, dErr := secretbox.Decrypt(conf.PluginConfiguration.NewcozeAPIToken)
		if dErr != nil {
			return nil, fmt.Errorf("decrypt plugin api token: %w", dErr)
		}
		conf.PluginConfiguration.NewcozeAPIToken = dec
	}

	return conf, nil
}

func (c *BaseConfig) SaveBaseConfig(ctx context.Context, v *config.BasicConfiguration) error {
	if v == nil {
		return errors.New("basic config is nil")
	}
	cp := *v
	if v.PluginConfiguration != nil {
		pc := *v.PluginConfiguration
		if pc.NewcozeAPIToken != "" {
			enc, err := secretbox.Encrypt(pc.NewcozeAPIToken)
			if err != nil {
				return err
			}
			pc.NewcozeAPIToken = enc
		}
		cp.PluginConfiguration = &pc
	}
	return c.base.Save(ctx, consts.BaseConfigNameSpace, baseConfigKey, &cp)
}

func defaultBasicConfiguration() *config.BasicConfiguration {
	return &config.BasicConfiguration{
		AdminEmails:             "",
		DisableUserRegistration: true,
		AllowRegistrationEmail:  "",
		PluginConfiguration:     &config.PluginConfiguration{},
		CodeRunnerType:          config.CodeRunnerType_Sandbox,
		ServerHost:              "",
		SandboxConfig: &config.SandboxConfig{
			TimeoutSeconds: 60,
			MemoryLimitMb:  100,
		},
	}
}

func (c *BaseConfig) GetServerHost(ctx context.Context) (string, error) {
	if c.serverHostProvider != nil {
		return c.serverHostProvider(ctx)
	}
	return defaultServerHost, nil
}

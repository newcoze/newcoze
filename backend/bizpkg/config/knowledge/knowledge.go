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

package knowledge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const (
	knowledgeConfigKey    = "knowledge_config"
	crossEncoderRerankKey = "cross_encoder_rerank"
)

// CrossEncoderRerankConfig configures the global HTTP cross-encoder reranker
// managed via /admin/knowledge (API key encrypted at rest via secretbox).
type CrossEncoderRerankConfig struct {
	Enabled        bool   `json:"enabled"`
	Provider       string `json:"provider"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	APIKey         string `json:"api_key"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	SkipTLSVerify  bool   `json:"skip_tls_verify"`
}

type KnowledgeConfig struct {
	knowledge *kvstore.KVStore[config.KnowledgeConfig]
	rerank    *kvstore.KVStore[CrossEncoderRerankConfig]
}

func NewKnowledgeConfig(db *gorm.DB) *KnowledgeConfig {
	return &KnowledgeConfig{
		knowledge: kvstore.New[config.KnowledgeConfig](db),
		rerank:    kvstore.New[CrossEncoderRerankConfig](db),
	}
}

func (c *KnowledgeConfig) GetKnowledgeConfig(ctx context.Context) (*config.KnowledgeConfig, error) {
	conf, err := c.knowledge.Get(ctx, consts.KnowledgeConfigSpace, knowledgeConfigKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return defaultKnowledgeConfig(), nil
		}

		return nil, err
	}

	if err := decryptKnowledgeSecrets(conf); err != nil {
		return nil, err
	}
	return conf, nil
}

// GetCrossEncoderRerankConfig loads the HTTP cross-encoder rerank config from DB
// with APIKey decrypted and backward-compatible defaults applied.
func (c *KnowledgeConfig) GetCrossEncoderRerankConfig(ctx context.Context) (*CrossEncoderRerankConfig, error) {
	cfg, err := c.rerank.Get(ctx, consts.KnowledgeConfigSpace, crossEncoderRerankKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return &CrossEncoderRerankConfig{
				Provider:       "cohere",
				TimeoutSeconds: 15,
			}, nil
		}
		return nil, err
	}
	out := *cfg
	if strings.TrimSpace(out.Provider) == "" {
		out.Provider = "cohere"
	}
	if out.TimeoutSeconds <= 0 {
		out.TimeoutSeconds = 15
	}
	if out.APIKey != "" {
		dec, dErr := secretbox.Decrypt(out.APIKey)
		if dErr != nil {
			return nil, dErr
		}
		out.APIKey = dec
	}
	return &out, nil
}

// SaveCrossEncoderRerankConfig persists the HTTP cross-encoder rerank config.
// When clearAPIKey is false and in.APIKey is empty or masked, the existing stored
// API key is preserved.
func (c *KnowledgeConfig) SaveCrossEncoderRerankConfig(ctx context.Context, in *CrossEncoderRerankConfig, clearAPIKey bool) error {
	if in == nil {
		return errors.New("rerank config is nil")
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider == "" {
		provider = "cohere"
	}
	timeoutSec := in.TimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	out := CrossEncoderRerankConfig{
		Enabled:        in.Enabled,
		Provider:       provider,
		BaseURL:        strings.TrimSpace(in.BaseURL),
		Model:          strings.TrimSpace(in.Model),
		TimeoutSeconds: timeoutSec,
		SkipTLSVerify:  in.SkipTLSVerify,
	}
	if clearAPIKey {
		out.APIKey = ""
	} else if secretbox.IsMaskedOrEmpty(in.APIKey) {
		existing, err := c.rerank.Get(ctx, consts.KnowledgeConfigSpace, crossEncoderRerankKey)
		if err != nil && !errors.Is(err, kvstore.ErrKeyNotFound) {
			return err
		}
		if existing != nil {
			out.APIKey = existing.APIKey
		}
	} else {
		enc, err := secretbox.Encrypt(strings.TrimSpace(in.APIKey))
		if err != nil {
			return err
		}
		out.APIKey = enc
	}
	return c.rerank.Save(ctx, consts.KnowledgeConfigSpace, crossEncoderRerankKey, &out)
}

func decryptKnowledgeSecrets(conf *config.KnowledgeConfig) error {
	if conf == nil {
		return nil
	}
	if conf.EmbeddingConfig != nil && conf.EmbeddingConfig.Connection != nil && conf.EmbeddingConfig.Connection.BaseConnInfo != nil {
		if v := conf.EmbeddingConfig.Connection.BaseConnInfo.APIKey; v != "" {
			dec, err := secretbox.Decrypt(v)
			if err != nil {
				return fmt.Errorf("decrypt embedding api_key: %w", err)
			}
			conf.EmbeddingConfig.Connection.BaseConnInfo.APIKey = dec
		}
	}
	if conf.RerankConfig != nil && conf.RerankConfig.VikingdbConfig != nil {
		if v := conf.RerankConfig.VikingdbConfig.Sk; v != "" {
			dec, err := secretbox.Decrypt(v)
			if err != nil {
				return fmt.Errorf("decrypt vikingdb sk: %w", err)
			}
			conf.RerankConfig.VikingdbConfig.Sk = dec
		}
	}
	if conf.OcrConfig != nil && conf.OcrConfig.VolcengineSk != "" {
		dec, err := secretbox.Decrypt(conf.OcrConfig.VolcengineSk)
		if err != nil {
			return fmt.Errorf("decrypt ocr volcengine_sk: %w", err)
		}
		conf.OcrConfig.VolcengineSk = dec
	}
	return nil
}

func encryptKnowledgeSecrets(conf *config.KnowledgeConfig) (*config.KnowledgeConfig, error) {
	if conf == nil {
		return nil, nil
	}
	cp := *conf
	if conf.EmbeddingConfig != nil {
		ec := *conf.EmbeddingConfig
		if ec.Connection != nil {
			conn := *ec.Connection
			if conn.BaseConnInfo != nil {
				bc := *conn.BaseConnInfo
				if bc.APIKey != "" {
					enc, err := secretbox.Encrypt(bc.APIKey)
					if err != nil {
						return nil, err
					}
					bc.APIKey = enc
				}
				conn.BaseConnInfo = &bc
			}
			ec.Connection = &conn
		}
		cp.EmbeddingConfig = &ec
	}
	if conf.RerankConfig != nil {
		rc := *conf.RerankConfig
		if rc.VikingdbConfig != nil {
			vc := *rc.VikingdbConfig
			if vc.Sk != "" {
				enc, err := secretbox.Encrypt(vc.Sk)
				if err != nil {
					return nil, err
				}
				vc.Sk = enc
			}
			rc.VikingdbConfig = &vc
		}
		cp.RerankConfig = &rc
	}
	if conf.OcrConfig != nil {
		oc := *conf.OcrConfig
		if oc.VolcengineSk != "" {
			enc, err := secretbox.Encrypt(oc.VolcengineSk)
			if err != nil {
				return nil, err
			}
			oc.VolcengineSk = enc
		}
		cp.OcrConfig = &oc
	}
	return &cp, nil
}

func defaultKnowledgeConfig() *config.KnowledgeConfig {
	return &config.KnowledgeConfig{
		EmbeddingConfig: &config.EmbeddingConfig{
			Type:         config.EmbeddingType_Ark,
			MaxBatchSize: 100,
			Connection: &config.EmbeddingConnection{
				BaseConnInfo: &config.BaseConnectionInfo{},
				EmbeddingInfo: &config.EmbeddingInfo{
					Dims: 1024,
				},
				Ark: &config.ArkConnInfo{
					APIType: "text_api",
				},
				Openai: &config.OpenAIConnInfo{},
				Ollama: &config.OllamaConnInfo{},
				Gemini: &config.GeminiConnInfo{
					Backend: 1,
				},
				HTTP: &config.HttpConnection{},
			},
		},
		RerankConfig: &config.RerankConfig{
			Type:           config.RerankType_RRF,
			VikingdbConfig: &config.VikingDBConfig{},
		},
		OcrConfig: &config.OCRConfig{
			Type: config.OCRType_Volcengine,
		},
		ParserConfig: &config.ParserConfig{
			Type: config.ParserType_builtin,
		},
		BuiltinModelID: 0,
	}
}

func cloneKnowledgeConfig(in *config.KnowledgeConfig) *config.KnowledgeConfig {
	if in == nil {
		return nil
	}
	cp := *in
	if in.EmbeddingConfig != nil {
		ec := *in.EmbeddingConfig
		if ec.Connection != nil {
			conn := *ec.Connection
			if conn.BaseConnInfo != nil {
				bc := *conn.BaseConnInfo
				conn.BaseConnInfo = &bc
			}
			if conn.EmbeddingInfo != nil {
				ei := *conn.EmbeddingInfo
				conn.EmbeddingInfo = &ei
			}
			ec.Connection = &conn
		}
		cp.EmbeddingConfig = &ec
	}
	if in.RerankConfig != nil {
		rc := *in.RerankConfig
		if rc.VikingdbConfig != nil {
			vc := *rc.VikingdbConfig
			rc.VikingdbConfig = &vc
		}
		cp.RerankConfig = &rc
	}
	if in.OcrConfig != nil {
		oc := *in.OcrConfig
		cp.OcrConfig = &oc
	}
	if in.ParserConfig != nil {
		pc := *in.ParserConfig
		cp.ParserConfig = &pc
	}
	return &cp
}

// MaskKnowledgeSecrets returns a copy of conf with secret fields masked for API responses.
func (c *KnowledgeConfig) MaskKnowledgeSecrets(conf *config.KnowledgeConfig) *config.KnowledgeConfig {
	cp := cloneKnowledgeConfig(conf)
	if cp == nil {
		return nil
	}
	if cp.EmbeddingConfig != nil && cp.EmbeddingConfig.Connection != nil && cp.EmbeddingConfig.Connection.BaseConnInfo != nil {
		bc := cp.EmbeddingConfig.Connection.BaseConnInfo
		bc.APIKey = secretbox.MaskSecret(bc.APIKey)
	}
	if cp.RerankConfig != nil && cp.RerankConfig.VikingdbConfig != nil {
		vc := cp.RerankConfig.VikingdbConfig
		vc.Ak = secretbox.MaskSecret(vc.Ak)
		vc.Sk = secretbox.MaskSecret(vc.Sk)
	}
	if cp.OcrConfig != nil {
		cp.OcrConfig.VolcengineAk = secretbox.MaskSecret(cp.OcrConfig.VolcengineAk)
		cp.OcrConfig.VolcengineSk = secretbox.MaskSecret(cp.OcrConfig.VolcengineSk)
	}
	return cp
}

// MergeKnowledgeSecrets fills empty or masked secret fields in incoming from the
// currently stored config so clients can submit back masked values without
// clobbering stored secrets.
func (c *KnowledgeConfig) MergeKnowledgeSecrets(ctx context.Context, incoming *config.KnowledgeConfig) (*config.KnowledgeConfig, error) {
	cp := cloneKnowledgeConfig(incoming)
	if cp == nil {
		return nil, nil
	}
	existing, err := c.GetKnowledgeConfig(ctx)
	if err != nil || existing == nil {
		return cp, nil
	}
	if cp.EmbeddingConfig != nil && cp.EmbeddingConfig.Connection != nil && cp.EmbeddingConfig.Connection.BaseConnInfo != nil &&
		existing.EmbeddingConfig != nil && existing.EmbeddingConfig.Connection != nil && existing.EmbeddingConfig.Connection.BaseConnInfo != nil {
		bc := cp.EmbeddingConfig.Connection.BaseConnInfo
		old := existing.EmbeddingConfig.Connection.BaseConnInfo.APIKey
		if secretbox.IsMaskedOrEmpty(bc.APIKey) && old != "" {
			bc.APIKey = old
		}
	}
	if cp.RerankConfig != nil && cp.RerankConfig.VikingdbConfig != nil &&
		existing.RerankConfig != nil && existing.RerankConfig.VikingdbConfig != nil {
		vc := cp.RerankConfig.VikingdbConfig
		old := existing.RerankConfig.VikingdbConfig
		if secretbox.IsMaskedOrEmpty(vc.Ak) && old.Ak != "" {
			vc.Ak = old.Ak
		}
		if secretbox.IsMaskedOrEmpty(vc.Sk) && old.Sk != "" {
			vc.Sk = old.Sk
		}
	}
	if cp.OcrConfig != nil && existing.OcrConfig != nil {
		if secretbox.IsMaskedOrEmpty(cp.OcrConfig.VolcengineAk) && existing.OcrConfig.VolcengineAk != "" {
			cp.OcrConfig.VolcengineAk = existing.OcrConfig.VolcengineAk
		}
		if secretbox.IsMaskedOrEmpty(cp.OcrConfig.VolcengineSk) && existing.OcrConfig.VolcengineSk != "" {
			cp.OcrConfig.VolcengineSk = existing.OcrConfig.VolcengineSk
		}
	}
	return cp, nil
}

func (c *KnowledgeConfig) SaveKnowledgeConfig(ctx context.Context, v *config.KnowledgeConfig) error {
	enc, err := encryptKnowledgeSecrets(v)
	if err != nil {
		return err
	}
	return c.knowledge.Save(ctx, consts.KnowledgeConfigSpace, knowledgeConfigKey, enc)
}

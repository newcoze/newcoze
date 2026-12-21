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
	"os"
	"strings"

	"gorm.io/gorm"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/pkg/envkey"
	"github.com/newcoze/newcoze/backend/pkg/kvstore"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
	"github.com/newcoze/newcoze/backend/types/consts"
)

const (
	knowledgeConfigKey = "knowledge_config"
)

type KnowledgeConfig struct {
	knowledge *kvstore.KVStore[config.KnowledgeConfig]
}

func NewKnowledgeConfig(db *gorm.DB) *KnowledgeConfig {
	return &KnowledgeConfig{
		knowledge: kvstore.New[config.KnowledgeConfig](db),
	}
}

func (c *KnowledgeConfig) GetKnowledgeConfig(ctx context.Context) (*config.KnowledgeConfig, error) {
	conf, err := c.knowledge.Get(ctx, consts.KnowledgeConfigSpace, knowledgeConfigKey)
	if err != nil {
		if errors.Is(err, kvstore.ErrKeyNotFound) {
			return getKnowledgeConfigurationFromOldConfig(), nil
		}

		return nil, err
	}

	decryptKnowledgeSecrets(conf)
	return conf, nil
}

func decryptKnowledgeSecrets(conf *config.KnowledgeConfig) {
	if conf == nil {
		return
	}
	if conf.EmbeddingConfig != nil && conf.EmbeddingConfig.Connection != nil && conf.EmbeddingConfig.Connection.BaseConnInfo != nil {
		if v := conf.EmbeddingConfig.Connection.BaseConnInfo.APIKey; v != "" {
			if dec, err := secretbox.Decrypt(v); err == nil {
				conf.EmbeddingConfig.Connection.BaseConnInfo.APIKey = dec
			}
		}
	}
	if conf.RerankConfig != nil && conf.RerankConfig.VikingdbConfig != nil {
		if v := conf.RerankConfig.VikingdbConfig.Sk; v != "" {
			if dec, err := secretbox.Decrypt(v); err == nil {
				conf.RerankConfig.VikingdbConfig.Sk = dec
			}
		}
	}
	if conf.OcrConfig != nil && conf.OcrConfig.VolcengineSk != "" {
		if dec, err := secretbox.Decrypt(conf.OcrConfig.VolcengineSk); err == nil {
			conf.OcrConfig.VolcengineSk = dec
		}
	}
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

func getKnowledgeConfigurationFromOldConfig() *config.KnowledgeConfig {
	embeddingTypeStr := strings.ToUpper(os.Getenv("EMBEDDING_TYPE"))
	baseURLKey := fmt.Sprintf("%s_EMBEDDING_BASE_URL", embeddingTypeStr)
	apiKeyKey := fmt.Sprintf("%s_EMBEDDING_API_KEY", embeddingTypeStr)
	modelKey := fmt.Sprintf("%s_EMBEDDING_MODEL", embeddingTypeStr)
	dimsKey := fmt.Sprintf("%s_EMBEDDING_DIMS", embeddingTypeStr)

	conf := &config.KnowledgeConfig{
		EmbeddingConfig: &config.EmbeddingConfig{
			Type:         getEmbeddingType(),
			MaxBatchSize: envkey.GetI32D("EMBEDDING_MAX_BATCH_SIZE", 100),
			Connection: &config.EmbeddingConnection{
				BaseConnInfo: &config.BaseConnectionInfo{
					BaseURL: envkey.GetString(baseURLKey),
					APIKey:  envkey.GetString(apiKeyKey),
					Model:   envkey.GetString(modelKey),
				},
				EmbeddingInfo: &config.EmbeddingInfo{
					Dims: envkey.GetI32D(dimsKey, 1024),
				},
				Ark: &config.ArkConnInfo{
					APIType: envkey.GetStringD("ARK_EMBEDDING_API_TYPE", "text_api"),
				},
				Openai: &config.OpenAIConnInfo{
					ByAzure:    envkey.GetBoolD("OPENAI_EMBEDDING_BY_AZURE", false),
					APIVersion: envkey.GetString("OPENAI_EMBEDDING_API_VERSION"),
				},

				Gemini: &config.GeminiConnInfo{
					Backend:  envkey.GetI32D("GEMINI_EMBEDDING_BACKEND", 1),
					Project:  envkey.GetString("GEMINI_EMBEDDING_PROJECT"),
					Location: envkey.GetString("GEMINI_EMBEDDING_LOCATION"),
				},
				HTTP: &config.HttpConnection{
					Address: envkey.GetString("HTTP_EMBEDDING_ADDR"),
				},
			},
		},
		RerankConfig: &config.RerankConfig{
			Type: getRerankType(),
			VikingdbConfig: &config.VikingDBConfig{
				Ak:     envkey.GetString("VIKINGDB_RERANK_AK"),
				Sk:     envkey.GetString("VIKINGDB_RERANK_SK"),
				Host:   envkey.GetString("VIKINGDB_RERANK_HOST"),
				Region: envkey.GetString("VIKINGDB_RERANK_REGION"),
				Model:  envkey.GetString("VIKINGDB_RERANK_MODEL"),
			},
		},
		OcrConfig: &config.OCRConfig{
			Type:            getOCRType(),
			VolcengineAk:    envkey.GetString("VE_OCR_AK"),
			VolcengineSk:    envkey.GetString("VE_OCR_SK"),
			PaddleocrAPIURL: envkey.GetString("PADDLEOCR_OCR_API_URL"),
		},
		ParserConfig: &config.ParserConfig{
			Type:                     getParserType(),
			PaddleocrStructureAPIURL: envkey.GetString("PADDLEOCR_STRUCTURE_API_URL"),
		},
		BuiltinModelID: 0,
	}

	if conf.EmbeddingConfig.Type == config.EmbeddingType_Ark {
		conf.EmbeddingConfig.Connection.BaseConnInfo.APIKey = getArkEmbeddingAPIKey()
	}

	return conf
}

func getArkEmbeddingAPIKey() string {
	if len(envkey.GetString("ARK_EMBEDDING_API_KEY")) > 0 {
		return envkey.GetString("ARK_EMBEDDING_API_KEY")
	}
	return envkey.GetString("ARK_EMBEDDING_AK")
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

func getEmbeddingType() config.EmbeddingType {
	embeddingTypeStr := strings.ToLower(strings.TrimSpace(os.Getenv("EMBEDDING_TYPE")))

	switch embeddingTypeStr {
	case "openai":
		return config.EmbeddingType_OpenAI
	case "ark":
		return config.EmbeddingType_Ark
	case "ollama":
		return config.EmbeddingType_Ollama
	case "gemini":
		return config.EmbeddingType_Gemini
	case "http":
		return config.EmbeddingType_HTTP
	}

	// Preserve unset default as Ark only when empty; reject unknown typos explicitly.
	if embeddingTypeStr == "" {
		return config.EmbeddingType_Ark
	}
	return config.EmbeddingType(-1)
}

func getRerankType() config.RerankType {
	embeddingTypeStr := os.Getenv("RERANK_TYPE")

	switch embeddingTypeStr {
	case "rrf":
		return config.RerankType_RRF
	case "vikingdb":
		return config.RerankType_VikingDB
	}

	return config.RerankType_RRF
}

func getOCRType() config.OCRType {
	ocrTypeStr := os.Getenv("OCR_TYPE")

	switch ocrTypeStr {
	case "ve":
		return config.OCRType_Volcengine
	case "paddleocr":
		return config.OCRType_Paddleocr
	}

	return config.OCRType_Volcengine
}

func getParserType() config.ParserType {
	parserTypeStr := os.Getenv("PARSER_TYPE")

	switch parserTypeStr {
	case "paddleocr":
		return config.ParserType_Paddleocr
	}

	return config.ParserType_builtin
}

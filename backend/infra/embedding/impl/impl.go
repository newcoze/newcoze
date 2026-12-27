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

package impl

import (
	"context"
	"crypto/tls"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/embedding/gemini"
	"github.com/cloudwego/eino-ext/components/embedding/ollama"
	"github.com/cloudwego/eino-ext/components/embedding/openai"
	"google.golang.org/genai"

	"github.com/newcoze/newcoze/backend/api/model/admin/config"
	"github.com/newcoze/newcoze/backend/infra/embedding"
	"github.com/newcoze/newcoze/backend/infra/embedding/impl/ark"
	"github.com/newcoze/newcoze/backend/infra/embedding/impl/cohere"
	"github.com/newcoze/newcoze/backend/infra/embedding/impl/http"
	"github.com/newcoze/newcoze/backend/infra/embedding/impl/wrap"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

// ProfileSpec describes a normalized embedding profile across all 6 supported protocols.
type ProfileSpec struct {
	Provider       string // openai | ollama | cohere | gemini | ark | http
	Model          string
	Dim            int32 // 0 allowed for dimension auto-detection tests
	BaseURL        string
	APIKey         string
	MaxBatchSize   int
	SendDimensions bool
	SkipTLSVerify  bool
	ByAzure        bool
	APIVersion     string
	InputType      string // cohere explicit override; empty = auto by context Purpose
	Backend        int32  // gemini: 1=AI Studio, 2=Vertex AI
	Project        string // gemini vertex
	Location       string // gemini vertex
	APIType        string // ark: text_api | multimodal
}

func newOptionalHTTPClient(skipTLSVerify bool) *nethttp.Client {
	if !skipTLSVerify {
		return nil
	}
	tr := nethttp.DefaultTransport.(*nethttp.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit admin opt-in for intranet self-signed certs
	return &nethttp.Client{
		Timeout:   60 * time.Second,
		Transport: tr,
	}
}

// GetEmbeddingByProfile constructs a runtime Embedder from a normalized ProfileSpec.
func GetEmbeddingByProfile(ctx context.Context, spec *ProfileSpec) (embedding.Embedder, error) {
	if spec == nil {
		return nil, fmt.Errorf("embedding profile spec is nil")
	}
	batchSize := spec.MaxBatchSize
	if batchSize <= 0 {
		batchSize = 100
	}
	httpClient := newOptionalHTTPClient(spec.SkipTLSVerify)
	provider := strings.ToLower(strings.TrimSpace(spec.Provider))

	switch provider {
	case "openai":
		apiKey := strings.TrimSpace(spec.APIKey)
		// Allow keyless private OpenAI-compatible services (vLLM, TEI, Xinference, LocalAI, LM Studio).
		if apiKey == "" && strings.TrimSpace(spec.BaseURL) != "" {
			apiKey = "sk-no-key-required"
		}
		openAICfg := &openai.EmbeddingConfig{
			APIKey:     apiKey,
			BaseURL:    strings.TrimSpace(spec.BaseURL),
			Model:      strings.TrimSpace(spec.Model),
			ByAzure:    spec.ByAzure,
			APIVersion: strings.TrimSpace(spec.APIVersion),
			HTTPClient: httpClient,
		}
		if spec.SendDimensions && spec.Dim > 0 {
			openAICfg.Dimensions = ptr.Of(int(spec.Dim))
		}
		emb, err := wrap.NewOpenAIEmbedder(ctx, openAICfg, int64(spec.Dim), batchSize)
		if err != nil {
			return nil, fmt.Errorf("init openai embedding failed, err=%w", err)
		}
		return emb, nil

	case "ollama":
		emb, err := wrap.NewOllamaEmbedder(ctx, &ollama.EmbeddingConfig{
			BaseURL:    strings.TrimSpace(spec.BaseURL),
			Model:      strings.TrimSpace(spec.Model),
			HTTPClient: httpClient,
		}, int64(spec.Dim), batchSize)
		if err != nil {
			return nil, fmt.Errorf("init ollama embedding failed, err=%w", err)
		}
		return emb, nil

	case "cohere":
		return cohere.NewEmbedder(&cohere.Config{
			BaseURL:        strings.TrimSpace(spec.BaseURL),
			APIKey:         strings.TrimSpace(spec.APIKey),
			Model:          strings.TrimSpace(spec.Model),
			Dimensions:     int64(spec.Dim),
			BatchSize:      batchSize,
			SendDimensions: spec.SendDimensions,
			InputType:      strings.TrimSpace(spec.InputType),
			HTTPClient:     httpClient,
		})

	case "gemini":
		modelName := strings.TrimSpace(spec.Model)
		apiKey := strings.TrimSpace(spec.APIKey)
		if modelName == "" {
			return nil, fmt.Errorf("gemini embedding model is required")
		}
		if apiKey == "" {
			return nil, fmt.Errorf("gemini embedding api_key is required")
		}
		backendVal := spec.Backend
		if backendVal == 0 {
			backendVal = 1
		}
		cliCfg := &genai.ClientConfig{
			APIKey:     apiKey,
			Backend:    genai.Backend(backendVal),
			Project:    strings.TrimSpace(spec.Project),
			Location:   strings.TrimSpace(spec.Location),
			HTTPClient: httpClient,
			HTTPOptions: genai.HTTPOptions{
				BaseURL: strings.TrimSpace(spec.BaseURL),
			},
		}
		geminiCli, err := genai.NewClient(ctx, cliCfg)
		if err != nil {
			return nil, fmt.Errorf("init gemini client failed, err=%w", err)
		}
		gCfg := &gemini.EmbeddingConfig{
			Client: geminiCli,
			Model:  modelName,
		}
		if spec.SendDimensions && spec.Dim > 0 {
			gCfg.OutputDimensionality = ptr.Of(spec.Dim)
		}
		emb, err := wrap.NewPurposeAwareGeminiEmbedder(ctx, gCfg, int64(spec.Dim), batchSize)
		if err != nil {
			return nil, fmt.Errorf("init gemini embedding failed, err=%w", err)
		}
		return emb, nil

	case "ark":
		apiType := ark.APITypeText
		if ark.APIType(strings.TrimSpace(spec.APIType)) == ark.APITypeMultiModal {
			apiType = ark.APITypeMultiModal
		}
		arkCfg := &ark.EmbeddingConfig{
			APIKey:     strings.TrimSpace(spec.APIKey),
			Model:      strings.TrimSpace(spec.Model),
			BaseURL:    strings.TrimSpace(spec.BaseURL),
			APIType:    &apiType,
			HTTPClient: httpClient,
		}
		if spec.SendDimensions && spec.Dim > 0 {
			arkCfg.Dimensions = ptr.Of(int(spec.Dim))
		}
		emb, err := ark.NewArkEmbedder(ctx, arkCfg, int64(spec.Dim), batchSize)
		if err != nil {
			return nil, fmt.Errorf("init ark embedding client failed, err=%w", err)
		}
		return emb, nil

	case "http":
		emb, err := http.NewEmbeddingWithOptions(strings.TrimSpace(spec.BaseURL), strings.TrimSpace(spec.APIKey), int64(spec.Dim), batchSize, spec.SkipTLSVerify)
		if err != nil {
			return nil, fmt.Errorf("init http embedding failed, err=%w", err)
		}
		return emb, nil

	default:
		return nil, fmt.Errorf("unsupported embedding provider: %s", spec.Provider)
	}
}

func GetEmbedding(ctx context.Context, cfg *config.EmbeddingConfig) (embedding.Embedder, error) {
	var (
		emb           embedding.Embedder
		err           error
		connInfo      = cfg.Connection.BaseConnInfo
		embeddingInfo = cfg.Connection.EmbeddingInfo
	)

	switch cfg.Type {
	case config.EmbeddingType_OpenAI:
		openaiConnCfg := cfg.Connection.Openai
		openAICfg := &openai.EmbeddingConfig{
			APIKey:     connInfo.APIKey,
			BaseURL:    connInfo.BaseURL,
			Model:      connInfo.Model,
			ByAzure:    openaiConnCfg.ByAzure,
			APIVersion: openaiConnCfg.APIVersion,
		}

		// Only OpenAI's native embedding API accepts the `dimensions` truncation
		// parameter. Third-party OpenAI-compatible providers (e.g. Qianfan,
		// vLLM, OneAPI) expose fixed-dimension models and reject it with
		// "invalid dimensions", so omit it for non-OpenAI hosts.
		if embeddingInfo.Dims > 0 && shouldSendDimensions(connInfo.BaseURL, openaiConnCfg.ByAzure) {
			openAICfg.Dimensions = ptr.Of(int(embeddingInfo.Dims))
		}

		emb, err = wrap.NewOpenAIEmbedder(ctx, openAICfg, int64(embeddingInfo.Dims), int(cfg.MaxBatchSize))
		if err != nil {
			return nil, fmt.Errorf("init openai embedding failed, err=%w", err)
		}
	case config.EmbeddingType_Ark:
		arkCfg := cfg.Connection.Ark

		apiType := ark.APITypeText
		if ark.APIType(arkCfg.APIType) == ark.APITypeMultiModal {
			apiType = ark.APITypeMultiModal
		}

		emb, err = ark.NewArkEmbedder(ctx, &ark.EmbeddingConfig{
			APIKey:  connInfo.APIKey,
			Model:   connInfo.Model,
			BaseURL: connInfo.BaseURL,
			APIType: &apiType,
		}, int64(embeddingInfo.Dims), int(cfg.MaxBatchSize))
		if err != nil {
			return nil, fmt.Errorf("init ark embedding client failed, err=%w", err)
		}

	case config.EmbeddingType_Ollama:
		emb, err = wrap.NewOllamaEmbedder(ctx, &ollama.EmbeddingConfig{
			BaseURL: connInfo.BaseURL,
			Model:   connInfo.Model,
		}, int64(embeddingInfo.Dims), int(cfg.MaxBatchSize))
		if err != nil {
			return nil, fmt.Errorf("init ollama embedding failed, err=%w", err)
		}
	case config.EmbeddingType_Gemini:
		geminiCfg := cfg.Connection.Gemini

		if len(connInfo.Model) == 0 {
			return nil, fmt.Errorf("gemini embedding model is required")
		}
		if len(connInfo.APIKey) == 0 {
			return nil, fmt.Errorf("gemini embedding api_key is required")
		}

		geminiCli, err1 := genai.NewClient(ctx, &genai.ClientConfig{
			APIKey:   connInfo.APIKey,
			Backend:  genai.Backend(geminiCfg.Backend),
			Project:  geminiCfg.Project,
			Location: geminiCfg.Location,
			HTTPOptions: genai.HTTPOptions{
				BaseURL: connInfo.BaseURL,
			},
		})
		if err1 != nil {
			return nil, fmt.Errorf("init gemini client failed, err=%w", err)
		}

		emb, err = wrap.NewGeminiEmbedder(ctx, &gemini.EmbeddingConfig{
			Client:               geminiCli,
			Model:                connInfo.Model,
			OutputDimensionality: ptr.Of(int32(embeddingInfo.Dims)),
		}, int64(embeddingInfo.Dims), int(cfg.MaxBatchSize))
		if err != nil {
			return nil, fmt.Errorf("init gemini embedding failed, err=%w", err)
		}
	case config.EmbeddingType_HTTP:
		httpCfg := cfg.Connection.HTTP

		emb, err = http.NewEmbedding(httpCfg.Address, int64(embeddingInfo.Dims), int(cfg.MaxBatchSize))
		if err != nil {
			return nil, fmt.Errorf("init http embedding failed, err=%w", err)
		}

	default:
		return nil, fmt.Errorf("init knowledge embedding failed, type not configured")
	}

	return emb, nil
}

func shouldSendDimensions(baseURL string, byAzure bool) bool {
	if byAzure {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), "api.openai.com")
}

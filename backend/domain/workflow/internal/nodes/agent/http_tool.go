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

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	einoschema "github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/pkg/ssrf"
)

const (
	defaultHTTPToolTimeout = 30 * time.Second
	maxHTTPResponseBytes   = 32 * 1024
)

// BuildHTTPTool converts a configured OpenAPI/HTTP tool spec into an SSRF-safe RuntimeTool.
func BuildHTTPTool(spec *vo.AgentHTTPToolRef) (RuntimeTool, error) {
	if spec == nil {
		return RuntimeTool{}, fmt.Errorf("http tool spec is nil")
	}
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		return RuntimeTool{}, fmt.Errorf("http tool name is required")
	}
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodGet
	}
	rawURL := strings.TrimSpace(spec.URL)
	if rawURL == "" {
		return RuntimeTool{}, fmt.Errorf("http tool %q url is required", name)
	}
	if err := ssrf.ValidateURL(rawURL); err != nil {
		return RuntimeTool{}, fmt.Errorf("http tool %q url rejected: %w", name, err)
	}

	timeout := defaultHTTPToolTimeout
	if spec.TimeoutMs > 0 {
		timeout = time.Duration(spec.TimeoutMs) * time.Millisecond
		if timeout > 120*time.Second {
			timeout = 120 * time.Second
		}
	}

	params := buildParamsFromJSONSchema(spec.InputSchema)
	desc := strings.TrimSpace(spec.Description)
	if desc == "" {
		desc = fmt.Sprintf("Call HTTP %s %s", method, rawURL)
	}

	isMutating := method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions

	return RuntimeTool{
		Name:            name,
		Category:        ToolCategoryHTTP,
		Sensitive:       isMutating || spec.RequireApproval,
		RequireApproval: spec.RequireApproval,
		Info: &einoschema.ToolInfo{
			Name:        name,
			Desc:        desc,
			ParamsOneOf: einoschema.NewParamsOneOfByParams(params),
		},
		Execute: func(ctx context.Context, arguments string) (string, error) {
			argMap := make(map[string]any)
			if strings.TrimSpace(arguments) != "" {
				if err := json.Unmarshal([]byte(arguments), &argMap); err != nil {
					return "", fmt.Errorf("invalid JSON arguments: %w", err)
				}
			}

			// Substitute {param} placeholders in URL path.
			resolvedURL := rawURL
			remaining := make(map[string]any, len(argMap))
			for k, v := range argMap {
				placeholder := "{" + k + "}"
				if strings.Contains(resolvedURL, placeholder) {
					resolvedURL = strings.ReplaceAll(resolvedURL, placeholder, url.PathEscape(fmt.Sprint(v)))
				} else {
					remaining[k] = v
				}
			}
			if err := ssrf.ValidateURL(resolvedURL); err != nil {
				return "", fmt.Errorf("resolved url blocked: %w", err)
			}

			var bodyReader io.Reader
			if method == http.MethodGet || method == http.MethodHead || method == http.MethodDelete {
				if len(remaining) > 0 {
					u, err := url.Parse(resolvedURL)
					if err != nil {
						return "", err
					}
					q := u.Query()
					for k, v := range remaining {
						q.Set(k, fmt.Sprint(v))
					}
					u.RawQuery = q.Encode()
					resolvedURL = u.String()
				}
			} else if len(remaining) > 0 {
				b, err := json.Marshal(remaining)
				if err != nil {
					return "", err
				}
				bodyReader = bytes.NewReader(b)
			}

			req, err := http.NewRequestWithContext(ctx, method, resolvedURL, bodyReader)
			if err != nil {
				return "", err
			}
			if bodyReader != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			for hk, hv := range spec.Headers {
				if strings.TrimSpace(hk) != "" {
					req.Header.Set(hk, hv)
				}
			}

			client := ssrf.NewSafeHTTPClient(timeout)
			resp, err := client.Do(req)
			if err != nil {
				return "", fmt.Errorf("http call failed: %w", err)
			}
			defer func() { _ = resp.Body.Close() }()

			respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPResponseBytes+1))
			if err != nil {
				return "", err
			}
			bodyText := string(respBody)
			if len(respBody) > maxHTTPResponseBytes {
				bodyText = string(respBody[:maxHTTPResponseBytes]) + "\n...[truncated]"
			}
			out := map[string]any{
				"status_code": resp.StatusCode,
				"body":        bodyText,
			}
			outBytes, _ := json.Marshal(out)
			return string(outBytes), nil
		},
	}, nil
}

func buildParamsFromJSONSchema(s map[string]any) map[string]*einoschema.ParameterInfo {
	out := make(map[string]*einoschema.ParameterInfo)
	if len(s) == 0 {
		return out
	}
	props, ok := s["properties"].(map[string]any)
	if !ok {
		return out
	}
	reqSet := make(map[string]bool)
	if reqList, ok := s["required"].([]any); ok {
		for _, r := range reqList {
			if rs, ok := r.(string); ok {
				reqSet[rs] = true
			}
		}
	}
	for name, rawProp := range props {
		pm, ok := rawProp.(map[string]any)
		if !ok {
			continue
		}
		typStr, _ := pm["type"].(string)
		desc, _ := pm["description"].(string)
		out[name] = &einoschema.ParameterInfo{
			Type:     mapJSONSchemaType(typStr),
			Desc:     desc,
			Required: reqSet[name],
		}
	}
	return out
}

func mapJSONSchemaType(t string) einoschema.DataType {
	switch strings.ToLower(t) {
	case "integer":
		return einoschema.Integer
	case "number":
		return einoschema.Number
	case "boolean":
		return einoschema.Boolean
	case "array":
		return einoschema.Array
	case "object":
		return einoschema.Object
	default:
		return einoschema.String
	}
}

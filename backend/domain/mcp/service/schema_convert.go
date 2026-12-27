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

package service

import (
	"sort"
	"strings"

	einoSchema "github.com/cloudwego/eino/schema"

	workflowAPI "github.com/newcoze/newcoze/backend/api/model/workflow"
	"github.com/newcoze/newcoze/backend/pkg/lang/ptr"
)

// JSONSchemaToEinoParams converts an MCP JSON Schema (type=object) into Eino ParameterInfo map
// suitable for LLM Function Calling.
func JSONSchemaToEinoParams(raw map[string]any) map[string]*einoSchema.ParameterInfo {
	out := make(map[string]*einoSchema.ParameterInfo)
	if len(raw) == 0 {
		return out
	}
	props, _ := raw["properties"].(map[string]any)
	if len(props) == 0 {
		return out
	}
	reqSet := requiredSet(raw["required"])
	for name, val := range props {
		propMap, ok := val.(map[string]any)
		if !ok {
			continue
		}
		out[name] = jsonSchemaPropToEino(propMap, reqSet[name])
	}
	return out
}

func jsonSchemaPropToEino(prop map[string]any, required bool) *einoSchema.ParameterInfo {
	desc, _ := prop["description"].(string)
	p := &einoSchema.ParameterInfo{
		Desc:     desc,
		Required: required,
	}
	if enumVals, ok := prop["enum"].([]any); ok && len(enumVals) > 0 {
		for _, ev := range enumVals {
			if s, ok := ev.(string); ok {
				p.Enum = append(p.Enum, s)
			}
		}
	}

	switch schemaPrimaryType(prop) {
	case "integer":
		p.Type = einoSchema.Integer
	case "number":
		p.Type = einoSchema.Number
	case "boolean":
		p.Type = einoSchema.Boolean
	case "array":
		p.Type = einoSchema.Array
		if items, ok := prop["items"].(map[string]any); ok {
			p.ElemInfo = jsonSchemaPropToEino(items, false)
		} else {
			p.ElemInfo = &einoSchema.ParameterInfo{Type: einoSchema.String}
		}
	case "object":
		p.Type = einoSchema.Object
		p.SubParams = JSONSchemaToEinoParams(prop)
	default:
		p.Type = einoSchema.String
	}
	return p
}

// JSONSchemaToWorkflowParams converts an MCP JSON Schema (inputSchema or outputSchema)
// into workflow APIParameter definitions for deterministic canvas node I/O wiring.
func JSONSchemaToWorkflowParams(raw map[string]any) []*workflowAPI.APIParameter {
	if len(raw) == 0 {
		return nil
	}
	props, _ := raw["properties"].(map[string]any)
	if len(props) == 0 {
		return nil
	}
	reqSet := requiredSet(raw["required"])
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]*workflowAPI.APIParameter, 0, len(keys))
	for _, k := range keys {
		propMap, ok := props[k].(map[string]any)
		if !ok {
			continue
		}
		out = append(out, jsonSchemaPropToWorkflowParam(k, propMap, reqSet[k]))
	}
	return out
}

// DefaultOutputWorkflowParams returns the fallback output variables when an MCP tool
// does not declare an outputSchema.
func DefaultOutputWorkflowParams() []*workflowAPI.APIParameter {
	return []*workflowAPI.APIParameter{
		{
			ID:         "result",
			Name:       "result",
			Desc:       "MCP 工具返回内容",
			Type:       workflowAPI.ParameterType_String,
			IsRequired: false,
		},
	}
}

func jsonSchemaPropToWorkflowParam(name string, prop map[string]any, required bool) *workflowAPI.APIParameter {
	desc, _ := prop["description"].(string)
	p := &workflowAPI.APIParameter{
		ID:         name,
		Name:       name,
		Desc:       desc,
		Location:   workflowAPI.ParameterLocation_Body,
		IsRequired: required,
	}

	switch schemaPrimaryType(prop) {
	case "integer":
		p.Type = workflowAPI.ParameterType_Integer
	case "number":
		p.Type = workflowAPI.ParameterType_Number
	case "boolean":
		p.Type = workflowAPI.ParameterType_Bool
	case "array":
		p.Type = workflowAPI.ParameterType_Array
		if items, ok := prop["items"].(map[string]any); ok {
			itemType := schemaPrimaryType(items)
			p.SubType = ptr.Of(mapToWorkflowParamType(itemType))
			if itemType == "object" {
				p.SubParameters = JSONSchemaToWorkflowParams(items)
			}
		} else {
			p.SubType = ptr.Of(workflowAPI.ParameterType_String)
		}
	case "object":
		p.Type = workflowAPI.ParameterType_Object
		p.SubParameters = JSONSchemaToWorkflowParams(prop)
	default:
		p.Type = workflowAPI.ParameterType_String
	}
	return p
}

func mapToWorkflowParamType(t string) workflowAPI.ParameterType {
	switch t {
	case "integer":
		return workflowAPI.ParameterType_Integer
	case "number":
		return workflowAPI.ParameterType_Number
	case "boolean":
		return workflowAPI.ParameterType_Bool
	case "array":
		return workflowAPI.ParameterType_Array
	case "object":
		return workflowAPI.ParameterType_Object
	default:
		return workflowAPI.ParameterType_String
	}
}

func schemaPrimaryType(prop map[string]any) string {
	switch t := prop["type"].(type) {
	case string:
		return strings.ToLower(strings.TrimSpace(t))
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && strings.ToLower(strings.TrimSpace(s)) != "null" {
				return strings.ToLower(strings.TrimSpace(s))
			}
		}
	}
	if _, ok := prop["properties"]; ok {
		return "object"
	}
	if _, ok := prop["items"]; ok {
		return "array"
	}
	return "string"
}

func requiredSet(raw any) map[string]bool {
	out := map[string]bool{}
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out[s] = true
			}
		}
	case []string:
		for _, s := range v {
			out[s] = true
		}
	}
	return out
}

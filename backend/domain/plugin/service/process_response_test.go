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
	"context"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/crossdomain/plugin/consts"
	"github.com/newcoze/newcoze/backend/crossdomain/plugin/model"
	"github.com/newcoze/newcoze/backend/domain/plugin/entity"
)

func TestToolExecutorProcessResponse_NonObjectAndEmptySchema(t *testing.T) {
	ctx := context.Background()
	makeExecutor := func(schema *openapi3.Schema) *toolExecutor {
		responses := openapi3.NewResponses()
		responses.Set("200", &openapi3.ResponseRef{
			Value: &openapi3.Response{
				Content: openapi3.Content{
					consts.MediaTypeJson: &openapi3.MediaType{
						Schema: &openapi3.SchemaRef{Value: schema},
					},
				},
			},
		})
		return &toolExecutor{
			tool: &entity.ToolInfo{
				Operation: model.NewOpenapi3Operation(&openapi3.Operation{
					Responses: responses,
				}),
			},
			invalidRespProcessStrategy: consts.InvalidResponseProcessStrategyOfReturnDefault,
		}
	}

	// JSON array response with array schema
	exArr := makeExecutor(&openapi3.Schema{Type: &openapi3.Types{openapi3.TypeArray}})
	got, err := exArr.processResponse(ctx, `[{"id":1},{"id":2}]`)
	require.NoError(t, err)
	assert.Equal(t, `[{"id":1},{"id":2}]`, got)

	// JSON array response with empty object schema (no declared properties)
	exEmpty := makeExecutor(&openapi3.Schema{Type: &openapi3.Types{openapi3.TypeObject}})
	got, err = exEmpty.processResponse(ctx, `[{"id":1}]`)
	require.NoError(t, err)
	assert.Equal(t, `[{"id":1}]`, got)

	// Non-JSON body with empty schema degrades to empty string
	got, err = exEmpty.processResponse(ctx, `ok`)
	require.NoError(t, err)
	assert.Equal(t, ``, got)
}

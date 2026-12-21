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

package nodes

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
)

func TestConvertInputs_JSONNumber(t *testing.T) {
	ctx := context.Background()
	schema := map[string]*vo.TypeInfo{
		"intField": {Type: vo.DataTypeInteger},
		"numField": {Type: vo.DataTypeNumber},
		"strField": {Type: vo.DataTypeString},
	}
	in := map[string]any{
		"intField": json.Number("123"),
		"numField": json.Number("123.4"),
		"strField": json.Number("456"),
	}

	out, warns, err := ConvertInputs(ctx, in, schema)
	require.NoError(t, err)
	assert.Nil(t, warns)
	assert.Equal(t, int64(123), out["intField"])
	assert.Equal(t, float64(123.4), out["numField"])
	assert.Equal(t, "456", out["strField"])
}

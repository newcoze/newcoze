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

package code

import (
	"context"
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/newcoze/newcoze/backend/domain/workflow"
	"github.com/newcoze/newcoze/backend/domain/workflow/config"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/nodes"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/schema"
	"github.com/newcoze/newcoze/backend/infra/coderunner"
	mockWorkflow "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow"
	mockcode "github.com/newcoze/newcoze/backend/internal/mock/domain/workflow/crossdomain/code"
	"github.com/newcoze/newcoze/backend/pkg/ctxcache"
)

func TestCode_AdaptBuildImportsAndCallbacks(t *testing.T) {
	ctx := context.Background()

	t.Run("convertCodeLanguage", func(t *testing.T) {
		l, err := convertCodeLanguage(3)
		require.NoError(t, err)
		assert.Equal(t, coderunner.Python, l)
		l, err = convertCodeLanguage(5)
		require.NoError(t, err)
		assert.Equal(t, coderunner.JavaScript, l)
		_, err = convertCodeLanguage(99)
		assert.Error(t, err)
	})

	t.Run("Adapt", func(t *testing.T) {
		cfg := &Config{}
		ns, err := cfg.Adapt(ctx, &vo.Node{
			ID: "c1",
			Data: &vo.Data{
				Meta:   &vo.NodeMetaFE{Title: "Code"},
				Inputs: &vo.Inputs{CodeRunner: &vo.CodeRunner{Code: "import json", Language: 3}},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, entity.NodeTypeCodeRunner, ns.Type)
		assert.Equal(t, coderunner.Python, cfg.Language)
	})

	t.Run("parsePythonImports and validatePythonImports", func(t *testing.T) {
		mods := parsePythonImports("# import socket\nimport json, math as m\nfrom httpx.client import get\n")
		assert.ElementsMatch(t, []string{"json", "math", "httpx"}, mods)

		mockey.PatchConvey("validatePythonImports", t, func() {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			mockRepo := mockWorkflow.NewMockRepository(ctrl)
			mockey.Mock(workflow.GetRepository).Return(mockRepo).Build()
			mockRepo.EXPECT().GetNodeOfCodeConfig().Return(&config.NodeOfCodeConfig{
				SupportThirdPartModules: []string{"httpx"},
			}).AnyTimes()

			assert.NoError(t, validatePythonImports("import json\nimport httpx"))
			assert.ErrorContains(t, validatePythonImports("import socket"), "security reasons")
			assert.ErrorContains(t, validatePythonImports("import evilpkg"), "No module named")

			// Build accepts JS (JavaScript runs in standalone newcoze-sandbox) and rejects unknown languages.
			mockRunner := mockcode.NewMockRunner(ctrl)
			mockey.Mock(coderunner.GetCodeRunner).Return(mockRunner).Build()

			_, err := (&Config{Language: coderunner.JavaScript, Code: "export async function main({params}) { return params; }"}).Build(ctx, &schema.NodeSchema{})
			assert.NoError(t, err)
			_, err = (&Config{Language: coderunner.Language("Ruby")}).Build(ctx, &schema.NodeSchema{})
			assert.ErrorContains(t, err, "unsupported language")

			built, err := (&Config{Language: coderunner.Python, Code: "import socket"}).Build(ctx, &schema.NodeSchema{})
			require.NoError(t, err)
			_, err = built.(*Runner).Invoke(ctx, map[string]any{})
			assert.ErrorContains(t, err, "security reasons")

			// Runner execution error
			rErr := &Runner{runner: mockRunner}
			mockRunner.EXPECT().Run(ctx, gomock.Any()).Return(nil, errors.New("sandbox crash"))
			_, err = rErr.Invoke(ctx, map[string]any{})
			assert.ErrorContains(t, err, "sandbox crash")
		})
	})

	t.Run("ToCallbackOutput", func(t *testing.T) {
		r := &Runner{}
		_, err := r.ToCallbackOutput(ctxcache.Init(ctx), map[string]any{})
		assert.ErrorContains(t, err, "raw output config is required")

		c := ctxcache.Init(ctx)
		ctxcache.Store(c, coderRunnerRawOutputCtxKey, map[string]any{"k": "v"})
		ctxcache.Store(c, coderRunnerWarnErrorLevelCtxKey, nodes.ConversionWarnings{{Path: "k", Type: vo.DataTypeInteger}})
		cb, err := r.ToCallbackOutput(c, map[string]any{"k": nil})
		require.NoError(t, err)
		require.NotNil(t, cb.RawOutput)
		assert.JSONEq(t, `{"k":"v"}`, *cb.RawOutput)
		assert.NotNil(t, cb.Error)
	})
}

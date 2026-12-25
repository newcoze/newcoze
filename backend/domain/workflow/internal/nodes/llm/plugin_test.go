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

package llm

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	"github.com/newcoze/newcoze/backend/domain/workflow/internal/execute"
)

type fakeCrossPluginTool struct {
	info       *schema.ToolInfo
	resp       string
	err        error
	gotArgs    string
	gotExecCfg workflowModel.ExecuteConfig
}

func (f *fakeCrossPluginTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return f.info, f.err
}

func (f *fakeCrossPluginTool) PluginInvoke(_ context.Context, args string, cfg workflowModel.ExecuteConfig) (string, error) {
	f.gotArgs = args
	f.gotExecCfg = cfg
	return f.resp, f.err
}

func TestPluginInvokableTool(t *testing.T) {
	ctx := context.Background()
	fake := &fakeCrossPluginTool{
		info: &schema.ToolInfo{Name: "my_tool", Desc: "desc"},
		resp: `{"ok":true}`,
	}
	tl := newInvokableTool(fake)

	info, err := tl.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, "my_tool", info.Name)

	out, err := tl.InvokableRun(ctx, `{"a":1}`, execute.WithExecuteConfig(workflowModel.ExecuteConfig{ID: 55}))
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, out)
	assert.Equal(t, `{"a":1}`, fake.gotArgs)
	assert.Equal(t, int64(55), fake.gotExecCfg.ID)
}

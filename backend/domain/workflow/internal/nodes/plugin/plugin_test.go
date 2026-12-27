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

package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	crossmcp "github.com/newcoze/newcoze/backend/crossdomain/mcp"
	workflowModel "github.com/newcoze/newcoze/backend/crossdomain/workflow/model"
	mcpEntity "github.com/newcoze/newcoze/backend/domain/mcp/entity"
	wfEntity "github.com/newcoze/newcoze/backend/domain/workflow/entity"
	"github.com/newcoze/newcoze/backend/domain/workflow/entity/vo"
	"github.com/newcoze/newcoze/backend/infra/mcpclient"
)

type fakeMCPService struct {
	res  *mcpclient.CallToolResult
	tool *mcpEntity.Tool
	err  error
}

func (f *fakeMCPService) GetServer(_ context.Context, _ int64) (*mcpEntity.Server, error) {
	return nil, nil
}
func (f *fakeMCPService) MGetServers(_ context.Context, _ []int64) ([]*mcpEntity.Server, error) {
	return nil, nil
}
func (f *fakeMCPService) ListServers(_ context.Context, _ int64, _ string, _ bool) ([]*mcpEntity.Server, error) {
	return nil, nil
}
func (f *fakeMCPService) GetTool(_ context.Context, _ int64) (*mcpEntity.Tool, error) {
	return f.tool, nil
}
func (f *fakeMCPService) MGetTools(_ context.Context, _ []int64) ([]*mcpEntity.Tool, error) {
	return nil, nil
}
func (f *fakeMCPService) ListTools(_ context.Context, _ int64) ([]*mcpEntity.Tool, error) {
	return nil, nil
}
func (f *fakeMCPService) ListToolsByServerIDs(_ context.Context, _ []int64, _ bool) ([]*mcpEntity.Tool, error) {
	return nil, nil
}
func (f *fakeMCPService) CallTool(_ context.Context, _ *crossmcp.CallToolRequest) (*mcpclient.CallToolResult, *mcpEntity.Tool, error) {
	return f.res, f.tool, f.err
}

func TestPlugin_AdaptBuildAndInvoke(t *testing.T) {
	ctx := context.Background()

	cfg := &Config{}
	n := &vo.Node{
		ID: "mcp1",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "MCP Tool"},
			Inputs: &vo.Inputs{
				PluginAPIParam: &vo.PluginAPIParam{
					APIParams: []*vo.Param{
						{Name: "pluginID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "10"}}},
						{Name: "apiID", Input: &vo.BlockInput{Value: &vo.BlockInputValue{Content: "20"}}},
					},
				},
			},
			Outputs: []any{&vo.Variable{Name: "result", Type: vo.VariableTypeString}},
		},
	}
	ns, err := cfg.Adapt(ctx, n)
	require.NoError(t, err)
	assert.Equal(t, wfEntity.NodeTypePlugin, ns.Type)
	assert.Equal(t, int64(10), cfg.PluginID)
	assert.Equal(t, int64(20), cfg.ToolID)

	built, err := cfg.Build(ctx, ns)
	require.NoError(t, err)
	p := built.(*Plugin)

	orig := crossmcp.DefaultSVC()
	defer crossmcp.SetDefaultSVC(orig)

	// StructuredContent output
	crossmcp.SetDefaultSVC(&fakeMCPService{
		res: &mcpclient.CallToolResult{
			StructuredContent: map[string]any{"status": "ok"},
		},
	})
	res, err := p.Invoke(ctx, map[string]any{"q": "hi"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"status": "ok"}, res)

	// Text fallback output
	crossmcp.SetDefaultSVC(&fakeMCPService{
		res: &mcpclient.CallToolResult{
			Text: "hello world",
		},
	})
	res, err = ExecutePlugin(ctx, map[string]any{}, &vo.PluginEntity{PluginID: 10}, 20, workflowModel.ExecuteConfig{})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"result": "hello world"}, res)

	// Error propagation
	crossmcp.SetDefaultSVC(&fakeMCPService{
		err: errors.New("mcp unreachable"),
	})
	_, err = ExecutePlugin(ctx, map[string]any{}, &vo.PluginEntity{PluginID: 10}, 20, workflowModel.ExecuteConfig{})
	assert.ErrorContains(t, err, "mcp unreachable")
}

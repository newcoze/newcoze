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

import { useCallback, useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  RESOURCE_PICKER_CONDITIONS,
  UICompositionModal,
  UICompositionModalMain,
  UICompositionModalSider,
  UIResourcePickerSider,
  useResourcePickerFilterIds,
} from '@newcoze-arch/bot-semi';
import {
  Avatar,
  Button,
  Empty,
  Input,
  Spin,
  Tag,
  Typography,
} from '@coze-arch/coze-design';

export interface SelectedMCPTool {
  server_id: string;
  server_name: string;
  server_icon: string;
  tool_id: string;
  tool_name: string;
  tool_description: string;
}

interface MCPToolRow {
  id: string;
  server_id: string;
  name: string;
  description: string;
  enabled: boolean;
}

interface MCPServerWithToolsRow {
  id: string;
  name: string;
  description: string;
  icon_url: string;
  endpoint: string;
  transport: string;
  tools: MCPToolRow[];
}

export interface UseMCPToolModalPartsParams {
  spaceId: string;
  visible?: boolean;
  /** Optional list of already-added tool IDs (used in LLM skill multi-select). */
  addedToolIds?: string[];
  onAddTool: (tool: SelectedMCPTool) => void | Promise<void>;
  onRemoveTool?: (toolId: string) => void;
}

export const useMCPToolModalParts = ({
  spaceId,
  visible = true,
  addedToolIds = [],
  onAddTool,
  onRemoveTool,
}: UseMCPToolModalPartsParams) => {
  const [pickerValue, setPickerValue] = useState<string>(
    RESOURCE_PICKER_CONDITIONS.ALL,
  );
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);
  const [servers, setServers] = useState<MCPServerWithToolsRow[]>([]);

  const { ids: filterIds, loading: filterLoading } = useResourcePickerFilterIds(
    {
      spaceId,
      kind: 'mcp',
      value: pickerValue,
    },
  );

  const loadServers = useCallback(async () => {
    if (!spaceId || !visible) {
      return;
    }
    if (filterLoading) {
      return;
    }
    if (filterIds && filterIds.length === 0) {
      setServers([]);
      return;
    }
    setLoading(true);
    try {
      const body: Record<string, unknown> = {
        space_id: spaceId,
        keyword: keyword.trim(),
        enabled_only: true,
      };
      if (filterIds) {
        body.server_ids = filterIds;
      }
      const res = await fetch('/api/mcp/server/list', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json = await res.json();
      if (!res.ok || json.code !== 0) {
        setServers([]);
        return;
      }
      setServers(json.data?.list || []);
    } catch {
      setServers([]);
    } finally {
      setLoading(false);
    }
  }, [spaceId, visible, keyword, filterIds, filterLoading]);

  useEffect(() => {
    loadServers();
  }, [loadServers]);

  const sider = (
    <UIResourcePickerSider
      spaceId={spaceId}
      kind="mcp"
      value={pickerValue}
      onChange={setPickerValue}
    />
  );

  const filter = (
    <div className="w-[260px]">
      <Input
        placeholder={tr('搜索 MCP 服务名称...', 'Search MCP server name...')}
        value={keyword}
        onChange={setKeyword}
        showClear
      />
    </div>
  );

  const content = loading ? (
    <div className="h-[320px] flex items-center justify-center">
      <Spin />
    </div>
  ) : servers.length === 0 ? (
    <div className="h-[320px] flex items-center justify-center">
      <Empty
        title={tr('暂无可用 MCP 工具', 'No Enabled MCP Tools')}
        description={tr(
          '请先在当前工作空间的「MCP 服务」页面接入服务、同步工具列表并保持启用状态。',
          'Connect an MCP server, sync its tools, and keep it enabled under the workspace "MCP Servers" page first.',
        )}
      />
    </div>
  ) : (
    <div className="flex flex-col gap-[12px] py-[8px]">
      {servers.map(srv => (
        <div
          key={srv.id}
          className="rounded-[10px] border border-solid coz-stroke-primary coz-bg-max p-[14px] flex flex-col gap-[10px]"
        >
          <div className="flex items-center justify-between gap-[10px]">
            <div className="flex items-center gap-[10px] min-w-0">
              <Avatar
                src={srv.icon_url}
                className="w-[32px] h-[32px] rounded-[6px] shrink-0"
              >
                {(srv.name || 'M').slice(0, 1).toUpperCase()}
              </Avatar>
              <div className="min-w-0">
                <div className="flex items-center gap-[6px]">
                  <Typography.Text
                    ellipsis={{ showTooltip: true, rows: 1 }}
                    className="font-semibold text-[14px]"
                  >
                    {srv.name}
                  </Typography.Text>
                  <Tag size="small" color="blue">
                    {srv.transport === 'sse' ? 'SSE' : 'Streamable HTTP'}
                  </Tag>
                </div>
                <div className="text-[12px] coz-fg-dim truncate">
                  {srv.description || srv.endpoint}
                </div>
              </div>
            </div>
            <span className="text-[12px] coz-fg-secondary shrink-0">
              {tr(`${srv.tools.length} 个工具`, `${srv.tools.length} tools`)}
            </span>
          </div>

          {srv.tools.length === 0 ? (
            <div className="text-[12px] coz-fg-dim pl-[42px]">
              {tr(
                '该 MCP 服务下暂无已启用的工具',
                'No enabled tools under this MCP server',
              )}
            </div>
          ) : (
            <div className="flex flex-col gap-[6px] pl-[42px]">
              {srv.tools.map(tool => {
                const added = addedToolIds.includes(tool.id);
                return (
                  <div
                    key={tool.id}
                    className="flex items-center justify-between gap-[12px] rounded-[6px] coz-bg-plus px-[10px] py-[8px]"
                  >
                    <div className="min-w-0">
                      <div className="font-mono text-[13px] font-medium truncate">
                        {tool.name}
                      </div>
                      <div className="text-[12px] coz-fg-secondary truncate">
                        {tool.description || tr('暂无描述', 'No description')}
                      </div>
                    </div>
                    {added && onRemoveTool ? (
                      <Button
                        size="small"
                        type="danger"
                        theme="light"
                        onClick={() => onRemoveTool(tool.id)}
                      >
                        {tr('移除', 'Remove')}
                      </Button>
                    ) : (
                      <Button
                        size="small"
                        color="hgltplus"
                        className="!bg-[#2B5CFF]"
                        disabled={added}
                        onClick={() =>
                          onAddTool({
                            server_id: srv.id,
                            server_name: srv.name,
                            server_icon: srv.icon_url,
                            tool_id: tool.id,
                            tool_name: tool.name,
                            tool_description: tool.description,
                          })
                        }
                      >
                        {added ? tr('已添加', 'Added') : tr('添加', 'Add')}
                      </Button>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      ))}
    </div>
  );

  return { sider, filter, content };
};

export interface UseMCPToolModalParams {
  spaceId: string;
  onAddTool: (tool: SelectedMCPTool) => void | Promise<void>;
  onClose?: () => void;
}

export const useMCPToolModal = ({
  spaceId,
  onAddTool,
  onClose,
}: UseMCPToolModalParams) => {
  const [visible, setVisible] = useState(false);

  const handleClose = () => {
    setVisible(false);
    onClose?.();
  };

  const parts = useMCPToolModalParts({
    spaceId,
    visible,
    onAddTool,
  });

  const node = (
    <UICompositionModal
      type="base-composition"
      header={tr('选择 MCP 工具', 'Select MCP Tools')}
      visible={visible}
      centered
      onCancel={handleClose}
      filter={parts.filter}
      sider={
        <UICompositionModalSider className="!pt-[16px]">
          <UICompositionModalSider.Content>
            {parts.sider}
          </UICompositionModalSider.Content>
        </UICompositionModalSider>
      }
      content={
        <UICompositionModalMain className="px-[16px]">
          {parts.content}
        </UICompositionModalMain>
      }
    />
  );

  return {
    node,
    open: () => setVisible(true),
    close: handleClose,
  };
};

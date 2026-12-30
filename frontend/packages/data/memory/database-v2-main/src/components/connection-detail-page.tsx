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

/* eslint-disable @newcoze-arch/max-line-per-function -- full-page database connection detail view */
import { useNavigate } from 'react-router-dom';
import React, { useCallback, useEffect, useState } from 'react';

import {
  IconCozArrowLeft,
  IconCozInfoCircle,
} from '@coze-arch/coze-design/icons';
import {
  Banner,
  Button,
  Empty,
  IconButton,
  Modal,
  Table,
  Tag,
  Toast,
  Tooltip,
} from '@coze-arch/coze-design';

import {
  DB_TYPE_META,
  type DatasourceConnection,
  type DatasourceTable,
  type ReferencingWorkflow,
} from '../types';
import { tr } from '../i18n';
import { datasourceApi, DatasourceInUseError } from '../api/datasource-api';
import { TableSchemaDrawer } from './table-schema-drawer';
import { ResourceInUseModal } from './resource-in-use-modal';
import { ConnectionFormModal } from './connection-form-modal';
import { BrowseTablesDrawer } from './browse-tables-drawer';

export interface ConnectionDetailPageProps {
  spaceId: string;
  connectionId: string;
}

/**
 * Layer 2 database page: displays external connection info and lets users
 * browse/select tables, inspect real-time columns (read-only), or unselect
 * tables with strong workflow reference protection.
 */
export const ConnectionDetailPage: React.FC<ConnectionDetailPageProps> = ({
  spaceId,
  connectionId,
}) => {
  const navigate = useNavigate();
  const [conn, setConn] = useState<DatasourceConnection | null>(null);
  const [tables, setTables] = useState<DatasourceTable[]>([]);
  const [loading, setLoading] = useState(false);
  const [testing, setTesting] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [browseOpen, setBrowseOpen] = useState(false);
  const [schemaTable, setSchemaTable] = useState<DatasourceTable | null>(null);
  const [blockedRefs, setBlockedRefs] = useState<ReferencingWorkflow[]>([]);
  const [blockedOpen, setBlockedOpen] = useState(false);

  const loadAll = useCallback(async () => {
    if (!connectionId) {
      return;
    }
    setLoading(true);
    try {
      const [connResp, tblResp] = await Promise.all([
        datasourceApi.getConnection(connectionId),
        datasourceApi.listTables({ connection_id: connectionId }),
      ]);
      setConn(connResp.connection);
      setTables(tblResp.tables || []);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [connectionId]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const handleTest = async () => {
    setTesting(true);
    try {
      await datasourceApi.testConnection({ connection_id: connectionId });
      Toast.success(tr('连接测试通过', 'Connection test passed'));
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const handleUnselect = (tbl: DatasourceTable) => {
    const label = `${tbl.schema_name ? `${tbl.schema_name}.` : ''}${tbl.table_name}`;
    Modal.confirm({
      title: tr(
        `移出授权表「${label}」？`,
        `Remove authorized table "${label}"?`,
      ),
      content: tr(
        '仅从本空间的可用表范围中移除，不会影响外部业务数据库中的真实数据表。若仍有流程引用该表，系统将拦截移除。',
        'Removes this table from the workspace authorized list without touching the external database. Blocked if any flow still references it.',
      ),
      okText: tr('确认移出', 'Remove'),
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await datasourceApi.unselectTable(tbl.id);
          Toast.success(
            tr('已移出授权表', 'Table removed from authorized list'),
          );
          loadAll();
        } catch (e) {
          if (e instanceof DatasourceInUseError) {
            setBlockedRefs(e.referencingWorkflows);
            setBlockedOpen(true);
            return;
          }
          Toast.error((e as Error).message);
        }
      },
    });
  };

  const dbMeta = conn ? DB_TYPE_META[conn.db_type] : null;
  const updatedTimeLabel = conn?.updated_at
    ? new Date(
        conn.updated_at > 1e12 ? conn.updated_at : conn.updated_at * 1000,
      ).toLocaleString()
    : '';

  return (
    <div className="h-full w-full flex flex-col coz-bg-primary overflow-hidden">
      {/* Unified Top Header */}
      <div className="h-[64px] px-[16px] border-b border-solid coz-stroke-primary coz-bg-max flex items-center justify-between gap-[16px] shrink-0">
        <div className="flex items-center gap-[8px] min-w-0">
          <IconButton
            icon={<IconCozArrowLeft />}
            color="secondary"
            onClick={() => navigate(`/space/${spaceId}/databases`)}
          />
          {conn?.icon_url ? (
            <img
              src={conn.icon_url}
              alt={conn.name}
              className="w-[36px] h-[36px] rounded-[9px] object-cover shrink-0 border border-solid coz-stroke-primary"
            />
          ) : (
            <div
              className="w-[36px] h-[36px] rounded-[9px] shrink-0 flex items-center justify-center text-white"
              style={{
                background: 'linear-gradient(135deg, #0D9488 0%, #059669 100%)',
              }}
            >
              <svg
                width="20"
                height="20"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <ellipse cx="12" cy="5" rx="9" ry="3" />
                <path d="M3 5v14a9 3 0 0 0 18 0V5" />
                <path d="M3 12a9 3 0 0 0 18 0" />
              </svg>
            </div>
          )}
          <div className="min-w-0 flex flex-col justify-center gap-[2px] pl-[2px]">
            <div className="flex items-center gap-[4px] min-w-0">
              <span className="text-[14px] font-semibold coz-fg-plus truncate max-w-[300px]">
                {conn?.name ||
                  tr('数据库连接详情', 'Database Connection Details')}
              </span>
              {conn?.description ? (
                <Tooltip content={conn.description}>
                  <IconButton
                    icon={<IconCozInfoCircle />}
                    color="secondary"
                    size="mini"
                  />
                </Tooltip>
              ) : null}
              {dbMeta ? (
                <Tag size="mini" color={dbMeta.color as 'blue'}>
                  {dbMeta.label}
                </Tag>
              ) : null}
            </div>
            {conn ? (
              <div className="flex items-center gap-[6px] flex-wrap">
                <Tag size="mini" color="primary" className="font-mono">
                  {conn.host}:{conn.port}/{conn.database_name}
                </Tag>
                <Tag size="mini" color="primary">
                  {tr(`账号：${conn.username}`, `User: ${conn.username}`)}
                </Tag>
                {updatedTimeLabel ? (
                  <Tag size="mini" color="primary">
                    {tr('更新于 ', 'Updated ')}
                    {updatedTimeLabel}
                  </Tag>
                ) : null}
              </div>
            ) : null}
          </div>
        </div>

        <div className="flex items-center gap-[8px] shrink-0">
          <Button loading={testing} onClick={handleTest}>
            {tr('测试连接', 'Test Connection')}
          </Button>
          <Button onClick={() => setEditOpen(true)} disabled={!conn}>
            {tr('编辑连接', 'Edit Connection')}
          </Button>
          <Button
            color="hgltplus"
            className="!bg-[#2B5CFF]"
            onClick={() => setBrowseOpen(true)}
            disabled={!conn}
          >
            {tr('授权数据表', 'Authorize Tables')}
          </Button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-[24px] flex flex-col gap-[16px]">
        <Banner
          type="info"
          closeIcon={null}
          description={tr(
            '平台实时读取外部数据库结构，不落盘副本、也不改动业务表结构。工作流中的「查询 / 新增 / 更新 / 删除」节点仅可操作下方已授权的表；「自定义 SQL」节点直接复用此连接账号权限，建议配置最小权限的业务数据库账号。',
            'Newcoze reads table schemas in real time without storing copies or altering your external database. Query / Insert / Update / Delete workflow nodes can only access tables authorized below; Custom SQL nodes inherit the database user’s permissions directly, so use a least-privilege account.',
          )}
        />

        <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
          {tables.length === 0 && !loading ? (
            <Empty
              title={tr('尚未授权可用数据表', 'No Tables Authorized Yet')}
              description={tr(
                '点击右上角「授权数据表」，从业务数据库中勾选允许工作流读写的数据表或视图。',
                'Click "Authorize Tables" in the top right to select tables or views that workflows are allowed to access.',
              )}
            />
          ) : (
            <Table
              tableProps={{
                loading,
                rowKey: 'id',
                dataSource: tables,
                pagination: false,
                columns: [
                  {
                    title: tr('表名', 'Table'),
                    render: (_: unknown, r: DatasourceTable) => (
                      <span className="font-mono text-[13px] font-medium">
                        {r.schema_name ? `${r.schema_name}.` : ''}
                        {r.table_name}
                      </span>
                    ),
                  },
                  {
                    title: tr('说明', 'Description'),
                    dataIndex: 'description',
                    render: (v?: string) => v || '-',
                  },
                  {
                    title: tr('操作', 'Actions'),
                    width: 220,
                    render: (_: unknown, r: DatasourceTable) => (
                      <div className="flex items-center gap-[8px]">
                        <Button size="small" onClick={() => setSchemaTable(r)}>
                          {tr('查看字段', 'View Columns')}
                        </Button>
                        <Button
                          size="small"
                          color="red"
                          onClick={() => handleUnselect(r)}
                        >
                          {tr('移出授权', 'Unauthorize')}
                        </Button>
                      </div>
                    ),
                  },
                ],
              }}
            />
          )}
        </div>

        <ConnectionFormModal
          visible={editOpen}
          spaceId={spaceId}
          initial={conn}
          onCancel={() => setEditOpen(false)}
          onSaved={() => {
            setEditOpen(false);
            loadAll();
          }}
        />

        <BrowseTablesDrawer
          visible={browseOpen}
          connectionId={connectionId}
          defaultSchema={conn?.options?.default_schema || ''}
          onClose={() => setBrowseOpen(false)}
          onAdded={loadAll}
        />

        <TableSchemaDrawer
          visible={Boolean(schemaTable)}
          tableId={schemaTable?.id}
          onClose={() => setSchemaTable(null)}
        />

        <ResourceInUseModal
          visible={blockedOpen}
          title={tr(
            '无法移出授权：该数据表仍被流程引用',
            'Cannot Unauthorize: Table Still Referenced by Flows',
          )}
          workflows={blockedRefs}
          onClose={() => setBlockedOpen(false)}
        />
      </div>
    </div>
  );
};

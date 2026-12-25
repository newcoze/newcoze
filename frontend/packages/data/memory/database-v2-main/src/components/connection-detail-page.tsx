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

import { useNavigate } from 'react-router-dom';
import React, { useCallback, useEffect, useState } from 'react';

import {
  Banner,
  Button,
  Empty,
  Modal,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  DB_TYPE_META,
  type DatasourceConnection,
  type DatasourceTable,
  type ReferencingWorkflow,
} from '../types';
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
      Toast.success('连接测试通过');
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  };

  const handleUnselect = (tbl: DatasourceTable) => {
    const label = `${tbl.schema_name ? `${tbl.schema_name}.` : ''}${tbl.table_name}`;
    Modal.confirm({
      title: `取消勾选「${label}」？`,
      content: '仅从本平台可用表列表中移除，不会影响外部数据库中的真实数据表。',
      okText: '确认取消勾选',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await datasourceApi.unselectTable(tbl.id);
          Toast.success('已取消勾选');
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

  return (
    <div className="h-full w-full overflow-y-auto p-[24px] flex flex-col gap-[16px]">
      <div className="flex items-center justify-between gap-[16px]">
        <div className="flex items-center gap-[12px] min-w-0">
          <Button onClick={() => navigate(`/space/${spaceId}/databases`)}>
            返回
          </Button>
          <div className="min-w-0">
            <div className="flex items-center gap-[8px]">
              <h1 className="text-[20px] font-semibold coz-fg-plus m-0 truncate">
                {conn?.name || '数据库连接详情'}
              </h1>
              {dbMeta ? (
                <Tag color={dbMeta.color as 'blue'}>{dbMeta.label}</Tag>
              ) : null}
            </div>
            {conn ? (
              <div className="text-[12px] font-mono coz-fg-secondary mt-[2px]">
                {conn.host}:{conn.port}/{conn.database_name}（账号：
                {conn.username}）
              </div>
            ) : null}
          </div>
        </div>

        <div className="flex items-center gap-[8px] shrink-0">
          <Button loading={testing} onClick={handleTest}>
            测试连接
          </Button>
          <Button onClick={() => setEditOpen(true)} disabled={!conn}>
            编辑连接
          </Button>
          <Button
            color="hgltplus"
            className="!bg-[#2B5CFF]"
            onClick={() => setBrowseOpen(true)}
            disabled={!conn}
          >
            添加表
          </Button>
        </div>
      </div>

      <Banner
        type="info"
        closeIcon={null}
        description="平台不保存列结构快照、不修改外部表结构。工作流「查询 / 新增 / 更新 / 删除」节点仅能选择下方已勾选的表；「自定义 SQL」节点只需选此连接，访问范围由外部数据库账号权限控制。"
      />

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
        {tables.length === 0 && !loading ? (
          <Empty
            title="尚未勾选任何表"
            description="点击右上角「添加表」从外部数据库中选择允许在工作流中使用的表。"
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
                  title: '表名',
                  render: (_: unknown, r: DatasourceTable) => (
                    <span className="font-mono text-[13px] font-medium">
                      {r.schema_name ? `${r.schema_name}.` : ''}
                      {r.table_name}
                    </span>
                  ),
                },
                {
                  title: '说明',
                  dataIndex: 'description',
                  render: (v?: string) => v || '-',
                },
                {
                  title: '操作',
                  width: 220,
                  render: (_: unknown, r: DatasourceTable) => (
                    <div className="flex items-center gap-[8px]">
                      <Button
                        size="small"
                        onClick={() => setSchemaTable(r)}
                      >
                        查看列结构
                      </Button>
                      <Button
                        size="small"
                        color="red"
                        onClick={() => handleUnselect(r)}
                      >
                        取消勾选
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
        title="无法取消勾选：数据表仍被工作流引用"
        workflows={blockedRefs}
        onClose={() => setBlockedOpen(false)}
      />
    </div>
  );
};

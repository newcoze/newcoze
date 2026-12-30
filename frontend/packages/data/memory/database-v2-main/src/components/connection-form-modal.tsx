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

import React, { useEffect, useState } from 'react';

import {
  Banner,
  Button,
  Input,
  InputNumber,
  Modal,
  Select,
  Toast,
} from '@coze-arch/coze-design';

import { DB_TYPE_META, type DatasourceConnection, type DBType } from '../types';
import { datasourceApi } from '../api/datasource-api';
import { tr } from '../i18n';

export interface ConnectionFormModalProps {
  visible: boolean;
  spaceId: string;
  initial?: DatasourceConnection | null;
  onCancel: () => void;
  onSaved: (conn: DatasourceConnection) => void;
}

const DB_TYPE_OPTIONS: Array<{ label: string; value: DBType }> = [
  { label: 'PostgreSQL 12+', value: 'postgres' },
  { label: 'MySQL 5.7+', value: 'mysql' },
  { label: 'SQL Server 2012+', value: 'sqlserver' },
  { label: 'Oracle 12c+', value: 'oracle' },
];

const getSslModeOptions = () => [
  {
    label: tr('默认 / 不加密 (disable)', 'Default / Unencrypted (disable)'),
    value: 'disable',
  },
  { label: tr('优先加密 (prefer)', 'Prefer TLS (prefer)'), value: 'preferred' },
  {
    label: tr('强制加密校验 (require)', 'Require TLS (require)'),
    value: 'require',
  },
  {
    label: tr(
      '加密但跳过证书校验 (skip-verify)',
      'TLS without cert check (skip-verify)',
    ),
    value: 'skip-verify',
  },
];

export const ConnectionFormModal: React.FC<ConnectionFormModalProps> = ({
  visible,
  spaceId,
  initial,
  onCancel,
  onSaved,
}) => {
  const isEdit = Boolean(initial?.id);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [dbType, setDbType] = useState<DBType>('postgres');
  const [host, setHost] = useState('');
  const [port, setPort] = useState<number>(5432);
  const [databaseName, setDatabaseName] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [sslMode, setSslMode] = useState('disable');
  const [defaultSchema, setDefaultSchema] = useState('');
  const [maxOpenConns, setMaxOpenConns] = useState<number>(5);
  const [maxRows, setMaxRows] = useState<number>(1000);
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    if (!visible) {
      return;
    }
    setErrorMsg('');
    if (initial) {
      setName(initial.name || '');
      setDescription(initial.description || '');
      setDbType(initial.db_type || 'postgres');
      setHost(initial.host || '');
      setPort(
        initial.port || DB_TYPE_META[initial.db_type || 'postgres'].defaultPort,
      );
      setDatabaseName(initial.database_name || '');
      setUsername(initial.username || '');
      setPassword('');
      setSslMode(initial.options?.ssl_mode || 'disable');
      setDefaultSchema(initial.options?.default_schema || '');
      setMaxOpenConns(initial.options?.max_open_conns || 5);
      setMaxRows(initial.options?.max_rows || 1000);
    } else {
      setName('');
      setDescription('');
      setDbType('postgres');
      setHost('');
      setPort(5432);
      setDatabaseName('');
      setUsername('');
      setPassword('');
      setSslMode('disable');
      setDefaultSchema('');
      setMaxOpenConns(5);
      setMaxRows(1000);
    }
  }, [visible, initial]);

  const handleDbTypeChange = (next: DBType) => {
    setDbType(next);
    if (!isEdit) {
      setPort(DB_TYPE_META[next].defaultPort);
    }
  };

  const buildPayload = () => ({
    name: name.trim(),
    description: description.trim(),
    db_type: dbType,
    host: host.trim(),
    port: Number(port) || DB_TYPE_META[dbType].defaultPort,
    database_name: databaseName.trim(),
    username: username.trim(),
    password,
    options: {
      ssl_mode: sslMode,
      default_schema: defaultSchema.trim() || undefined,
      max_open_conns: Number(maxOpenConns) || 5,
      max_rows: Number(maxRows) || 1000,
    },
  });

  const handleTest = async () => {
    setErrorMsg('');
    const p = buildPayload();
    if (!p.host || !p.database_name || !p.username) {
      setErrorMsg(
        tr(
          '请先填写主机地址、数据库名/服务名与用户名',
          'Please fill in host, database/service name, and username first',
        ),
      );
      return;
    }
    setTesting(true);
    try {
      await datasourceApi.testConnection({
        space_id: spaceId,
        connection_id: initial?.id,
        db_type: p.db_type,
        host: p.host,
        port: p.port,
        database_name: p.database_name,
        username: p.username,
        password: p.password,
        options: p.options,
      });
      Toast.success(tr('连接测试通过', 'Connection test passed'));
    } catch (e) {
      const msg = (e as Error).message;
      setErrorMsg(msg);
      Toast.error(msg);
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    setErrorMsg('');
    const p = buildPayload();
    if (!p.name || !p.host || !p.database_name || !p.username) {
      setErrorMsg(
        tr(
          '请完整填写连接名称、主机地址、数据库名/服务名与用户名',
          'Please fill in Connection Name, Host, Database/Service Name, and Username',
        ),
      );
      return;
    }
    setSaving(true);
    try {
      const resp = isEdit
        ? await datasourceApi.updateConnection({ id: initial!.id, ...p })
        : await datasourceApi.createConnection({ space_id: spaceId, ...p });
      Toast.success(
        isEdit
          ? tr('连接已验证并更新', 'Connection verified and updated')
          : tr('连接已验证并创建', 'Connection verified and created'),
      );
      onSaved(resp.connection);
    } catch (e) {
      setErrorMsg((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const dbMeta = DB_TYPE_META[dbType];

  return (
    <Modal
      visible={visible}
      title={
        isEdit
          ? tr('编辑业务数据库连接', 'Edit Business Database Connection')
          : tr('新建业务数据库连接', 'New Business Database Connection')
      }
      width={640}
      onCancel={onCancel}
      footer={
        <div className="flex items-center justify-between w-full">
          <Button
            color="primary"
            loading={testing}
            disabled={saving}
            onClick={handleTest}
          >
            {tr('测试连接', 'Test Connection')}
          </Button>
          <div className="flex items-center gap-[8px]">
            <Button color="primary" onClick={onCancel} disabled={saving}>
              {tr('取消', 'Cancel')}
            </Button>
            <Button
              color="hgltplus"
              className="nc-btn-primary"
              loading={saving}
              onClick={handleSave}
            >
              {tr('验证并保存', 'Verify & Save')}
            </Button>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <Banner
          type="warning"
          closeIcon={null}
          description={tr(
            '安全建议：工作流在处理线上 SDK 请求时将使用此数据库账号执行查询或写入，而「自定义 SQL」节点不受勾选表范围限制。请为此连接分配只读或最小业务表权限的专用账号。',
            'Security tip: Workflows execute queries and writes using this database account when serving live SDK requests, and Custom SQL nodes are not restricted to selected tables. Use a dedicated read-only or least-privilege database user.',
          )}
        />
        {errorMsg ? (
          <Banner type="danger" closeIcon={null} description={errorMsg} />
        ) : null}

        <div className="grid grid-cols-2 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('连接名称 *', 'Connection Name *')}</span>
            <Input
              value={name}
              onChange={setName}
              placeholder={tr(
                '例如：订单业务只读库',
                'e.g. Orders Read-Only DB',
              )}
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('数据库类型 *', 'Database Type *')}</span>
            <Select
              value={dbType}
              onChange={v => handleDbTypeChange(v as DBType)}
              optionList={DB_TYPE_OPTIONS}
              className="w-full"
            />
          </label>
        </div>

        <label className="flex flex-col gap-[4px] text-[13px]">
          <span>{tr('业务用途说明', 'Business Purpose')}</span>
          <Input
            value={description}
            onChange={setDescription}
            placeholder={tr(
              '可选，说明该库对应的业务系统与读写范围',
              'Optional: describe which business system and data scope this covers',
            )}
          />
        </label>

        <div className="grid grid-cols-3 gap-[12px]">
          <label className="col-span-2 flex flex-col gap-[4px] text-[13px]">
            <span>{tr('主机地址 (Host) *', 'Host *')}</span>
            <Input
              value={host}
              onChange={setHost}
              placeholder="db.example.com"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('端口 (Port) *', 'Port *')}</span>
            <InputNumber
              value={port}
              min={1}
              max={65535}
              onChange={v => setPort(Number(v) || dbMeta.defaultPort)}
              className="w-full"
            />
          </label>
        </div>

        <div className="grid grid-cols-2 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{dbMeta.dbNameLabel} *</span>
            <Input
              value={databaseName}
              onChange={setDatabaseName}
              placeholder={dbType === 'oracle' ? 'ORCLPDB1' : 'app_db'}
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('默认 Schema', 'Default Schema')}</span>
            <Input
              value={defaultSchema}
              onChange={setDefaultSchema}
              placeholder={
                dbType === 'postgres'
                  ? 'public'
                  : dbType === 'sqlserver'
                    ? 'dbo'
                    : tr('可选', 'Optional')
              }
            />
          </label>
        </div>

        <div className="grid grid-cols-2 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('用户名 *', 'Username *')}</span>
            <Input
              value={username}
              onChange={setUsername}
              placeholder="ro_user"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>
              {isEdit
                ? tr('密码（留空保留原密码）', 'Password (leave blank to keep)')
                : tr('密码', 'Password')}
            </span>
            <Input
              mode="password"
              value={password}
              onChange={setPassword}
              placeholder={
                isEdit ? '••••••••' : tr('请输入密码', 'Enter password')
              }
            />
          </label>
        </div>

        <div className="grid grid-cols-3 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('SSL 模式', 'SSL Mode')}</span>
            <Select
              value={sslMode}
              onChange={v => setSslMode(String(v))}
              optionList={getSslModeOptions()}
              className="w-full"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('连接池上限', 'Max Connections')}</span>
            <InputNumber
              value={maxOpenConns}
              min={1}
              max={50}
              onChange={v => setMaxOpenConns(Number(v) || 5)}
              className="w-full"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{tr('单次查询行数上限', 'Max Rows per Query')}</span>
            <InputNumber
              value={maxRows}
              min={1}
              max={10000}
              onChange={v => setMaxRows(Number(v) || 1000)}
              className="w-full"
            />
          </label>
        </div>
      </div>
    </Modal>
  );
};

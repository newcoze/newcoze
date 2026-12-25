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

import {
  DB_TYPE_META,
  type DatasourceConnection,
  type DBType,
} from '../types';
import { datasourceApi } from '../api/datasource-api';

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

const SSL_MODE_OPTIONS = [
  { label: '默认 / 不加密 (disable)', value: 'disable' },
  { label: '优先加密 (prefer)', value: 'preferred' },
  { label: '强制加密校验 (require)', value: 'require' },
  { label: '加密跳过证书校验 (skip-verify)', value: 'skip-verify' },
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
    setTesting(true);
    try {
      const p = buildPayload();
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
      Toast.success('连接测试通过');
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
      setErrorMsg('请完整填写连接名称、主机、数据库名/服务名和用户名');
      return;
    }
    setSaving(true);
    try {
      const resp = isEdit
        ? await datasourceApi.updateConnection({ id: initial!.id, ...p })
        : await datasourceApi.createConnection({ space_id: spaceId, ...p });
      Toast.success(isEdit ? '连接已测试并更新' : '连接已测试并创建');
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
      title={isEdit ? '编辑外部数据库连接' : '新建外部数据库连接'}
      width={640}
      onCancel={onCancel}
      footer={
        <div className="flex items-center justify-between w-full">
          <Button loading={testing} disabled={saving} onClick={handleTest}>
            测试连接
          </Button>
          <div className="flex items-center gap-[8px]">
            <Button onClick={onCancel} disabled={saving}>
              取消
            </Button>
            <Button
              color="hgltplus"
              className="!bg-[#2B5CFF]"
              loading={saving}
              onClick={handleSave}
            >
              测试并保存
            </Button>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-[12px]">
        <Banner
          type="warning"
          closeIcon={null}
          description="安全提示：自定义 SQL 节点不限制可访问的表。请为业务连接配置最小权限的外部数据库账号（建议按需授予只读或指定表权限）。"
        />
        {errorMsg ? (
          <Banner type="danger" closeIcon={null} description={errorMsg} />
        ) : null}

        <div className="grid grid-cols-2 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>连接名称 *</span>
            <Input
              value={name}
              onChange={setName}
              placeholder="例如：生产订单库"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>数据库类型 *</span>
            <Select
              value={dbType}
              onChange={v => handleDbTypeChange(v as DBType)}
              optionList={DB_TYPE_OPTIONS}
              className="w-full"
            />
          </label>
        </div>

        <label className="flex flex-col gap-[4px] text-[13px]">
          <span>备注说明</span>
          <Input
            value={description}
            onChange={setDescription}
            placeholder="可选，说明该连接用途与数据范围"
          />
        </label>

        <div className="grid grid-cols-3 gap-[12px]">
          <label className="col-span-2 flex flex-col gap-[4px] text-[13px]">
            <span>主机地址 (Host) *</span>
            <Input
              value={host}
              onChange={setHost}
              placeholder="db.example.com"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>端口 (Port) *</span>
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
            <span>默认 Schema</span>
            <Input
              value={defaultSchema}
              onChange={setDefaultSchema}
              placeholder={
                dbType === 'postgres'
                  ? 'public'
                  : dbType === 'sqlserver'
                    ? 'dbo'
                    : '可选'
              }
            />
          </label>
        </div>

        <div className="grid grid-cols-2 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>用户名 *</span>
            <Input value={username} onChange={setUsername} placeholder="ro_user" />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>{isEdit ? '密码（留空保持原密码）' : '密码'}</span>
            <Input
              mode="password"
              value={password}
              onChange={setPassword}
              placeholder={isEdit ? '••••••••' : '请输入密码'}
            />
          </label>
        </div>

        <div className="grid grid-cols-3 gap-[12px]">
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>SSL 模式</span>
            <Select
              value={sslMode}
              onChange={v => setSslMode(String(v))}
              optionList={SSL_MODE_OPTIONS}
              className="w-full"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>最大连接数</span>
            <InputNumber
              value={maxOpenConns}
              min={1}
              max={50}
              onChange={v => setMaxOpenConns(Number(v) || 5)}
              className="w-full"
            />
          </label>
          <label className="flex flex-col gap-[4px] text-[13px]">
            <span>单次最大行数</span>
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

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

import { useCallback, useEffect, useRef, useState } from 'react';

import {
  Button,
  Input,
  Modal,
  Select,
  Table,
  Tag,
  Toast,
} from '@coze-arch/coze-design';

import {
  adminFetch,
  type AdminSpace,
  type AdminSpaceMember,
  type AdminUser,
  formatTimestamp,
} from './api';

export const AdminSpacesPage = () => {
  const [spaces, setSpaces] = useState<AdminSpace[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState('');
  const [loading, setLoading] = useState(false);

  const [editSpace, setEditSpace] = useState<{
    id?: string;
    name: string;
    description: string;
  } | null>(null);

  const [memberSpace, setMemberSpace] = useState<AdminSpace | null>(null);
  const [allUsers, setAllUsers] = useState<AdminUser[]>([]);
  const [members, setMembers] = useState<
    Array<{ user_id: string; role_type: number }>
  >([]);
  const [addUserId, setAddUserId] = useState('');
  const [addRole, setAddRole] = useState(1);
  const [memberBusy, setMemberBusy] = useState(false);
  // Guards against a stale list being written while a request is in flight.
  const memberReqId = useRef(0);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const qs = new URLSearchParams({
        page: String(page),
        page_size: '20',
        ...(keyword.trim() ? { keyword: keyword.trim() } : {}),
      });
      const data = await adminFetch<{ list: AdminSpace[]; total: number }>(
        `/api/admin/spaces?${qs.toString()}`,
      );
      setSpaces(data.list || []);
      setTotal(data.total || 0);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [page, keyword]);

  useEffect(() => {
    load();
  }, [load]);

  const openMembers = async (sp: AdminSpace) => {
    setMemberSpace(sp);
    try {
      const [mData, uData] = await Promise.all([
        adminFetch<{ list: AdminSpaceMember[] }>(
          `/api/admin/spaces/${sp.id}/members`,
        ),
        adminFetch<{ list: AdminUser[] }>('/api/admin/users?page=1&page_size=200'),
      ]);
      setAllUsers(uData.list || []);
      setMembers(
        (mData.list || []).map(m => ({
          user_id: m.user_id,
          role_type: m.role_type,
        })),
      );
      setAddUserId('');
      setAddRole(1);
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const saveSpace = async () => {
    if (!editSpace) {
      return;
    }
    try {
      if (editSpace.id) {
        await adminFetch(`/api/admin/spaces/${editSpace.id}`, {
          method: 'PUT',
          body: JSON.stringify({
            name: editSpace.name,
            description: editSpace.description,
          }),
        });
        Toast.success('工作空间已更新');
      } else {
        await adminFetch('/api/admin/spaces', {
          method: 'POST',
          body: JSON.stringify({
            name: editSpace.name,
            description: editSpace.description,
          }),
        });
        Toast.success('工作空间已创建');
      }
      setEditSpace(null);
      load();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const deleteSpace = (sp: AdminSpace) => {
    Modal.confirm({
      title: `删除工作空间「${sp.name}」？`,
      content:
        '删除工作空间后，将同步移除所有成员关联并吊销该工作空间下的全部 API Key。请确认已备份相关资源。',
      okText: '确认删除',
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          await adminFetch(`/api/admin/spaces/${sp.id}`, { method: 'DELETE' });
          Toast.success('工作空间已删除');
          load();
        } catch (e) {
          Toast.error((e as Error).message);
        }
      },
    });
  };

  /**
   * Members are applied immediately: every add / remove / role change is
   * pushed to the server right away, so there is no "save" step to forget.
   * The endpoint replaces the whole membership set, hence the full list is
   * always sent.
   */
  const pushMembers = async (
    next: Array<{ user_id: string; role_type: number }>,
  ) => {
    if (!memberSpace) {
      return false;
    }
    const reqId = ++memberReqId.current;
    setMemberBusy(true);
    try {
      await adminFetch(`/api/admin/spaces/${memberSpace.id}/members`, {
        method: 'PUT',
        body: JSON.stringify({ members: next }),
      });
      if (reqId !== memberReqId.current) {
        return false;
      }
      setMembers(next);
      Toast.success('工作空间成员已更新');
      // Refresh the member count shown in the table.
      load();
      return true;
    } catch (e) {
      Toast.error((e as Error).message);
      return false;
    } finally {
      if (reqId === memberReqId.current) {
        setMemberBusy(false);
      }
    }
  };

  const memberOptions = allUsers
    .filter(u => !members.some(m => m.user_id === u.user_id))
    .map(u => ({
      label: `${u.name || u.email} (${u.email})${u.is_admin ? ' · 管理员' : ''}`,
      value: u.user_id,
    }));

  return (
    <div className="flex flex-col gap-[16px]">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-[20px] font-semibold m-0">工作空间</h2>
          <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0">
            系统不默认创建个人工作空间；管理员也不会天然加入所有工作空间，请在此显式添加成员并授予编辑或只读权限。
          </p>
        </div>
        <Button
          color="hgltplus"
          className="!bg-[#2B5CFF]"
          onClick={() => setEditSpace({ name: '', description: '' })}
        >
          创建工作空间
        </Button>
      </div>

      <div className="flex items-center gap-[8px]">
        <div className="w-[280px]">
          <Input
            placeholder="搜索工作空间名称"
            value={keyword}
            onChange={v => {
              setKeyword(v);
              setPage(1);
            }}
            showClear
          />
        </div>
        <Button theme="borderless" onClick={load}>刷新</Button>
      </div>

      <div className="coz-bg-max rounded-[12px] border border-solid coz-stroke-primary p-[12px]">
        <Table
          tableProps={{
            loading,
            dataSource: spaces,
            rowKey: 'id',
            pagination: {
              currentPage: page,
              pageSize: 20,
              total,
              onPageChange: setPage,
            },
            columns: [
              {
                title: '工作空间名称',
                render: (_: any, r: AdminSpace) => (
                  <div>
                    <div className="font-medium">{r.name}</div>
                    <div className="text-[12px] coz-fg-dim">ID: {r.id}</div>
                  </div>
                ),
              },
              { title: '描述', dataIndex: 'description' },
              {
                title: '成员数',
                width: 90,
                render: (_: any, r: AdminSpace) => (
                  <Tag color="blue" size="small">
                    {r.member_count} 人
                  </Tag>
                ),
              },
              {
                title: '创建时间',
                width: 170,
                render: (_: any, r: AdminSpace) => formatTimestamp(r.created_at),
              },
              {
                title: '操作',
                width: 240,
                render: (_: any, r: AdminSpace) => (
                  <div className="flex items-center gap-[8px]">
                    <Button size="small" onClick={() => openMembers(r)}>
                      管理成员
                    </Button>
                    <Button
                      size="small"
                      onClick={() =>
                        setEditSpace({
                          id: r.id,
                          name: r.name,
                          description: r.description,
                        })
                      }
                    >
                      编辑
                    </Button>
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      onClick={() => deleteSpace(r)}
                    >
                      删除
                    </Button>
                  </div>
                ),
              },
            ],
          }}
        />
      </div>

      <Modal
        title={editSpace?.id ? '编辑工作空间' : '创建工作空间'}
        visible={Boolean(editSpace)}
        onCancel={() => setEditSpace(null)}
        onOk={saveSpace}
        okText="保存"
      >
        <div className="flex flex-col gap-[12px]">
          <div>
            <div className="text-[13px] mb-[4px]">工作空间名称 *</div>
            <Input
              value={editSpace?.name ?? ''}
              onChange={v =>
                setEditSpace(prev => (prev ? { ...prev, name: v } : null))
              }
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">描述</div>
            <Input
              value={editSpace?.description ?? ''}
              onChange={v =>
                setEditSpace(prev =>
                  prev ? { ...prev, description: v } : null,
                )
              }
            />
          </div>
        </div>
      </Modal>

      <Modal
        title={`管理成员：${memberSpace?.name ?? ''}`}
        visible={Boolean(memberSpace)}
        width={680}
        onCancel={() => setMemberSpace(null)}
        footer={
          <div className="flex justify-end">
            <Button onClick={() => setMemberSpace(null)}>关闭</Button>
          </div>
        }
      >
        <div className="flex flex-col gap-[12px]">
          <div className="text-[12px] coz-fg-secondary">
            添加、移除成员或调整角色后立即生效，无需再保存。
          </div>
          <div className="flex items-center gap-[8px]">
            <Select
              placeholder="选择要加入的用户"
              filter
              value={addUserId || undefined}
              onChange={v => setAddUserId(String(v))}
              optionList={memberOptions}
              className="flex-1"
            />
            <Select
              value={addRole}
              onChange={v => setAddRole(Number(v))}
              optionList={[
                { label: '编辑成员', value: 1 },
                { label: '只读成员', value: 2 },
              ]}
              className="w-[120px]"
            />
            <Button
              disabled={!addUserId || memberBusy}
              loading={memberBusy}
              onClick={async () => {
                if (!addUserId) {
                  return;
                }
                const ok = await pushMembers([
                  ...members,
                  { user_id: addUserId, role_type: addRole },
                ]);
                if (ok) {
                  setAddUserId('');
                }
              }}
            >
              添加
            </Button>
          </div>
          <Table
            tableProps={{
              pagination: false,
              rowKey: 'user_id',
              dataSource: members,
              columns: [
                {
                  title: '成员',
                  render: (
                    _: any,
                    r: { user_id: string; role_type: number },
                  ) => {
                    const u = allUsers.find(x => x.user_id === r.user_id);
                    return u ? `${u.name || u.email} (${u.email})` : r.user_id;
                  },
                },
                {
                  title: '角色',
                  width: 150,
                  render: (
                    _: any,
                    r: { user_id: string; role_type: number },
                  ) => (
                    <Select
                      size="small"
                      disabled={memberBusy}
                      value={r.role_type}
                      onChange={v =>
                        pushMembers(
                          members.map(m =>
                            m.user_id === r.user_id
                              ? { ...m, role_type: Number(v) }
                              : m,
                          ),
                        )
                      }
                      optionList={[
                        { label: '编辑成员', value: 1 },
                        { label: '只读成员', value: 2 },
                      ]}
                    />
                  ),
                },
                {
                  title: '操作',
                  width: 80,
                  render: (_: any, r: { user_id: string }) => (
                    <Button
                      size="small"
                      theme="borderless"
                      type="danger"
                      disabled={memberBusy}
                      onClick={() =>
                        pushMembers(
                          members.filter(m => m.user_id !== r.user_id),
                        )
                      }
                    >
                      移除
                    </Button>
                  ),
                },
              ],
            }}
          />
        </div>
      </Modal>
    </div>
  );
};

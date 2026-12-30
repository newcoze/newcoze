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

import React, { useCallback, useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import {
  Banner,
  Button,
  Empty,
  Modal,
  Spin,
  Tag,
  Toast,
  Tooltip,
  UIButton,
} from '@newcoze-arch/bot-semi';
import { IconHistory } from '@douyinfe/semi-icons';

import styles from '../index.module.less';
import { useGlobalState } from '../../../hooks';

interface WorkflowVersionItem {
  version: string;
  version_description: string;
  created_at: number;
  creator_id: string;
  status: number; // 1=active, 2=unpublished
  unpublished_at: number;
}

interface WorkflowVersionRef {
  workflow_id: string;
  workflow_name: string;
  workflow_mode: number; // 0=workflow, 3=chatflow
  referencing_version: string;
  is_draft: boolean;
}

async function postWorkflowVersionAPI<T>(
  path: string,
  body: Record<string, unknown>,
): Promise<T> {
  const res = await fetch(path, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || (json.code !== undefined && json.code !== 0)) {
    throw new Error(json.msg || `HTTP ${res.status}`);
  }
  return json.data as T;
}

function formatTime(ms?: number): string {
  if (!ms) {
    return '-';
  }
  try {
    return new Date(ms).toLocaleString();
  } catch {
    return '-';
  }
}

export const VersionListButton: React.FC = () => {
  const { spaceId, workflowId, readonly, isViewHistory } = useGlobalState();
  const [visible, setVisible] = useState(false);
  const [loading, setLoading] = useState(false);
  const [versions, setVersions] = useState<WorkflowVersionItem[]>([]);
  const [busyVersion, setBusyVersion] = useState<string | null>(null);

  const [step2Target, setStep2Target] = useState<{
    version: string;
    refs: WorkflowVersionRef[];
  } | null>(null);
  const [step2Loading, setStep2Loading] = useState(false);

  const loadVersions = useCallback(async () => {
    if (!spaceId || !workflowId) {
      return;
    }
    setLoading(true);
    try {
      const data = await postWorkflowVersionAPI<{
        versions: WorkflowVersionItem[];
      }>('/api/workflow_api/version_list', {
        space_id: spaceId,
        workflow_id: workflowId,
      });
      setVersions(data?.versions || []);
    } catch (e) {
      Toast.error(
        (e as Error).message ||
          tr('获取版本列表失败', 'Failed to load versions'),
      );
    } finally {
      setLoading(false);
    }
  }, [spaceId, workflowId]);

  useEffect(() => {
    if (visible) {
      loadVersions();
    }
  }, [visible, loadVersions]);

  const executeUnpublish = useCallback(
    async (version: string) => {
      setBusyVersion(version);
      try {
        await postWorkflowVersionAPI('/api/workflow_api/version_unpublish', {
          space_id: spaceId,
          workflow_id: workflowId,
          version,
        });
        Toast.success(
          tr(`版本 ${version} 已下架`, `Version ${version} unpublished`),
        );
        await loadVersions();
      } catch (e) {
        Toast.error(
          (e as Error).message || tr('下架失败', 'Failed to unpublish'),
        );
      } finally {
        setBusyVersion(null);
      }
    },
    [spaceId, workflowId, loadVersions],
  );

  const handleClickUnpublish = useCallback(
    (item: WorkflowVersionItem) => {
      Modal.confirm({
        title: tr(
          `确认下架版本 ${item.version}？`,
          `Unpublish ${item.version}?`,
        ),
        content: tr(
          '下架操作不可逆。下架后该版本将无法再被调用，它所引用的其他资源将可以安全删除或下架。',
          'This action is irreversible. Once unpublished, this version can no longer be invoked, and resources it references can be safely deleted or unpublished.',
        ),
        okText: tr('确认下架', 'Unpublish'),
        cancelText: tr('取消', 'Cancel'),
        okButtonProps: { type: 'danger' },
        onOk: async () => {
          setBusyVersion(item.version);
          try {
            const data = await postWorkflowVersionAPI<{
              references: WorkflowVersionRef[];
            }>('/api/workflow_api/version_references', {
              space_id: spaceId,
              workflow_id: workflowId,
              version: item.version,
            });
            const refs = data?.references || [];
            if (refs.length > 0) {
              setBusyVersion(null);
              setStep2Target({ version: item.version, refs });
              return;
            }
            await executeUnpublish(item.version);
          } catch (e) {
            setBusyVersion(null);
            Toast.error(
              (e as Error).message ||
                tr('检查引用关系失败', 'Failed to check references'),
            );
          }
        },
      });
    },
    [spaceId, workflowId, executeUnpublish],
  );

  const handleStep2Confirm = useCallback(async () => {
    if (!step2Target) {
      return;
    }
    setStep2Loading(true);
    try {
      await executeUnpublish(step2Target.version);
      setStep2Target(null);
    } finally {
      setStep2Loading(false);
    }
  }, [step2Target, executeUnpublish]);

  if (isViewHistory) {
    return null;
  }

  return (
    <>
      <Tooltip content={tr('版本列表', 'Versions')} position="bottom">
        <UIButton
          className={styles['icon-copy']}
          onClick={() => setVisible(true)}
          icon={<IconHistory />}
          data-testid="workflow.detail.title.versions"
        />
      </Tooltip>

      <Modal
        title={tr('发布版本列表', 'Published Versions')}
        visible={visible}
        onCancel={() => setVisible(false)}
        footer={null}
        width={620}
      >
        <Spin spinning={loading}>
          {versions.length === 0 && !loading ? (
            <div className="py-[24px]">
              <Empty
                description={tr('暂无已发布版本', 'No published versions yet')}
              />
            </div>
          ) : (
            <div className="flex flex-col gap-[10px] max-h-[440px] overflow-y-auto py-[4px]">
              {versions.map(v => {
                const isActive = v.status === 1;
                return (
                  <div
                    key={v.version}
                    className="flex items-start justify-between gap-[12px] p-[12px] rounded-[8px] border border-solid coz-stroke-primary coz-bg-max"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-[8px] flex-wrap">
                        <span className="font-mono font-semibold text-[14px] coz-fg-plus">
                          {v.version}
                        </span>
                        <Tag size="small" color={isActive ? 'green' : 'grey'}>
                          {isActive
                            ? tr('线上运行', 'Live')
                            : tr('已下架', 'Unpublished')}
                        </Tag>
                        <span className="text-[12px] coz-fg-dim">
                          {tr('发布于 ', 'Published ')}
                          {formatTime(v.created_at)}
                        </span>
                      </div>
                      {v.version_description ? (
                        <div className="text-[12px] coz-fg-secondary mt-[4px] break-words">
                          {v.version_description}
                        </div>
                      ) : null}
                      {!isActive && v.unpublished_at ? (
                        <div className="text-[12px] coz-fg-dim mt-[4px]">
                          {tr('下架于 ', 'Unpublished ')}
                          {formatTime(v.unpublished_at)}
                        </div>
                      ) : null}
                    </div>
                    {isActive && !readonly ? (
                      <Button
                        size="small"
                        type="danger"
                        theme="borderless"
                        loading={busyVersion === v.version}
                        onClick={() => handleClickUnpublish(v)}
                      >
                        {tr('下架', 'Unpublish')}
                      </Button>
                    ) : null}
                  </div>
                );
              })}
            </div>
          )}
        </Spin>
      </Modal>

      <Modal
        title={tr(
          `二次确认：强行下架版本 ${step2Target?.version ?? ''}`,
          `Confirm Force Unpublish ${step2Target?.version ?? ''}`,
        )}
        visible={Boolean(step2Target)}
        onCancel={() => setStep2Target(null)}
        onOk={handleStep2Confirm}
        okText={tr('我已知晓风险，确认下架', 'I Understand, Force Unpublish')}
        cancelText={tr('取消', 'Cancel')}
        okButtonProps={{ type: 'danger', loading: step2Loading }}
        width={560}
      >
        <div className="flex flex-col gap-[12px]">
          <Banner
            type="danger"
            fullMode={false}
            description={tr(
              '检测到以下对话流或工作流正在引用该版本！继续下架将导致引用了该资源的版本不可用，且下架操作不可逆。',
              'The following chatflows or workflows reference this version! Unpublishing will cause those referencing versions to become unavailable, and this action is irreversible.',
            )}
          />
          <div className="flex flex-col gap-[6px] max-h-[240px] overflow-y-auto">
            {(step2Target?.refs || []).map((r, idx) => (
              <div
                key={`${r.workflow_id}-${r.referencing_version || 'draft'}-${idx}`}
                className="flex items-center justify-between gap-[8px] px-[10px] py-[8px] rounded-[6px] border border-solid coz-stroke-primary"
              >
                <div className="flex items-center gap-[6px] min-w-0">
                  <Tag
                    size="small"
                    color={r.workflow_mode === 3 ? 'purple' : 'blue'}
                  >
                    {r.workflow_mode === 3
                      ? tr('对话流', 'Chatflow')
                      : tr('工作流', 'Workflow')}
                  </Tag>
                  <span className="font-medium text-[13px] truncate">
                    {r.workflow_name || r.workflow_id}
                  </span>
                </div>
                <Tag size="small" color={r.is_draft ? 'amber' : 'cyan'}>
                  {r.is_draft
                    ? tr('草稿', 'Draft')
                    : r.referencing_version || tr('已发布', 'Published')}
                </Tag>
              </div>
            ))}
          </div>
        </div>
      </Modal>
    </>
  );
};

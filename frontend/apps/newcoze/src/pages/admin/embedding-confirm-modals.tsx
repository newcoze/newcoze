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

import { useEffect, useState } from 'react';

import {
  Banner,
  Button,
  Checkbox,
  Modal,
  Select,
} from '@coze-arch/coze-design';

import { getProfileDisplayName, getTotalRefCount } from './embedding-types';
import type { EmbeddingProfileRecord, EmbeddingProfileRefSummary } from './api';

interface EmbeddingDeleteModalProps {
  target: EmbeddingProfileRecord | null;
  allProfiles: EmbeddingProfileRecord[];
  deleting: boolean;
  onViewReferences: (profile: EmbeddingProfileRecord) => void;
  onCancel: () => void;
  onConfirm: (opts: { force: boolean; nextDefaultId?: string }) => void;
}

export const EmbeddingDeleteModal = ({
  target,
  allProfiles,
  deleting,
  onViewReferences,
  onCancel,
  onConfirm,
}: EmbeddingDeleteModalProps) => {
  const [ackRisk, setAckRisk] = useState(false);
  const [nextDefaultId, setNextDefaultId] = useState('');

  const others = target
    ? allProfiles.filter(p => p.profile_id !== target.profile_id)
    : [];
  const totalRefs = getTotalRefCount(target);
  const isDefault = Boolean(target?.is_default);
  const isLast = others.length === 0;
  const needsRiskAck = totalRefs > 0 || (isDefault && isLast);
  const needsNextDefault = isDefault && !isLast;

  useEffect(() => {
    setAckRisk(false);
    setNextDefaultId(others[0]?.profile_id || '');
  }, [target?.profile_id]);

  const confirmDisabled =
    (needsRiskAck && !ackRisk) || (needsNextDefault && !nextDefaultId);

  return (
    <Modal
      visible={Boolean(target)}
      title={
        target
          ? `删除向量模型「${getProfileDisplayName(target)}」`
          : '删除向量模型'
      }
      onCancel={onCancel}
      confirmLoading={deleting}
      okText={needsRiskAck ? '确认强制删除' : '确认删除'}
      okButtonProps={{ type: 'danger', disabled: confirmDisabled }}
      onOk={() =>
        onConfirm({
          force: needsRiskAck,
          nextDefaultId: needsNextDefault ? nextDefaultId : undefined,
        })
      }
      width={540}
    >
      {target ? (
        <div className="flex flex-col gap-[12px]">
          {totalRefs > 0 ? (
            <Banner
              type="danger"
              fullMode={false}
              closeIcon={null}
              description={
                <div className="flex flex-col gap-[6px]">
                  <div>
                    该向量模型当前正被{' '}
                    <strong>{target.knowledge_count} 个知识库草稿</strong>、
                    <strong>{target.active_release_count} 个生效版本</strong>
                    {target.building_release_count > 0
                      ? `、${target.building_release_count} 个构建中版本`
                      : ''}
                    {target.revoked_release_count > 0
                      ? `、${target.revoked_release_count} 个已下架版本`
                      : ''}{' '}
                    引用。
                  </div>
                  <div>
                    强制删除后，依赖该模型的已发布版本将
                    <strong>立即无法进行语义 / 混合检索</strong>
                    ；相关知识库需重新发布新版本以切换到当前默认模型。
                  </div>
                  <div>
                    <Button
                      size="small"
                      theme="borderless"
                      className="!px-0 !text-[#2B5CFF]"
                      onClick={() => onViewReferences(target)}
                    >
                      查看受影响的引用明细 →
                    </Button>
                  </div>
                </div>
              }
            />
          ) : (
            <div className="text-[13px] coz-fg-primary">
              该向量模型当前未被任何知识库或历史发布版本引用，删除后不可恢复。
            </div>
          )}

          {needsNextDefault ? (
            <div className="flex flex-col gap-[6px]">
              <div className="text-[13px] font-medium coz-fg-primary">
                指定新的全局默认向量模型 *
              </div>
              <Select
                className="w-full"
                value={nextDefaultId}
                onChange={v => setNextDefaultId(String(v))}
                optionList={others.map(p => ({
                  value: p.profile_id,
                  label: `${getProfileDisplayName(p)} (${p.model || p.provider} · ${p.dim} 维)`,
                }))}
              />
              <div className="text-[12px] coz-fg-secondary">
                删除当前默认模型时，将自动把所选模型设为新的全局默认。
              </div>
            </div>
          ) : null}

          {isDefault && isLast ? (
            <Banner
              type="warning"
              fullMode={false}
              closeIcon={null}
              description="这是平台唯一的向量模型。删除后平台没有默认向量模型；在配置新模型前，工作空间无法新建知识库或发布新版本。"
            />
          ) : null}

          {needsRiskAck ? (
            <Checkbox
              checked={ackRisk}
              onChange={e => setAckRisk(Boolean(e.target.checked))}
            >
              <span className="text-[13px]">
                {totalRefs > 0
                  ? '我已知晓该操作会导致上述知识库或历史发布版本检索失效'
                  : '我已知晓：删除唯一的默认模型后，在配置新模型前无法新建或发布知识库'}
              </span>
            </Checkbox>
          ) : null}
        </div>
      ) : null}
    </Modal>
  );
};

interface BreakingEditConfirmModalProps {
  visible: boolean;
  profileName: string;
  summary: EmbeddingProfileRefSummary | null;
  saving: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export const EmbeddingBreakingEditConfirmModal = ({
  visible,
  profileName,
  summary,
  saving,
  onCancel,
  onConfirm,
}: BreakingEditConfirmModalProps) => {
  const [ackRisk, setAckRisk] = useState(false);

  useEffect(() => {
    if (visible) {
      setAckRisk(false);
    }
  }, [visible]);

  return (
    <Modal
      visible={visible}
      title={`确认修改向量空间参数「${profileName}」？`}
      onCancel={onCancel}
      confirmLoading={saving}
      okText="已知晓风险，继续保存"
      okButtonProps={{ type: 'danger', disabled: !ackRisk }}
      onOk={onConfirm}
      width={540}
    >
      <div className="flex flex-col gap-[12px]">
        <Banner
          type="warning"
          fullMode={false}
          closeIcon={null}
          description={
            <div className="flex flex-col gap-[6px]">
              <div>
                该向量模型正被{' '}
                <strong>{summary?.knowledge_count || 0} 个知识库草稿</strong>、
                <strong>{summary?.active_release_count || 0} 个生效版本</strong>
                引用。
              </div>
              <div>
                修改接口协议、模型标识、地址、维度或透传参数会改变向量空间：
                已发布版本的检索结果可能严重退化，若修改了维度则会直接报错失败。
              </div>
              <div>
                <strong>建议做法</strong>
                ：点击取消，改为「新增向量模型」并设为全局默认，由业务方发布新版本平滑迁移。
              </div>
            </div>
          }
        />
        <Checkbox
          checked={ackRisk}
          onChange={e => setAckRisk(Boolean(e.target.checked))}
        >
          <span className="text-[13px]">
            我已知晓该修改可能破坏历史版本向量兼容性，仍要继续保存
          </span>
        </Checkbox>
      </div>
    </Modal>
  );
};

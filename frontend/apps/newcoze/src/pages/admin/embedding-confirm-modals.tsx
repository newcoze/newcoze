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

import { tr } from '@newcoze-arch/i18n';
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
          ? tr(
              `删除向量模型「${getProfileDisplayName(target)}」`,
              `Delete Embedding Model "${getProfileDisplayName(target)}"`,
            )
          : tr('删除向量模型', 'Delete Embedding Model')
      }
      onCancel={onCancel}
      confirmLoading={deleting}
      okText={
        needsRiskAck
          ? tr('确认强制删除', 'Force Delete')
          : tr('确认删除', 'Delete')
      }
      cancelText={tr('取消', 'Cancel')}
      okButtonProps={{ color: 'red', disabled: confirmDisabled }}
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
                    {tr(
                      `该向量模型当前正被 ${target.knowledge_count} 个知识库草稿、${target.active_release_count} 个线上生效版本` +
                        (target.building_release_count > 0
                          ? `、${target.building_release_count} 个构建中版本`
                          : '') +
                        (target.revoked_release_count > 0
                          ? `、${target.revoked_release_count} 个已下架版本`
                          : '') +
                        ' 引用。',
                      `Currently referenced by ${target.knowledge_count} knowledge drafts and ${target.active_release_count} live versions` +
                        (target.building_release_count > 0
                          ? `, ${target.building_release_count} building versions`
                          : '') +
                        (target.revoked_release_count > 0
                          ? `, ${target.revoked_release_count} retired versions`
                          : '') +
                        '.',
                    )}
                  </div>
                  <div>
                    {tr(
                      '强制删除后，依赖该模型的线上版本将立即无法执行语义与混合检索（工作流及 SDK 检索调用会报错）；相关知识库需重新发布新版本才能切换到新模型。',
                      'Force-deleting immediately breaks semantic and hybrid retrieval for live versions relying on this model (workflow and SDK retrieval calls will fail) until new versions are published.',
                    )}
                  </div>
                  <div>
                    <Button
                      color="secondary"
                      size="small"
                      theme="borderless"
                      className="!px-0 !text-[#2B5CFF]"
                      onClick={() => onViewReferences(target)}
                    >
                      {tr(
                        '查看受影响的知识库与版本明细 →',
                        'View affected knowledge bases & versions →',
                      )}
                    </Button>
                  </div>
                </div>
              }
            />
          ) : (
            <div className="text-[13px] coz-fg-primary">
              {tr(
                '该向量模型当前未被任何知识库草稿或历史版本引用，可安全删除（删除后不可恢复）。',
                'This embedding model is not referenced by any knowledge draft or version and can be safely deleted (cannot be undone).',
              )}
            </div>
          )}

          {needsNextDefault ? (
            <div className="flex flex-col gap-[6px]">
              <div className="text-[13px] font-medium coz-fg-primary">
                {tr(
                  '指定接替的全局默认向量模型 *',
                  'Select Replacement Global Default *',
                )}
              </div>
              <Select
                className="w-full"
                value={nextDefaultId}
                onChange={v => setNextDefaultId(String(v))}
                optionList={others.map(p => ({
                  value: p.profile_id,
                  label: `${getProfileDisplayName(p)} (${p.model || p.provider} · ${tr(`${p.dim} 维`, `${p.dim}d`)})`,
                }))}
              />
              <div className="text-[12px] coz-fg-secondary">
                {tr(
                  '删除当前默认模型时，所选模型将自动成为新的全局默认，供后续新建知识库与新版本发布使用。',
                  'The selected model will become the new global default for future knowledge bases and version releases.',
                )}
              </div>
            </div>
          ) : null}

          {isDefault && isLast ? (
            <Banner
              type="warning"
              fullMode={false}
              closeIcon={null}
              description={tr(
                '这是平台当前唯一的向量模型。删除后在接入新向量模型前，各工作空间将无法新建内置知识库或发布新版本。',
                'This is the only embedding model configured. Until a new model is added, workspaces will not be able to create built-in knowledge bases or publish new versions.',
              )}
            />
          ) : null}

          {needsRiskAck ? (
            <Checkbox
              checked={ackRisk}
              onChange={e => setAckRisk(Boolean(e.target.checked))}
            >
              <span className="text-[13px]">
                {totalRefs > 0
                  ? tr(
                      '我已知晓该操作会导致上述知识库或线上版本的语义检索不可用',
                      'I understand this will break semantic retrieval for the knowledge bases and versions above',
                    )
                  : tr(
                      '我已知晓：删除唯一默认模型后，重新配置前无法新建或发布内置知识库',
                      'I understand built-in knowledge bases cannot be created or published until a new default model is configured',
                    )}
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
      title={tr(
        `确认变更向量匹配参数「${profileName}」？`,
        `Confirm Incompatible Parameter Changes to "${profileName}"?`,
      )}
      onCancel={onCancel}
      confirmLoading={saving}
      okText={tr('已知晓风险，继续保存', 'Save Anyway')}
      cancelText={tr('取消', 'Cancel')}
      okButtonProps={{ color: 'red', disabled: !ackRisk }}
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
                {tr(
                  `该向量模型正被 ${summary?.knowledge_count || 0} 个知识库草稿、${summary?.active_release_count || 0} 个线上生效版本使用。`,
                  `This embedding model is currently used by ${summary?.knowledge_count || 0} knowledge drafts and ${summary?.active_release_count || 0} live versions.`,
                )}
              </div>
              <div>
                {tr(
                  '修改接口格式、模型标识、服务地址或维度会导致新生成的查询向量与已入库文档不再匹配：线上已发布版本的检索准确度会明显下降，若维度不一致更会导致检索直接报错。',
                  'Changing the API format, model ID, endpoint, or dimension makes new query vectors incompatible with already-indexed documents: live versions will suffer degraded recall or fail outright if dimensions mismatch.',
                )}
              </div>
              <div>
                <strong>{tr('推荐做法：', 'Recommended approach: ')}</strong>
                {tr(
                  '点击取消，改为「新增向量模型」并设为全局默认，再对业务知识库发布新版本完成平滑切换。',
                  'Cancel here, add a new Embedding model and set it as the global default, then publish new knowledge versions to migrate smoothly without downtime.',
                )}
              </div>
            </div>
          }
        />
        <Checkbox
          checked={ackRisk}
          onChange={e => setAckRisk(Boolean(e.target.checked))}
        >
          <span className="text-[13px]">
            {tr(
              '我已知晓该变更会影响线上版本的检索兼容性，仍要继续保存',
              'I understand this change may break live version retrieval compatibility and want to proceed',
            )}
          </span>
        </Checkbox>
      </div>
    </Modal>
  );
};

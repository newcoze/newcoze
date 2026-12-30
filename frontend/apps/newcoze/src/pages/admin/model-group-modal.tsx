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

import { useMemo, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { Button, Input, Modal, Select, Tag } from '@coze-arch/coze-design';

import type { EditingGroupState, ModelRecord } from './model-types';

interface ModelGroupModalProps {
  editing: EditingGroupState | null;
  saving: boolean;
  modelRows: ModelRecord[];
  modelById: Map<string, ModelRecord>;
  onChange: (
    updater: (prev: EditingGroupState | null) => EditingGroupState | null,
  ) => void;
  onCancel: () => void;
  onSave: () => void;
}

const OrderedModelList = ({
  modelIds,
  modelById,
  onMove,
  onRemove,
}: {
  modelIds: string[];
  modelById: Map<string, ModelRecord>;
  onMove: (index: number, delta: -1 | 1) => void;
  onRemove: (id: string) => void;
}) => {
  if (modelIds.length === 0) {
    return (
      <div className="rounded-[8px] border border-dashed coz-stroke-primary py-[20px] text-center text-[13px] coz-fg-dim">
        {tr(
          '请从上方下拉框选择至少一个底层模型加入分组',
          'Select at least one underlying model from the dropdown above',
        )}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-[6px]">
      {modelIds.map((mid, idx) => {
        const m = modelById.get(mid);
        return (
          <div
            key={mid}
            className="flex items-center justify-between gap-[10px] rounded-[8px] border border-solid coz-stroke-primary px-[12px] py-[8px]"
          >
            <div className="flex items-center gap-[8px] min-w-0">
              <Tag
                color={idx === 0 ? 'blue' : 'grey'}
                size="small"
                className="shrink-0"
              >
                {idx === 0
                  ? tr('主', 'Primary')
                  : tr(`备${idx}`, `Backup ${idx}`)}
              </Tag>
              <div className="flex flex-col min-w-0">
                <span className="text-[13px] font-medium coz-fg-plus truncate">
                  {m ? m.name : tr(`模型 #${mid}`, `Model #${mid}`)}
                </span>
                {m ? (
                  <span className="text-[12px] coz-fg-secondary truncate">
                    {m.display_name || `Class ${m.model_class}`}
                    {m.connection?.base_conn_info?.model
                      ? ` · ${m.connection.base_conn_info.model}`
                      : ''}
                  </span>
                ) : null}
              </div>
            </div>
            <div className="flex items-center gap-[4px] shrink-0">
              <Button
                color="secondary"
                size="small"
                theme="borderless"
                disabled={idx === 0}
                onClick={() => onMove(idx, -1)}
              >
                {tr('上移', 'Up')}
              </Button>
              <Button
                color="secondary"
                size="small"
                theme="borderless"
                disabled={idx === modelIds.length - 1}
                onClick={() => onMove(idx, 1)}
              >
                {tr('下移', 'Down')}
              </Button>
              <Button
                color="redhglt"
                size="small"
                onClick={() => onRemove(mid)}
              >
                {tr('移除', 'Remove')}
              </Button>
            </div>
          </div>
        );
      })}
    </div>
  );
};

export const ModelGroupModal = ({
  editing,
  saving,
  modelRows,
  modelById,
  onChange,
  onCancel,
  onSave,
}: ModelGroupModalProps) => {
  const [pendingAddModelId, setPendingAddModelId] = useState<
    string | undefined
  >(undefined);

  const availableModels = useMemo(() => {
    const selected = new Set(editing?.model_ids || []);
    return modelRows
      .filter(m => !selected.has(m.id))
      .map(m => {
        const providerPart = m.display_name ? ` (${m.display_name})` : '';
        const modelIdPart = m.connection?.base_conn_info?.model
          ? ` · ${m.connection.base_conn_info.model}`
          : '';
        return { value: m.id, label: `${m.name}${providerPart}${modelIdPart}` };
      });
  }, [modelRows, editing?.model_ids]);

  const moveModel = (index: number, delta: -1 | 1) => {
    onChange(prev => {
      if (!prev) {
        return prev;
      }
      const nextIndex = index + delta;
      if (nextIndex < 0 || nextIndex >= prev.model_ids.length) {
        return prev;
      }
      const ids = [...prev.model_ids];
      const [item] = ids.splice(index, 1);
      ids.splice(nextIndex, 0, item);
      return { ...prev, model_ids: ids };
    });
  };

  const removeModel = (id: string) => {
    onChange(prev =>
      prev
        ? { ...prev, model_ids: prev.model_ids.filter(mid => mid !== id) }
        : prev,
    );
  };

  return (
    <Modal
      title={
        editing?.id
          ? tr('编辑模型分组', 'Edit Model Group')
          : tr('新增模型分组', 'New Model Group')
      }
      visible={Boolean(editing)}
      confirmLoading={saving}
      onCancel={() => {
        setPendingAddModelId(undefined);
        onCancel();
      }}
      onOk={onSave}
      okText={tr('保存', 'Save')}
      cancelText={tr('取消', 'Cancel')}
      width={560}
      okButtonColor="brand"
    >
      {editing ? (
        <div className="flex flex-col gap-[14px]">
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('分组名称 *', 'Group Name *')}
            </div>
            <Input
              value={editing.name}
              onChange={v => onChange(p => (p ? { ...p, name: v } : p))}
              placeholder={tr(
                '例如：主力通用对话组、长文本抽取组、代码推理组',
                'e.g. Primary General Chat, Long-Context Extraction, Reasoning',
              )}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr('场景与容灾说明', 'Scenario & Failover Notes')}
            </div>
            <Input
              value={editing.description}
              onChange={v => onChange(p => (p ? { ...p, description: v } : p))}
              placeholder={tr(
                '可选，说明适用的业务场景与主备组合策略，方便编排成员选用',
                'Optional: describe target scenarios and primary/backup pairing for flow builders',
              )}
            />
          </div>
          <div>
            <div className="text-[13px] font-medium leading-[20px] coz-fg-primary mb-[6px]">
              {tr(
                '添加底层模型（按先后顺序依次主备容灾）*',
                'Add Underlying Models (Ordered by Failover Priority) *',
              )}
            </div>
            <Select
              value={pendingAddModelId}
              placeholder={
                availableModels.length > 0
                  ? tr(
                      '选择要加入分组的底层模型',
                      'Select an underlying model to add',
                    )
                  : tr(
                      '所有已接入模型均已加入当前分组',
                      'All configured models are already in this group',
                    )
              }
              disabled={availableModels.length === 0}
              optionList={availableModels}
              className="w-full"
              onChange={v => {
                const id = String(v || '');
                if (!id) {
                  return;
                }
                onChange(p =>
                  p && !p.model_ids.includes(id)
                    ? { ...p, model_ids: [...p.model_ids, id] }
                    : p,
                );
                setPendingAddModelId(undefined);
              }}
            />
          </div>
          <div className="flex flex-col gap-[8px]">
            <div className="text-[12px] coz-fg-secondary">
              {tr(
                '线上调用顺序：优先请求第 1 个「主」模型；当上游限流、超时或异常时，自动按顺序切换至备用模型继续响应，保障 SDK 调用稳定性。',
                'Live routing order: requests hit the Primary model first and automatically fail over to Backup models in order on rate limits, timeouts, or upstream errors—keeping SDK responses reliable.',
              )}
            </div>
            <OrderedModelList
              modelIds={editing.model_ids}
              modelById={modelById}
              onMove={moveModel}
              onRemove={removeModel}
            />
          </div>
        </div>
      ) : null}
    </Modal>
  );
};

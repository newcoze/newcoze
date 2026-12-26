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
        请从上方下拉框添加至少一个底层模型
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
                {idx === 0 ? '主' : `备${idx}`}
              </Tag>
              <div className="flex flex-col min-w-0">
                <span className="text-[13px] font-medium coz-fg-plus truncate">
                  {m ? m.name : `模型 #${mid}`}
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
                size="small"
                theme="borderless"
                disabled={idx === 0}
                onClick={() => onMove(idx, -1)}
              >
                上移
              </Button>
              <Button
                size="small"
                theme="borderless"
                disabled={idx === modelIds.length - 1}
                onClick={() => onMove(idx, 1)}
              >
                下移
              </Button>
              <Button
                size="small"
                theme="borderless"
                type="danger"
                onClick={() => onRemove(mid)}
              >
                移除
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
      title={editing?.id ? '编辑模型分组' : '新增模型分组'}
      visible={Boolean(editing)}
      confirmLoading={saving}
      onCancel={() => {
        setPendingAddModelId(undefined);
        onCancel();
      }}
      onOk={onSave}
      okText="保存"
      width={620}
    >
      {editing ? (
        <div className="flex flex-col gap-[14px]">
          <div>
            <div className="text-[13px] mb-[4px]">分组名称 *</div>
            <Input
              value={editing.name}
              onChange={v => onChange(p => (p ? { ...p, name: v } : p))}
              placeholder="例如：通用对话模型、代码生成模型"
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">分组说明</div>
            <Input
              value={editing.description}
              onChange={v => onChange(p => (p ? { ...p, description: v } : p))}
              placeholder="可选，描述该分组的业务用途或灾备策略"
            />
          </div>
          <div>
            <div className="text-[13px] mb-[4px]">
              添加底层模型（按先后顺序依次灾备）*
            </div>
            <Select
              value={pendingAddModelId}
              placeholder={
                availableModels.length > 0
                  ? '选择要加入分组的底层模型'
                  : '所有已配置模型均已加入当前分组'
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
              调用顺序：优先调用第 1
              个模型，调用失败时按顺序自动切换至后续模型接力。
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

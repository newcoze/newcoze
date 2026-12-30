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

import { useCallback, useEffect, useMemo, useState } from 'react';

import { isEnLocale, tr } from '@newcoze-arch/i18n';
import { Banner, Button, Modal, Toast } from '@coze-arch/coze-design';

import {
  MODEL_CLASS_GEMINI,
  MODEL_CLASS_OPENAI,
  type EditingGroupState,
  type EditingModelState,
  type ModelGroupRecord,
  type ModelRecord,
  type ProviderModelGroupResp,
  type RawProviderModel,
} from './model-types';
import { ModelGroupsTable, UnderlyingModelsTable } from './model-tables';
import { ModelGroupModal } from './model-group-modal';
import { ModelEditModal } from './model-edit-modal';
import { adminFetch } from './api';
import { AdminPageShell } from './admin-form-ui';
import { isValidHttpUrl } from './validators';

const toModelRecord = (
  m: RawProviderModel,
  providerClass: number,
  providerName: string,
): ModelRecord => ({
  id: String(m.id),
  model_class: m.model_class ?? providerClass,
  name: m.display_info?.name || m.name || m.model_name || String(m.id),
  display_name: providerName,
  max_tokens: m.max_tokens,
  enable_base64_url: m.enable_base64_url,
  skip_tls_verify: m.skip_tls_verify,
  connection: m.connection,
});

const flattenProviderModels = (
  groups: ProviderModelGroupResp[],
): ModelRecord[] => {
  const en = isEnLocale();
  const list: ModelRecord[] = [];
  for (const g of groups) {
    const providerClass = g.provider?.model_class ?? 1;
    const providerName =
      (en
        ? g.provider?.name?.en_us || g.provider?.name?.zh_cn
        : g.provider?.name?.zh_cn || g.provider?.name?.en_us) || '';
    for (const m of g.model_list || []) {
      list.push(toModelRecord(m, providerClass, providerName));
    }
  }
  return list;
};

const buildConnectionPayload = (editing: EditingModelState) => ({
  base_conn_info: {
    base_url: editing.base_url.trim(),
    model: editing.model.trim(),
    thinking_type: editing.thinking_type,
    ...(editing.api_key ? { api_key: editing.api_key } : {}),
  },
  ...(editing.model_class === MODEL_CLASS_OPENAI && editing.by_azure
    ? {
        openai: {
          by_azure: true,
          api_version: editing.api_version.trim(),
        },
      }
    : {}),
  ...(editing.model_class === MODEL_CLASS_GEMINI
    ? {
        gemini: {
          backend: editing.gemini_backend,
          project: editing.gemini_project.trim(),
          location: editing.gemini_location.trim(),
        },
      }
    : {}),
});

const saveModelRequest = async (editing: EditingModelState) => {
  const payload = {
    model_class: editing.model_class,
    model_name: editing.model_name.trim(),
    connection: buildConnectionPayload(editing),
    max_tokens: editing.max_tokens,
    enable_base64_url: editing.enable_base64_url,
    skip_tls_verify: editing.skip_tls_verify,
  };
  if (editing.id) {
    await adminFetch(`/api/admin/config/model/${editing.id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    });
    Toast.success(tr('模型配置已更新', 'Model configuration updated'));
    return;
  }
  await adminFetch('/api/admin/config/model/create', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  Toast.success(
    tr(
      '模型已创建并通过连通性测试',
      'Model created and passed connectivity check',
    ),
  );
};

const saveGroupRequest = async (editing: EditingGroupState) => {
  const payload = {
    name: editing.name.trim(),
    description: editing.description.trim(),
    model_ids: editing.model_ids,
  };
  if (editing.id) {
    await adminFetch(`/api/admin/config/model_group/${editing.id}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    });
    Toast.success(tr('模型分组已更新', 'Model group updated'));
    return;
  }
  await adminFetch('/api/admin/config/model_group/create', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  Toast.success(tr('模型分组已创建', 'Model group created'));
};

const useAdminModelsData = () => {
  const [providerGroups, setProviderGroups] = useState<
    ProviderModelGroupResp[]
  >([]);
  const [modelGroups, setModelGroups] = useState<ModelGroupRecord[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);
  const [loadingGroups, setLoadingGroups] = useState(false);

  const loadModels = useCallback(async () => {
    setLoadingModels(true);
    try {
      const data = await adminFetch<{
        provider_model_list?: ProviderModelGroupResp[];
      }>('/api/admin/config/model/list');
      setProviderGroups(data.provider_model_list || []);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoadingModels(false);
    }
  }, []);

  const loadGroups = useCallback(async () => {
    setLoadingGroups(true);
    try {
      const data = await adminFetch<{ groups?: ModelGroupRecord[] }>(
        '/api/admin/config/model_group/list',
      );
      setModelGroups(
        (data.groups || []).map(g => ({
          ...g,
          id: String(g.id),
          model_ids: (g.model_ids || []).map(id => String(id)),
          models: (g.models || []).map(m => ({ ...m, id: String(m.id) })),
        })),
      );
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoadingGroups(false);
    }
  }, []);

  const loadAll = useCallback(async () => {
    await Promise.all([loadModels(), loadGroups()]);
  }, [loadModels, loadGroups]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const modelRows = useMemo(
    () => flattenProviderModels(providerGroups),
    [providerGroups],
  );
  const modelById = useMemo(
    () => new Map(modelRows.map(m => [m.id, m])),
    [modelRows],
  );
  const groupsByModelId = useMemo(() => {
    const map = new Map<string, string[]>();
    for (const g of modelGroups) {
      for (const mid of g.model_ids || []) {
        const list = map.get(mid) || [];
        list.push(g.name);
        map.set(mid, list);
      }
    }
    return map;
  }, [modelGroups]);

  return {
    modelRows,
    modelById,
    modelGroups,
    groupsByModelId,
    loadingModels,
    loadingGroups,
    loadGroups,
    loadAll,
  };
};

const confirmDelete = (opts: {
  title: string;
  content: string;
  url: string;
  id: string;
  reload: () => void;
}) => {
  Modal.confirm({
    title: opts.title,
    content: opts.content,
    okText: tr('删除', 'Delete'),
    cancelText: tr('取消', 'Cancel'),
    okButtonProps: { color: 'red' },
    onOk: async () => {
      try {
        await adminFetch(opts.url, {
          method: 'POST',
          body: JSON.stringify({ id: opts.id }),
        });
        Toast.success(tr('已删除', 'Deleted'));
        opts.reload();
      } catch (e) {
        Toast.error((e as Error).message);
      }
    },
  });
};

const useAdminModelsEditors = (loadGroups: () => void, loadAll: () => void) => {
  const [editingModel, setEditingModel] = useState<EditingModelState | null>(
    null,
  );
  const [savingModel, setSavingModel] = useState(false);
  const [editingGroup, setEditingGroup] = useState<EditingGroupState | null>(
    null,
  );
  const [savingGroup, setSavingGroup] = useState(false);

  const handleSaveModel = async () => {
    if (!editingModel) {
      return;
    }
    if (!editingModel.model_name.trim()) {
      Toast.warning(tr('请填写模型显示名称', 'Please enter a display name'));
      return;
    }
    if (!editingModel.model.trim()) {
      Toast.warning(
        tr('请填写模型标识 (Model ID)', 'Please enter the model identifier'),
      );
      return;
    }
    if (
      editingModel.base_url.trim() &&
      !isValidHttpUrl(editingModel.base_url)
    ) {
      Toast.warning(
        tr(
          '接口地址 (Base URL) 格式不正确，需以 http:// 或 https:// 开头',
          'Base URL must be a valid http:// or https:// URL',
        ),
      );
      return;
    }
    if (
      editingModel.model_class === MODEL_CLASS_OPENAI &&
      editingModel.by_azure
    ) {
      if (!editingModel.base_url.trim()) {
        Toast.warning(
          tr(
            'Azure OpenAI 模式必须填写接口地址 (Base URL)',
            'Base URL is required for Azure OpenAI',
          ),
        );
        return;
      }
      if (!editingModel.api_version.trim()) {
        Toast.warning(
          tr(
            'Azure OpenAI 模式必须填写 API Version',
            'API Version is required for Azure OpenAI',
          ),
        );
        return;
      }
    }
    if (
      editingModel.model_class === MODEL_CLASS_GEMINI &&
      editingModel.gemini_backend === 2 &&
      (!editingModel.gemini_project.trim() ||
        !editingModel.gemini_location.trim())
    ) {
      Toast.warning(
        tr(
          'Vertex AI 模式必须填写 Project 与 Location',
          'Project and Location are required for Vertex AI',
        ),
      );
      return;
    }
    setSavingModel(true);
    try {
      await saveModelRequest(editingModel);
      setEditingModel(null);
      loadAll();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSavingModel(false);
    }
  };

  const handleSaveGroup = async () => {
    if (!editingGroup) {
      return;
    }
    if (!editingGroup.name.trim()) {
      Toast.warning(tr('请填写分组名称', 'Please enter a group name'));
      return;
    }
    if (editingGroup.name.trim().length > 128) {
      Toast.warning(
        tr(
          '分组名称不能超过 128 个字符',
          'Group name cannot exceed 128 characters',
        ),
      );
      return;
    }
    if (editingGroup.model_ids.length === 0) {
      Toast.warning(
        tr(
          '请至少添加一个底层模型',
          'Please add at least one underlying model',
        ),
      );
      return;
    }
    setSavingGroup(true);
    try {
      await saveGroupRequest(editingGroup);
      setEditingGroup(null);
      loadGroups();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setSavingGroup(false);
    }
  };

  return {
    editingModel,
    setEditingModel,
    savingModel,
    editingGroup,
    setEditingGroup,
    savingGroup,
    handleSaveModel,
    handleSaveGroup,
  };
};

const DEFAULT_NEW_MODEL: EditingModelState = {
  model_class: MODEL_CLASS_OPENAI,
  model_name: '',
  base_url: '',
  model: '',
  api_key: '',
  thinking_type: 0,
  by_azure: false,
  api_version: '',
  gemini_backend: 1,
  gemini_project: '',
  gemini_location: '',
  max_tokens: 4096,
  enable_base64_url: false,
  skip_tls_verify: false,
};

const toEditingModel = (r: ModelRecord): EditingModelState => ({
  id: r.id,
  model_class: r.model_class,
  model_name: r.name,
  base_url: r.connection?.base_conn_info?.base_url || '',
  model: r.connection?.base_conn_info?.model || '',
  api_key: '',
  thinking_type: r.connection?.base_conn_info?.thinking_type || 0,
  by_azure: Boolean(r.connection?.openai?.by_azure),
  api_version: r.connection?.openai?.api_version || '',
  gemini_backend: r.connection?.gemini?.backend || 1,
  gemini_project: r.connection?.gemini?.project || '',
  gemini_location: r.connection?.gemini?.location || '',
  max_tokens: r.max_tokens || 0,
  enable_base64_url: Boolean(r.enable_base64_url),
  skip_tls_verify: Boolean(r.skip_tls_verify),
});

export const AdminModelsPage = () => {
  const [activeTab, setActiveTab] = useState<'groups' | 'models'>('groups');
  const {
    modelRows,
    modelById,
    modelGroups,
    groupsByModelId,
    loadingModels,
    loadingGroups,
    loadGroups,
    loadAll,
  } = useAdminModelsData();
  const editors = useAdminModelsEditors(loadGroups, loadAll);

  const openPrimaryAction = () => {
    if (activeTab === 'groups') {
      if (modelRows.length === 0) {
        Toast.warning(
          tr(
            '请先在「底层模型」中添加至少一个具体模型',
            'Please add at least one model under "Underlying Models" first',
          ),
        );
        setActiveTab('models');
        return;
      }
      editors.setEditingGroup({ name: '', description: '', model_ids: [] });
      return;
    }
    editors.setEditingModel({ ...DEFAULT_NEW_MODEL });
  };

  return (
    <AdminPageShell
      title={tr('模型', 'Models')}
      description={tr(
        '统一接入大语言模型并编排「模型分组」。工作流与智能体节点绑定模型分组而非单个模型：线上 SDK 调用遇到主模型限流或故障时会自动无缝切换至备用模型，管理员调整底层模型也无需逐个重发业务流程。',
        'Connect underlying LLMs and organize them into Model Groups. Workflow and Agent nodes bind to Model Groups rather than a single model: live SDK traffic automatically fails over to backup models on rate limits or outages, and admins can swap models centrally without republishing individual flows.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          onClick={openPrimaryAction}
        >
          {activeTab === 'groups'
            ? tr('新增模型分组', 'New Model Group')
            : tr('新增底层模型', 'New Model')}
        </Button>
      }
    >
      <div className="flex items-center gap-[8px]">
        <Button
          color={activeTab === 'groups' ? 'hgltplus' : 'primary'}
          theme={activeTab === 'groups' ? 'solid' : 'light'}
          className={activeTab === 'groups' ? 'nc-btn-primary' : ''}
          onClick={() => setActiveTab('groups')}
        >
          {tr(
            `模型分组 (${modelGroups.length})`,
            `Model Groups (${modelGroups.length})`,
          )}
        </Button>
        <Button
          color={activeTab === 'models' ? 'hgltplus' : 'primary'}
          theme={activeTab === 'models' ? 'solid' : 'light'}
          className={activeTab === 'models' ? 'nc-btn-primary' : ''}
          onClick={() => setActiveTab('models')}
        >
          {tr(
            `底层模型 (${modelRows.length})`,
            `Underlying Models (${modelRows.length})`,
          )}
        </Button>
      </div>

      {activeTab === 'groups' ? (
        <>
          {!loadingModels && !loadingGroups && modelGroups.length === 0 ? (
            <Banner
              type="info"
              fullMode={false}
              closeIcon={null}
              description={
                modelRows.length === 0
                  ? tr(
                      '尚未接入底层模型。请先切换到「底层模型」添加至少一个模型服务，再创建模型分组供工作流与智能体节点选用。',
                      'No underlying models connected yet. Switch to "Underlying Models" to add at least one LLM service, then create a Model Group for workflow and Agent nodes.',
                    )
                  : tr(
                      '尚未创建模型分组。工作流与智能体节点统一绑定模型分组，请点击右上角「新增模型分组」组合底层模型并设置主备容灾顺序。',
                      'No Model Groups created yet. Workflow and Agent nodes bind to Model Groups—click "New Model Group" in the top right to bundle models and set their primary/backup failover order.',
                    )
              }
            />
          ) : null}
          <ModelGroupsTable
            loading={loadingGroups}
            groups={modelGroups}
            onEdit={g =>
              editors.setEditingGroup({
                id: g.id,
                name: g.name,
                description: g.description || '',
                model_ids: [...(g.model_ids || [])],
              })
            }
            onDelete={g =>
              confirmDelete({
                title: tr(
                  `删除模型分组「${g.name}」？`,
                  `Delete model group "${g.name}"?`,
                ),
                content: tr(
                  '删除后，已绑定该分组的工作流与智能体节点需要重新选择其他模型分组才能正常调用。',
                  'Workflow and Agent nodes bound to this group will need to select another Model Group before running.',
                ),
                url: '/api/admin/config/model_group/delete',
                id: g.id,
                reload: loadGroups,
              })
            }
          />
        </>
      ) : (
        <UnderlyingModelsTable
          loading={loadingModels}
          rows={modelRows}
          groupsByModelId={groupsByModelId}
          onEdit={r => editors.setEditingModel(toEditingModel(r))}
          onDelete={r =>
            confirmDelete({
              title: tr(
                `删除底层模型「${r.name}」？`,
                `Delete underlying model "${r.name}"?`,
              ),
              content: tr(
                '如果该模型仍被某个模型分组包含，请先从对应分组中移除，以免影响线上主备调用。',
                'If this model is still included in any Model Group, remove it from those groups first to avoid disrupting live failover routing.',
              ),
              url: '/api/admin/config/model/delete',
              id: r.id,
              reload: loadAll,
            })
          }
        />
      )}

      <ModelGroupModal
        editing={editors.editingGroup}
        saving={editors.savingGroup}
        modelRows={modelRows}
        modelById={modelById}
        onChange={editors.setEditingGroup}
        onCancel={() => editors.setEditingGroup(null)}
        onSave={editors.handleSaveGroup}
      />

      <ModelEditModal
        editing={editors.editingModel}
        saving={editors.savingModel}
        onChange={editors.setEditingModel}
        onCancel={() => editors.setEditingModel(null)}
        onSave={editors.handleSaveModel}
      />
    </AdminPageShell>
  );
};

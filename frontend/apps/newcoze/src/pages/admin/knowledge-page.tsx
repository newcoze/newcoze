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

import { useCallback, useEffect, useState } from 'react';

import { tr } from '@newcoze-arch/i18n';
import { Banner, Button, Toast } from '@coze-arch/coze-design';

import { RerankConfigSection } from './rerank-section';
import {
  buildConfigFromEditing,
  createDefaultNewEmbeddingState,
  getProfileDisplayName,
  getTotalRefCount,
  isBreakingVectorSpaceEdit,
  toEditingEmbeddingState,
  type EditingEmbeddingState,
} from './embedding-types';
import { EmbeddingProfilesTable } from './embedding-table';
import { EmbeddingReferencesDrawer } from './embedding-references-drawer';
import { EmbeddingEditModal } from './embedding-edit-modal';
import {
  EmbeddingBreakingEditConfirmModal,
  EmbeddingDeleteModal,
} from './embedding-confirm-modals';
import {
  AdminApiError,
  adminFetch,
  type EmbeddingProfileRecord,
  type EmbeddingProfileRefSummary,
} from './api';
import { AdminPageShell } from './admin-form-ui';
import { validateEmbeddingForm } from './validators';

const HTTP_STATUS_CONFLICT = 409;

const extractConflictSummary = (
  err: unknown,
  fallback?: EmbeddingProfileRecord,
): EmbeddingProfileRefSummary | null => {
  if (err instanceof AdminApiError && err.status === HTTP_STATUS_CONFLICT) {
    const raw = err.payload.summary as EmbeddingProfileRefSummary | undefined;
    if (raw) {
      return raw;
    }
  }
  if (!fallback) {
    return null;
  }
  return {
    knowledge_count: fallback.knowledge_count || 0,
    active_release_count: fallback.active_release_count || 0,
    building_release_count: fallback.building_release_count || 0,
    revoked_release_count: fallback.revoked_release_count || 0,
  };
};

const saveProfileRequest = async (
  editing: EditingEmbeddingState,
  force: boolean,
) => {
  const config = buildConfigFromEditing(editing);
  const body = {
    name: editing.name.trim(),
    provider: editing.provider,
    model: editing.model.trim(),
    dim: editing.dim || 0,
    config,
    ...(editing.api_key.trim() ? { api_key: editing.api_key.trim() } : {}),
    is_default: editing.is_default,
  };
  if (editing.profile_id) {
    await adminFetch(
      `/api/admin/config/embedding_profiles/${editing.profile_id}`,
      {
        method: 'PUT',
        body: JSON.stringify({ ...body, force }),
      },
    );
    Toast.success(tr('向量模型配置已更新', 'Embedding model updated'));
    return;
  }
  await adminFetch('/api/admin/config/embedding_profiles', {
    method: 'POST',
    body: JSON.stringify(body),
  });
  Toast.success(
    tr(
      '向量模型已创建并通过连通性校验',
      'Embedding model created and verified',
    ),
  );
};

const useEmbeddingProfilesManager = () => {
  const [profiles, setProfiles] = useState<EmbeddingProfileRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<EditingEmbeddingState | null>(null);
  const [saving, setSaving] = useState(false);
  const [breakingSummary, setBreakingSummary] =
    useState<EmbeddingProfileRefSummary | null>(null);
  const [deleteTarget, setDeleteTarget] =
    useState<EmbeddingProfileRecord | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [refTarget, setRefTarget] = useState<EmbeddingProfileRecord | null>(
    null,
  );

  const loadProfiles = useCallback(async () => {
    setLoading(true);
    try {
      const resp = await adminFetch<{ profiles?: EmbeddingProfileRecord[] }>(
        '/api/admin/config/embedding_profiles',
      );
      setProfiles(resp?.profiles || []);
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadProfiles();
  }, [loadProfiles]);

  const submitSave = async (force: boolean) => {
    if (!editing) {
      return;
    }
    const validationErr = validateEmbeddingForm(editing);
    if (validationErr) {
      Toast.warning(validationErr);
      return;
    }
    setSaving(true);
    try {
      await saveProfileRequest(editing, force);
      setBreakingSummary(null);
      setEditing(null);
      await loadProfiles();
    } catch (e) {
      if (
        e instanceof AdminApiError &&
        e.status === HTTP_STATUS_CONFLICT &&
        !force
      ) {
        setBreakingSummary(extractConflictSummary(e, editing.original));
        return;
      }
      Toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const handleSaveClick = () => {
    if (!editing) {
      return;
    }
    if (
      editing.profile_id &&
      getTotalRefCount(editing.original) > 0 &&
      isBreakingVectorSpaceEdit(editing)
    ) {
      setBreakingSummary(extractConflictSummary(null, editing.original));
      return;
    }
    submitSave(false);
  };

  const handleSetDefault = async (p: EmbeddingProfileRecord) => {
    try {
      await adminFetch(
        `/api/admin/config/embedding_profiles/${p.profile_id}/set_default`,
        { method: 'POST', body: '{}' },
      );
      Toast.success(
        tr(
          `已将「${getProfileDisplayName(p)}」设为全局默认`,
          `"${getProfileDisplayName(p)}" is now the global default`,
        ),
      );
      await loadProfiles();
    } catch (e) {
      Toast.error((e as Error).message);
    }
  };

  const handleConfirmDelete = async (opts: {
    force: boolean;
    nextDefaultId?: string;
  }) => {
    if (!deleteTarget) {
      return;
    }
    setDeleting(true);
    try {
      await adminFetch(
        `/api/admin/config/embedding_profiles/${deleteTarget.profile_id}`,
        {
          method: 'DELETE',
          body: JSON.stringify({
            force: opts.force,
            ...(opts.nextDefaultId
              ? { next_default_id: opts.nextDefaultId }
              : {}),
          }),
        },
      );
      Toast.success(tr('向量模型已删除', 'Embedding model deleted'));
      setDeleteTarget(null);
      await loadProfiles();
    } catch (e) {
      Toast.error((e as Error).message);
    } finally {
      setDeleting(false);
    }
  };

  return {
    profiles,
    loading,
    editing,
    setEditing,
    saving,
    breakingSummary,
    setBreakingSummary,
    deleteTarget,
    setDeleteTarget,
    deleting,
    refTarget,
    setRefTarget,
    submitSave,
    handleSaveClick,
    handleSetDefault,
    handleConfirmDelete,
  };
};

export const AdminKnowledgePage = () => {
  const mgr = useEmbeddingProfilesManager();

  return (
    <AdminPageShell
      title={tr('知识库检索', 'Knowledge & Retrieval')}
      description={tr(
        '统一配置支撑知识库语义检索的向量模型（Embedding）与提升召回准确度的精排模型（Rerank）。切换全局默认向量模型仅作用于新建知识库与后续新发布的版本，不会中断线上 SDK 与工作流正在调用的已发布版本。',
        'Configure global Embedding models for semantic indexing and Rerank models for precision re-ordering. Switching the default Embedding model applies only to new knowledge bases and future published versions—never disrupting live versions serving SDK and workflow traffic.',
      )}
      extra={
        <Button
          color="hgltplus"
          className="nc-btn-primary"
          onClick={() =>
            mgr.setEditing(
              createDefaultNewEmbeddingState(mgr.profiles.length === 0),
            )
          }
        >
          {tr('新增向量模型', 'New Embedding Model')}
        </Button>
      }
    >
      {!mgr.loading && mgr.profiles.length === 0 ? (
        <Banner
          type="warning"
          fullMode={false}
          closeIcon={null}
          description={tr(
            '平台尚未配置向量模型，各工作空间暂无法新建内置知识库或发布知识库版本。请先点击右上角「新增向量模型」完成接入。',
            'No Embedding model is configured yet—workspaces cannot create built-in knowledge bases or publish versions until you add one via "New Embedding Model".',
          )}
        />
      ) : null}

      <EmbeddingProfilesTable
        loading={mgr.loading}
        profiles={mgr.profiles}
        onSetDefault={mgr.handleSetDefault}
        onEdit={p => mgr.setEditing(toEditingEmbeddingState(p))}
        onDelete={p => mgr.setDeleteTarget(p)}
        onViewReferences={p => mgr.setRefTarget(p)}
      />

      <RerankConfigSection />

      <EmbeddingEditModal
        editing={mgr.editing}
        saving={mgr.saving}
        isFirstProfile={mgr.profiles.length === 0}
        onChange={mgr.setEditing}
        onCancel={() => {
          mgr.setBreakingSummary(null);
          mgr.setEditing(null);
        }}
        onSave={mgr.handleSaveClick}
      />

      <EmbeddingBreakingEditConfirmModal
        visible={Boolean(mgr.breakingSummary && mgr.editing)}
        profileName={
          mgr.editing?.original
            ? getProfileDisplayName(mgr.editing.original)
            : ''
        }
        summary={mgr.breakingSummary}
        saving={mgr.saving}
        onCancel={() => mgr.setBreakingSummary(null)}
        onConfirm={() => mgr.submitSave(true)}
      />

      <EmbeddingDeleteModal
        target={mgr.deleteTarget}
        allProfiles={mgr.profiles}
        deleting={mgr.deleting}
        onViewReferences={p => mgr.setRefTarget(p)}
        onCancel={() => mgr.setDeleteTarget(null)}
        onConfirm={mgr.handleConfirmDelete}
      />

      <EmbeddingReferencesDrawer
        profile={mgr.refTarget}
        onClose={() => mgr.setRefTarget(null)}
      />
    </AdminPageShell>
  );
};

#!/usr/bin/env python3
#
# Copyright 2026 newcoze Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#

# -*- coding: utf-8 -*-
"""Deterministic frontend cleanup for knowledge unified architecture (text-only).

Run AFTER `node scripts/gen-knowledge-ts.mjs` from repository root:
    python3 scripts/cleanup-knowledge-fe.py [--root <path/to/frontend>]

Python 3.9+ stdlib only. Idempotent. Never touches Database (memory) API wrappers.
"""
from __future__ import annotations

import argparse
import json
import posixpath
import re
import shutil
from pathlib import Path

# Symbols exported by the OLD knowledge TS client root that are absent after regenerating
# from the 7-file IDL set (common, knowledge, document, slice, review, release, base).
REMOVED_TS_SYMBOLS = frozenset({
    'ActionKey', 'AppendType', 'AttributeValue', 'AttributeValueType', 'AuditStatus', 'AuthFrequencyInfo',
    'BatchCreateVolcanoDatasetRequest', 'BatchCreateVolcanoDatasetResponse', 'BatchSubmitWebUrlRequest',
    'BatchSubmitWebUrlResponse', 'BatchUpdateDocumentRequest', 'BatchUpdateDocumentResponse', 'CaptionType',
    'ColumnType', 'ConnectionStatus', 'ConnectorID', 'ContentSchema', 'CopyDatasetList', 'CopyStatus',
    'CopyTaskStatus', 'CrawlContent', 'CreateDatasetOpenApiData', 'CreateDatasetOpenApiRequest',
    'CreateDatasetOpenApiResponse', 'CreateDocumentV2OpenAPIRequest', 'DataSetStatus', 'DatasetType',
    'DeleteDatasetOpenApiRequest', 'DeleteDatasetOpenApiResponse', 'DisplayResourceInfo', 'DocSourceType',
    'DocTableSheet', 'DocumentBrief', 'DocumentType', 'EntityType', 'EventType', 'ExtractPhotoCaptionRequest',
    'ExtractPhotoCaptionResponse', 'FetchWebUrlRequest', 'FetchWebUrlResponse', 'FileNode', 'FileNodeType',
    'FilterStrategy', 'FormatType', 'FrequencyType', 'GetAppendFrequencyRequest', 'GetAppendFrequencyResponse',
    'GetConfigRequest', 'GetConfigResponse', 'GetDatasetRefBotsRequest', 'GetDatasetRefBotsResponse',
    'GetDocumentProgressOpenApiData', 'GetDocumentProgressOpenApiRequest', 'GetDocumentProgressOpenApiResponse',
    'GetFileTreeDocListRequest', 'GetFileTreeDocListResponse', 'GetInstancesRequest', 'GetInstancesResponse',
    'GetTableSchemaRequest', 'GetTableSchemaResponse', 'GetTreeChunkRecRequest', 'GetTreeChunkRecResponse',
    'GetVolcanoDatasetListData', 'GetVolcanoDatasetListRequest', 'GetVolcanoDatasetListResponse',
    'GetVolcanoDatasetProjectListData', 'GetVolcanoDatasetProjectListRequest', 'GetVolcanoDatasetProjectListResponse',
    'GetVolcanoDatasetServiceListData', 'GetVolcanoDatasetServiceListRequest', 'GetVolcanoDatasetServiceListResponse',
    'GetWebInfoRequest', 'GetWebInfoResponse', 'HitInfo', 'ImageURL', 'ImageURLInfo', 'ImageXMeta', 'IndexStrategy',
    'InstanceStatus', 'KnowledgeBenefitCheckRequest', 'KnowledgeBenefitCheckResponse', 'ListDatasetOpenApiData',
    'ListDatasetOpenApiRequest', 'ListDatasetOpenApiResponse', 'ListModelRequest', 'ListModelResponse',
    'ListPhotoOpenApiData', 'ListPhotoOpenApiRequest', 'ListPhotoOpenApiResponse', 'ListPhotoRequest',
    'ListPhotoResponse', 'ModelInfo', 'OpenPublicAddressRequest', 'OpenPublicAddressResponse', 'OpenSearchConfig',
    'Operation', 'Pagination', 'ParamSource', 'PhotoDetailRequest', 'PhotoDetailResponse', 'PhotoFilter',
    'PhotoInfo', 'PhotoSliceType', 'ProjectResourceAction', 'ProjectResourceActionKey', 'ProjectResourceGroupType',
    'ProjectResourceInfo', 'PublishStatus', 'RefBots', 'RefTreeNode', 'RefreshDocumentRequest',
    'RefreshDocumentResponse', 'ResType', 'ResourceAction', 'ResourceCopyCheckFailedReason', 'ResourceCopyEnv',
    'ResourceCopyResult', 'ResourceCopyScene', 'ResourceIdentifier', 'ResourceLocator', 'ResourceType', 'RootWebData',
    'SaveSliceOfflineElement', 'ScriptData', 'SearchDocumentRequest', 'SearchDocumentResponse',
    'SetAppendFrequencyRequest', 'SetAppendFrequencyResponse', 'SetConfigRequest', 'SetConfigResponse',
    'SinkStrategy', 'SourceType', 'SpaceItem', 'StorageConfig', 'StorageLocation', 'StorageStrategy',
    'SubmitWebUrlRequest', 'SubmitWebUrlResponse', 'SyncOperation', 'TabType', 'TabValue', 'TableColumn',
    'TableDataType', 'TableSheet', 'TaskProgress', 'TestConnectionRequest', 'TestConnectionResponse', 'TimeFilterEnum',
    'TreeChunkRecInfo', 'URLType', 'UpdateDatasetOpenApiRequest', 'UpdateDatasetOpenApiResponse',
    'UpdatePhotoCaptionOpenApiRequest', 'UpdatePhotoCaptionOpenApiResponse', 'UpdatePhotoCaptionRequest',
    'UpdatePhotoCaptionResponse', 'UpdateRule', 'UpdateType', 'UserLevel', 'ValidateTableSchemaRequest',
    'ValidateTableSchemaResponse', 'VectorRuleType', 'VolcanoDataset', 'VolcanoDatasetProject',
    'VolcanoDatasetService', 'VolcanoDatasetServiceStatus', 'VolcanoDatasetStatus', 'VolcanoDatasetTabInfo',
    'VolcanoDatasetType', 'WebInfo', 'WebStatus',
})

# Directories physically removed (relative to frontend/packages). Missing directories are skipped (idempotent).
DEL_DIRS = [
    # knowledge-ide-base image/table/import dead features
    'data/knowledge/knowledge-ide-base/src/components/photo-detail-modal',
    'data/knowledge/knowledge-ide-base/src/components/photo-filter',
    'data/knowledge/knowledge-ide-base/src/components/related-bots-list',
    'data/knowledge/knowledge-ide-base/src/components/auto-generate-photo-detail-button',
    'data/knowledge/knowledge-ide-base/src/features/image-knowledge-workspace',
    'data/knowledge/knowledge-ide-base/src/features/table-knowledge-workspace',
    'data/knowledge/knowledge-ide-base/src/features/knowledge-ide-table-config',
    'data/knowledge/knowledge-ide-base/src/features/knowledge-ide-table-config-menus',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/menu/image-local',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/menu/table-custom',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/menu/table-local',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/radio/image-local',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/radio/table-custom',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-sources/radio/table-local',
    # knowledge-modal-base web-fetch / frequency / format-type-select obsolete modals
    'data/knowledge/knowledge-modal-base/src/batch-fetch-modal',
    'data/knowledge/knowledge-modal-base/src/fetch-slice-modal',
    'data/knowledge/knowledge-modal-base/src/batch-frequency-modal',
    'data/knowledge/knowledge-modal-base/src/set-append-frequency-modal',
    'data/knowledge/knowledge-modal-base/src/update-frequency-modal',
    'data/knowledge/knowledge-modal-base/src/batch-checkbox-doc',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/select-format-type',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source/image-local',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source/table-custom',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source/table-local',
    # processor-base table/image upload & resegment & import options
    'data/knowledge/knowledge-resource-processor-base/src/features/knowledge-type/table',
    'data/knowledge/knowledge-resource-processor-base/src/features/knowledge-type/image',
    'data/knowledge/knowledge-resource-processor-base/src/features/resegment/table',
    'data/knowledge/knowledge-resource-processor-base/src/features/upload-task-list/image-local',
    'data/knowledge/knowledge-resource-processor-base/src/features/upload-task-list/table-local',
    # workflow dataset-write node + exclusive setters
    'workflow/playground/src/node-registries/dataset/dataset-write',
    'workflow/playground/src/form-extensions/components/dataset-write-chunk',
    'workflow/playground/src/form-extensions/components/dataset-write-parser',
    'workflow/playground/src/form-extensions/setters/dataset-write-chunk',
    'workflow/playground/src/form-extensions/setters/dataset-write-index',
    'workflow/playground/src/form-extensions/setters/dataset-write-parser',
    'data/knowledge/knowledge-ide-adapter/src/scenes/base/table-ide',
    'data/knowledge/knowledge-ide-adapter/src/scenes/base/img-ide',
]

DEL_FILES = [
    'workflow/playground/src/form-extensions/hooks/use-vector-model-list.ts',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-source-radio-group/import-image-knowledge-source-contributes.ts',
    'data/knowledge/knowledge-ide-base/src/features/import-knowledge-source-radio-group/import-table-knowledge-source-contributes.ts',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source-select/base/image-knowledge-source-select.tsx',
    'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source-select/base/table-knowledge-source-select.tsx',
]

IMPORT_EXPORT_STMT = re.compile(
    r'^[ \t]*(?P<kw>import|export)[ \t]+(?P<tkw>type[ \t]+)?'
    r'(?:(?P<def>[\w$]+)[ \t]*,[ \t]*)?(?P<clause>\*\s+as\s+[\w$]+|\{[^{}]*\}|(?P<onlydef>[\w$]+))[ \t]*'
    r'from[ \t]*[\'"](?P<mod>[^\'"]+)[\'"][ \t]*;?[ \t]*(?:\r?\n|$)',
    re.M,
)
BARE_IMPORT_STMT = re.compile(r'^[ \t]*import[ \t]*[\'"][^\'"]+[\'"][ \t]*;?[ \t]*(?:\r?\n|$)', re.M)


def strip_type_kw(spec: str) -> str:
    s = spec.strip()
    if s.startswith('type '):
        s = s[5:].strip()
    return s


def local_import_name(spec: str) -> str:
    s = strip_type_kw(spec)
    if ' as ' in s:
        return s.split(' as ')[1].strip()
    return s


def edit_named_imports(text: str, module_pred, remove_symbols=None, drop_module=None, rewrite_spec=None):
    removed_locals = set()

    def repl(m):
        stmt = m.group(0)
        mod = m.group('mod')
        if not module_pred(mod):
            return stmt
        drop = drop_module(m) if callable(drop_module) else drop_module
        brace = re.search(r'\{([\s\S]*?)\}', m.group('clause'))

        def collect_all_names():
            out = set()
            if m.group('onlydef') or m.group('def'):
                nm = m.group('onlydef') or m.group('def')
                out.add(nm)
            if m.group('clause').strip().startswith('*'):
                out.add(m.group('clause').split('as')[1].strip())
            if brace:
                for part in brace.group(1).split(','):
                    if part.strip():
                        out.add(local_import_name(part))
            return out

        if drop:
            removed_locals.update(collect_all_names())
            return ''

        new_mod = rewrite_spec(mod) if rewrite_spec else mod
        if remove_symbols is not None and brace is not None:
            kept = []
            for part in brace.group(1).split(','):
                s = part.strip()
                if not s:
                    continue
                orig = strip_type_kw(s).split(' as ')[0].strip()
                if orig in remove_symbols:
                    removed_locals.add(local_import_name(s))
                    continue
                kept.append(s)
            tkw = (m.group('tkw') or '').strip()
            kw = m.group('kw')
            def_name = m.group('def') or m.group('onlydef') or ''
            # Note: clause is either default-only, namespace, or braces (def handled separately)
            ns_match = re.search(r'\*\s+as\s+([\w$]+)', m.group('clause'))
            parts_src = []
            if ns_match:
                if remove_symbols and ns_match.group(1) not in remove_symbols:
                    parts_src.append(f'* as {ns_match.group(1)}')
            if not parts_src:
                parts_src = kept
            if tkw == 'type':
                parts_src = [re.sub(r'^type\s+', '', p) for p in parts_src]
            pieces = []
            if def_name:
                pieces.append(def_name)
            if parts_src:
                if parts_src == [p for p in parts_src if p.startswith('* as')]:
                    pieces.append(parts_src[0])
                else:
                    pieces.append('{ ' + ', '.join(parts_src) + ' }')
            if not pieces:
                return ''
            tkw_str = 'type ' if tkw == 'type' else ''
            return f"{kw} {tkw_str}{', '.join(pieces)} from '{new_mod}';\n"
        if new_mod != mod:
            return stmt[:m.start('mod') - m.start()] + new_mod + stmt[m.end('mod') - m.start():]
        return stmt

    out = IMPORT_EXPORT_STMT.sub(repl, text)
    if removed_locals:
        def local_export_repl(em):
            names = []
            for p in em.group(1).split(','):
                s = p.strip()
                if not s:
                    continue
                orig = re.sub(r'^type\s+', '', s).split(' as ')[0].strip()
                if orig not in removed_locals:
                    names.append(s)
            if not names:
                return ''
            return f'export {{ {", ".join(names)} }};\n'
        out = re.sub(r'^[ \t]*export\s*\{([^}]*)\}[ \t]*;[ \t]*$', local_export_repl, out, flags=re.M)
    out = re.sub(r'\n{3,}', '\n\n', out)
    return out, removed_locals


def remove_named_import_names(text: str, names):
    return edit_named_imports(text, lambda m: True, remove_symbols=set(names))[0]


def move_column_type_to_memory(text: str) -> str:
    k_pred = lambda m: m in ('@newcoze-arch/idl/knowledge', '@newcoze-arch/bot-api/knowledge')

    def repl(m):
        stmt, mod = m.group(0), m.group('mod')
        if not k_pred(mod):
            return stmt
        clause = m.group('clause')
        brace = re.search(r'\{([\s\S]*?)\}', clause)
        if not brace or 'ColumnType' not in brace.group(1):
            return stmt
        kept = []
        ct_alias = None
        for p in brace.group(1).split(','):
            s = p.strip()
            if not s:
                continue
            base = strip_type_kw(s).split(' as ')[0].strip()
            if base == 'ColumnType':
                if ' as ' in strip_type_kw(s):
                    ct_alias = strip_type_kw(s).split(' as ')[1].strip()
                continue
            kept.append(s)
        tkw = (m.group('tkw') or '').strip()
        kw = m.group('kw')
        def_name = m.group('def') or m.group('onlydef') or ''
        tkw_str = 'type ' if tkw == 'type' else ''
        head_stmt = ''
        pieces = []
        if def_name:
            pieces.append(def_name)
        if kept:
            pieces.append('{ ' + ', '.join(kept) + ' }')
        if pieces:
            head_stmt = f"{kw} {tkw_str}{', '.join(pieces)} from '{mod}';\n"
        ct_spec = f'ColumnType as {ct_alias}' if ct_alias else 'ColumnType'
        ct_line = f"import {{ {ct_spec} }} from '@newcoze-arch/bot-api/memory';\n"
        return head_stmt + ct_line

    out = IMPORT_EXPORT_STMT.sub(repl, text)
    out = re.sub(r'\n{3,}', '\n\n', out)
    return out



def _noncode_spans(s: str):
    spans = []
    i, n = 0, len(s)
    while i < n:
        c = s[i]
        if c == '/' and i + 1 < n and s[i + 1] == '/':
            j = s.find('\n', i + 2)
            if j < 0:
                j = n
            spans.append((i, j))
            i = j
        elif c == '/' and i + 1 < n and s[i + 1] == '*':
            j = s.find('*/', i + 2)
            j = n if j < 0 else j + 2
            spans.append((i, j))
            i = j
        elif c in ("'", '"', '`'):
            q = c
            j = i + 1
            while j < n:
                if s[j] == '\\':
                    j += 2
                    continue
                if s[j] == q:
                    j += 1
                    break
                j += 1
            spans.append((i, min(j, n)))
            i = j
        else:
            i += 1
    return spans


def sub_code(s: str, pattern, repl, flags=0):
    rx = re.compile(pattern, flags) if isinstance(pattern, str) else pattern
    spans = _noncode_spans(s)
    out = []
    last = 0

    def inside(pos):
        for a, b in spans:
            if a <= pos < b:
                return True
        return False

    for m in rx.finditer(s):
        if inside(m.start()):
            continue
        out.append(s[last:m.start()])
        out.append(repl(m) if callable(repl) else repl)
        last = m.end()
    out.append(s[last:])
    return ''.join(out)


ENUM_MEMBER_MAP = {
    'FormatType': {'Text': '0', 'Table': '1', 'Image': '2', 'Database': '3'},
    'StorageLocation': {'Default': '0', 'OpenSearch': '1', 'Douyin': '2'},
    'UpdateType': {'NoUpdate': '0', 'Cover': '1', 'Append': '2'},
    'WebStatus': {'Handling': '0', 'Finish': '1', 'Failed': '2'},
}
REMOVED_ENUM_MEMBERS = {
    'DatasetSource': ['SourceExplore'],
    'DocumentSource': ['FeishuWeb', 'FrontCrawl', 'GoogleDrive', 'LarkWeb', 'Notion', 'OpenApi', 'ThirdParty', 'WeChat', 'Web'],
    'DocumentStatus': ['AuditFailed', 'Deleted', 'Disable', 'Refreshing'],
    'SliceStatus': ['AuditFailed'],
}
RETYPE_TO_ANY = ['IndexStrategy', 'OpenSearchConfig', 'FilterStrategy', 'PhotoInfo', 'PhotoDetailResponse', 'StorageStrategy']


def apply_generic_enum_and_type_maps(text: str) -> str:
    for enum_name, mvals in ENUM_MEMBER_MAP.items():
        for mname, val in mvals.items():
            text = sub_code(text, rf'\b{enum_name}\s*\.\s*{mname}\b', f'({val} as number)')
        # remaining bare enum identifier (type position or generic arg)
        text = sub_code(text, rf'\b{enum_name}\b', 'number')
    for enum_name, members in REMOVED_ENUM_MEMBERS.items():
        for mname in members:
            text = sub_code(text, rf'\b{enum_name}\s*\.\s*{mname}\b', '(-1 as number)')
    for tname in RETYPE_TO_ANY:
        text = sub_code(text, rf'\b{tname}\b', 'Record<string, any>')
    # dataset/document `.format_type` property reads on identifier chains -> constant 0 (FormatType.Text)
    text = sub_code(text, r'([\w$]+(?:\?\.[\w$]+|\.[\w$]+|\[[^\]]*\])*)(?:\?\.|\.)format_type\b', '(0 as number)')
    return text




def pre_file_edits(rel: str, t: str) -> str:
    """Exact replacements on ORIGINAL file text (run before import cleanup & generic maps)."""

    def apply_pairs(pairs):
        nonlocal t
        for old, new in pairs:
            if old in new and new in t:
                continue
            if old in t:
                t = t.replace(old, new)

    M = {
        'agent-ide/model-manager/src/utils/model-func-config-check/agent-check.ts': [
            ("""        (getDatasetById(item.dataset_id ?? '') ?? item).format_type ===
        FormatType.Text,""", """        true,"""),
            ("""        (getDatasetById(item.dataset_id ?? '') ?? item).format_type ===
        FormatType.Table,""", """        false,"""),
            ("""        (getDatasetById(item.dataset_id ?? '') ?? item).format_type ===
        FormatType.Image,""", """        false,"""),
        ],
        'data/knowledge/knowledge-ide-base/src/components/header-tags/index.tsx': [
            ("""  const updateFrequencyStr = useMemo(() => {
    if (!docInfo) {
      return '';
    }
    // @ts-expect-error -- linter-disable-autofix
    let str: string = DOCUMENT_UPDATE_TYPE_MAP[docInfo?.update_type];
    if (docInfo.update_interval) {
      str = `${I18n.t('datasets_segment_tag_updateFrequency', {
        num: docInfo.update_interval,
      })}`;
    }
    return str;
  }, [docInfo]);""", """  const updateFrequencyStr = '';"""),
            ("""        {dataSetDetail?.storage_location === StorageLocation.OpenSearch ? (
          <Tag size="mini" color="cyan">
            {I18n.t('knowledge_es_001')}
          </Tag>
        ) : null}""", ''),
            ('  const formatType = dataSetDetail?.format_type;', '  const formatType: number = 0;'),
        ],
        'data/knowledge/knowledge-ide-base/src/components/knowledge-nav-bar/index.tsx': [
            ("""  const isTableFormat = dataSetDetail?.format_type === FormatType.Table;
  const isImageFormat = dataSetDetail?.format_type === FormatType.Image;""",
             """  const isTableFormat = false;
  const isImageFormat = false;"""),
            ("""      return getUnitType({
        format_type: FormatType.Table,
        source_type: documentInfo?.source_type,
      });""", """      return getUnitType(documentInfo);"""),
            ('formatType={dataSetDetail?.format_type || FormatType.Text}', 'formatType={0}'),
        ],
        'data/knowledge/knowledge-ide-base/src/features/nav-bar-action-button/index.tsx': [
            ("""      mode:
        dataSetDetail.storage_location === StorageLocation.Douyin
          ? 'douyin'
          : 'bot',""", """      mode: 'bot',"""),
        ],
        'data/knowledge/knowledge-ide-base/src/features/nav-bar/biz-agent-ide/hooks/use-case/use-before-knowledgeide-close.ts': [
            ("""      mode:
        dataSetDetail?.storage_location === StorageLocation.Douyin
          ? 'douyin'
          : 'bot',""", """      mode: 'bot',"""),
            ("""        content:
          dataSetDetail?.storage_location === StorageLocation.Douyin
            ? I18n.t('dy_avatar_resource_add_tip')
            : I18n.t('bot_ide_knowledge_confirm_content'),""",
             """        content: I18n.t('bot_ide_knowledge_confirm_content'),"""),
        ],
        'data/knowledge/knowledge-ide-base/src/features/text-knowledge-workspace/components/main.tsx': [
            ("""  const {
    deleteModalNode,
    showDeleteModal,
    updateFrequencyModalNode,
    showUpdateFrequencyModal,
  } = useModals({
    docId: curDoc?.document_id,
    documentType: curDoc?.format_type,
    documentSource: curDoc?.source_type,
    onDelete: () => {
      reloadDataset?.();
      handleSelectDocument('');
    },
    onUpdateFrequency: formData => {
      if (!onChangeDocList || !curDoc) {
        return;
      }

      const updatedDocList = handleUpdateDocumentFrequency(
        curDoc.document_id ?? '',
        formData,
      );

      if (updatedDocList) {
        onChangeDocList(updatedDocList);
      }
    },
  });""", """  const { deleteModalNode, showDeleteModal } = useModals({
    docId: curDoc?.document_id,
    onDelete: () => {
      reloadDataset?.();
      handleSelectDocument('');
    },
  });"""),
            ("""              onUpdateFrequency: () =>
                showUpdateFrequencyModal({
                  updateInterval: curDoc?.update_interval,
                  updateType: curDoc?.update_type,
                }),
""", ''),
            ("      {updateFrequencyModalNode}\n", ''),
            ("""              onDelete: showDeleteModal,""", """              onUpdateFrequency: () => {},
              onDelete: showDeleteModal,"""),
        ],
        'data/knowledge/knowledge-ide-base/src/features/text-knowledge-workspace/utils/document-opts.tsx': [
            ("      format_type: doc?.format_type,\n", ''),
        ],
        'data/knowledge/knowledge-ide-base/src/features/text-knowledge-workspace/utils/document-utils.tsx': [
            ("      format_type: doc?.format_type,\n", ''),
        ],
        'data/knowledge/knowledge-ide-base/src/service/document.ts': [
            ("""      let photoInfos: PhotoDetailResponse['photo_infos'];

      // Check photo details separately
      if (options.isImage) {
        photoInfos = (
          await KnowledgeApi.PhotoDetail({
            document_ids: documentIds,
            // @ts-expect-error -- linter-disable-autofix
            dataset_id: options.dataSetId,
          })
        )?.photo_infos;
      }
""", ''),
            ("""        // Add photo details separately
        // @ts-expect-error -- linter-disable-autofix
        const detail = photoInfos?.[item.document_id] || {};
        // @ts-expect-error -- linter-disable-autofix
""", ''),
            ("""        res[item.document_id] = {
          status: item.status,
          progress: item.progress,
          ...detail,
        };""", """        // @ts-expect-error -- progress map key may be optional
        res[item.document_id] = {
          status: item.status,
          progress: item.progress,
        };"""),
        ],
        'data/knowledge/knowledge-ide-base/src/service/slice.ts': [
            ("    table_unit_text: updateValue,\n", ''),
        ],
        'data/knowledge/knowledge-modal-adapter/src/create-knowledge-modal-v2/scenes/base/index.tsx': [
            ("      format_type: currentFormatType,\n", ''),
        ],
        'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/add-type-content/newcoze-knowledge/index.tsx': [
            ("import { SelectFormatType } from '../../select-format-type/base';\n", ''),
            ("""      <SelectFormatType
        field="format_type"
        noLabel
        onChange={(type: FormatType) => {
          setCurrentFormatType(type);
          formApi.setValue('format_type', type);
          onSelectFormatTypeChange?.(type);
        }}
      />""", ''),
            ("""  const fetchIcon = async (formatType: FormatType) => {
    const { icon } = await KnowledgeApi.GetIcon({
      format_type: formatType,
    });""", """  const fetchIcon = async () => {
    const { icon } = await KnowledgeApi.GetIconForDataset({});"""),
            ("""  useEffect(() => {
    fetchIcon(currentFormatType);
    if (currentFormatType === FormatType.Text) {
      setUnitType(UnitType.TEXT_DOC);
    } else if (currentFormatType === FormatType.Table) {
      setUnitType(UnitType.TABLE_DOC);
    } else if (currentFormatType === FormatType.Image) {
      setUnitType(UnitType.IMAGE_FILE);
    }
  }, [currentFormatType]);""", """  useEffect(() => {
    fetchIcon();
    setUnitType(UnitType.TEXT_DOC);
  }, []);"""),
        ],
        'data/knowledge/knowledge-modal-base/src/knowledge-list-modal/knowledge-card-list/vertical.tsx': [
            ("""    {item.storage_location === StorageLocation.OpenSearch ? (
      <UITag color="cyan">{I18n.t('knowledge_es_001')}</UITag>
    ) : null}""", ''),
            ("""                {!isPersonal && (
                  <>
                    <Avatar
                      src={item.avatar_url}
                      style={{ width: 14, height: 14 }}
                    />
                    <Text
                      className={cs(styles.creator)}
                      ellipsis={{ showTooltip: true }}
                    >
                      {item.creator_name || ''}
                    </Text>
                    <span className={styles['border-right']}></span>
                  </>
                )}""", ''),
        ],
        'data/knowledge/knowledge-modal-base/src/knowledge-list-modal/use-knowledge-filter/index.tsx': [
            ("""      scope_type,
      format_type,
""", """      scope_type,
"""),
            ("""            format_type:
              currentKnowledgeType === FilterKnowledgeType.ALL
                ? undefined
                : {
                    [FilterKnowledgeType.TABLE]: FormatType.Table,
                    [FilterKnowledgeType.TEXT]: FormatType.Text,
                    [FilterKnowledgeType.IMAGE]: FormatType.Image,
                  }[currentKnowledgeType],
""", ''),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/components/unit-progress/unit-progress.tsx': [
            ('    const updateInterval = hoursToDays(item?.update_interval || 0);', '    const updateInterval = 0;'),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/features/knowledge-type/text/first-party/custom/add/steps/processing/processing.tsx': [
            ("      format_type: FormatType.Text,\n", ''),
            ("""      storage_strategy:
        IS_CN_REGION && enableStorageStrategy
          ? {
              storage_location: storageLocation,
              open_search_config:
                storageLocation === StorageLocation.OpenSearch
                  ? openSearchConfig
                  : undefined,
            }
          : undefined,
""", ''),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/utils/convert-filter-strategy-to-params.ts': [
            ("""export const convertFilterStrategyToParams = (
  filterValue: PDFDocumentFilterValue | undefined,
): ResegmentRequest => {
  if (!filterValue) {
    return {};
  }
  // const { topPercent, rightPercent, bottomPercent, leftPercent } =
  //   filterValue.cropperSizePercent;
  return {
    filter_strategy: {
      // filter_box_position: [
      //   topPercent,
      //   rightPercent,
      //   bottomPercent,
      //   leftPercent,
      // ],
      filter_page: mapPDFFilterConfig(filterValue.filterPagesConfig),
    },
  };
};""", """export const convertFilterStrategyToParams = (
  _filterValue: PDFDocumentFilterValue | undefined,
): ResegmentRequest => {
  return {};
};"""),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/features/knowledge-type/text/first-party/local/resegment/steps/segment/segment.tsx': [
            ("""    setParsingStrategyByMerge(resDocumentInfo.parsing_strategy ?? {});
    parseFormApi.current?.setValues(resDocumentInfo.parsing_strategy ?? {});""",
             """    setParsingStrategyByMerge({});
    parseFormApi.current?.setValues({});"""),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/features/resegment/text/steps/segment/segment.tsx': [
            ("""    setParsingStrategyByMerge(docInfo.parsing_strategy ?? {});
    parseFormApi.current?.setValues(docInfo.parsing_strategy ?? {});""",
             """    setParsingStrategyByMerge({});
    parseFormApi.current?.setValues({});"""),
        ],
        'data/knowledge/knowledge-resource-processor-base/src/hooks/common.ts': [
            ('          status: item?.status ?? DocumentStatus.Processing,',
             "          status: (item?.status ?? DocumentStatus.Processing) as ProgressItem['status'],"),
            ("""        const fakeProgressList = reqParams?.document_bases?.map(item => ({
          ...item,
          name: item?.name || 'unknown',
          documentId: '',
          uri: '',
          remainingTime: 0,
          remaining_time: 0,
          progress: 100,
          status: DocumentStatus.Failed,
          statusDesc: error?.message,
          format_type: reqParams?.format_type,
        }));""", """        const fakeProgressList = reqParams?.document_bases?.map(item => ({
          name: item?.name || 'unknown',
          documentId: '',
          uri: '',
          remainingTime: 0,
          remaining_time: 0,
          progress: 100,
          status: DocumentStatus.Failed,
          statusDesc: error?.message,
        }));"""),
            ("""          statusDesc: error?.message,
          format_type: reqParams?.format_type,
        }));""", """          statusDesc: error?.message,
        }));"""),
            ("status: DocumentStatus.Failed,", "status: DocumentStatus.Failed as ProgressItem['status'],"),
        ],
        'workflow/playground/src/form-extensions/components/dataset-select/index.tsx': [
            ("""  const isDatasetWrite = type === StandardNodeType.DatasetWrite;
  const knowledgeType = isDatasetWrite
    ? FilterKnowledgeType.TEXT
    : FilterKnowledgeType.ALL;
  const hiddenAddBtn = !!(isDatasetWrite && value?.length);""",
             """  const isDatasetWrite = false;
  const knowledgeType = FilterKnowledgeType.ALL;
  const hiddenAddBtn = false;"""),
        ],
        'workflow/playground/src/form-extensions/components/dataset-setting/index.tsx': [
            ("""  const isContainSqlDataSet = useMemo(
    () => dataSets?.some(dataset => dataset?.format_type === FormatType.Table),
    [dataSets],
  );""", """  const isContainSqlDataSet = false;"""),
        ],
    }
    pairs = M.get(rel)
    if pairs:
        apply_pairs(pairs)

    if rel.endswith('text-knowledge-workspace/doc-tag.tsx') or rel.endswith('text-knowledge-workspace/components/doc-tag.tsx'):
        t = re.sub(r'  const updateFrequencyStr = useMemo\(\(\) => \{.*?\}, \[documentInfo\]\);',
                   "  const updateFrequencyStr = '';", t, flags=re.S)
        t = t.replace('const { format_type, chunk_strategy } = documentInfo;', 'const { chunk_strategy } = documentInfo;')
        t = t.replace('if (format_type !== FormatType.Text || !chunk_strategy)', 'if (!chunk_strategy)')

    if rel == 'data/knowledge/knowledge-ide-base/src/components/knowledge-nav-bar/index.tsx':
        t = t.replace('dataSetDetail?.bot_used_count ?? 0', '0')
        t = t.replace('dataSetDetail?.bot_used_count > 2', 'false')

    if rel == 'data/knowledge/knowledge-ide-base/src/components/knowledge-modal-nav-bar/index.tsx' or rel == 'data/knowledge/knowledge-ide-base/src/components/knowledge-nav-bar/index.tsx':
        # replace PhotoFilter/RelatedBotsList JSX with null cleanly
        t = re.sub(r'<PhotoFilter\b[^>]*?/>', 'null', t, flags=re.S)
        t = re.sub(r'<RelatedBotsList\b[^>]*?/>', 'null', t, flags=re.S)

    if rel == 'data/knowledge/knowledge-resource-processor-base/src/features/knowledge-type/text/first-party/local/add/steps/processing/utils.ts':
        s_idx = t.find('export function filterTextList(')
        e_idx = t.find('\n}', t.find('return req;')) if 'return req;' in t else -1
        if s_idx >= 0 and e_idx > s_idx:
            new_fns = """export function filterTextList(
  unitList: UnitItem[],
  pdfFilterValueList: PDFDocumentFilterValue[],
  docReviewList: Review[],
): DocumentBase[] {
  return unitList.map(item => ({
    name: item.name,
    source_info: {
      tos_uri: item.uri,
      document_source: DocumentSource.Document,
    },
  }));
}

export function getCreateDocumentParams({
  unitList,
  segmentMode,
  segmentRule,
  pdfFilterValueList,
  levelChunkStrategy,
  docReviewList,
}: {
  unitList: UnitItem[];
  segmentMode: SegmentMode;
  segmentRule: CustomSegmentRule;
  pdfFilterValueList: PDFDocumentFilterValue[];
  levelChunkStrategy: LevelChunkStrategy;
  enableStorageStrategy?: boolean;
  storageLocation?: number;
  openSearchConfig?: Record<string, any>;
  docReviewList: Review[];
}): Pick<CreateDocumentRequest, 'document_bases' | 'chunk_strategy'> {
  return {
    document_bases: filterTextList(unitList, pdfFilterValueList, docReviewList),
    chunk_strategy: getCustomValues(segmentMode, segmentRule, levelChunkStrategy),
  };
}"""
            t = t[:s_idx] + new_fns + '\n' + t[e_idx + 2:]

    if rel == 'data/knowledge/knowledge-resource-processor-base/src/utils/convert-filter-strategy-to-params.ts':
        m = re.search(r'(export function \w+\([^)]*\)[^{]*\{)([\s\S]*?)(\n\})', t)
        if m:
            t = t[:m.start()] + m.group(1) + '\n  return {};\n' + m.group(3) + t[m.end():]

    if rel == 'data/knowledge/knowledge-resource-processor-base/src/utils/get-storage-strategy-enabled.ts':
        t = "import { type Dataset } from '@newcoze-arch/idl/knowledge';\n\nexport function getStorageStrategyEnabled(_dataset?: Dataset) {\n  return false;\n}\n"

    if rel == 'data/knowledge/knowledge-resource-processor-base/src/components/browser-url-modal/hooks/get-web-info.ts':
        t = """import { useRequest } from 'ahooks';
import { type ViewOnlinePageDetailProps } from '@/types';

export const useGetWebInfo = (): {
  data: ViewOnlinePageDetailProps[];
  loading: boolean;
  runAsync: (webID: string) => Promise<ViewOnlinePageDetailProps[]>;
  mutate: (data: ViewOnlinePageDetailProps[]) => void;
} => {
  const { data, mutate, loading, runAsync } = useRequest(
    async (_webID: string) => [] as ViewOnlinePageDetailProps[],
    { manual: true },
  );
  return {
    data: data || [],
    loading,
    runAsync,
    mutate: (d: ViewOnlinePageDetailProps[]) => mutate(d),
  };
};
"""

    if rel == 'data/knowledge/knowledge-ide-base/src/utils/index.ts':
        s_idx = t.find('export const getUnitType =')
        e_idx = t.find('export const getFormatTypeFromUnitType =')
        if s_idx >= 0 and e_idx > s_idx:
            blk = """export const getUnitType = (doc: any) => {
  if (doc?.source_type === DocumentSource.Custom) {
    return UnitType.TEXT_CUSTOM;
  }
  return UnitType.TEXT_DOC;
};
export const DOCUMENT_SOURCE_TYPE_MAP: Record<number, string> = {
  [DocumentSource.Document]: I18n.t('dataset_detail_source_local'),
  [DocumentSource.Custom]: I18n.t('dataset_detail_source_custom'),
};

/**
 * Get source name
 */
export const getSourceName = (docInfo: DocumentInfo) => {
  return DOCUMENT_SOURCE_TYPE_MAP[docInfo?.source_type ?? 0] || '-';
};

"""
            t = t[:s_idx] + blk + t[e_idx:]

    if rel == 'data/knowledge/knowledge-resource-processor-base/src/features/resegment/text/steps/segment/segment.tsx':
        # remove PDF filter_strategy restore block referencing removed docInfo.filter_strategy / web_url
        t = re.sub(r'    const isPDF = docInfo\.type\?\.toLocaleLowerCase\(\) === \'pdf\';[\s\S]*?\n    \}\n', '', t, count=1)

    # generic remaining property reads for removed fields ONLY inside data/knowledge (outside strings)
    if rel.startswith('data/knowledge/'):
        field_defaults = {
            'storage_location': '(0 as number)',
            'bot_used_count': '(0 as number)',
            'avatar_url': "''",
            'creator_name': "''",
            'update_interval': '(0 as number)',
            'update_type': '(0 as number)',
            'is_disconnect': 'false',
            'web_url': "''",
        }
        for fld, val in field_defaults.items():
            t = sub_code(t, rf'[\w$]+(?:\?\.[\w$]+|\.[\w$]+)*(?:\?\.|\.){fld}\b', val)

    return t


def main() -> int:
    ap = argparse.ArgumentParser()
    default_root = Path(__file__).resolve().parents[1] / 'frontend'
    ap.add_argument('--root', type=str, default=str(default_root), help='frontend directory path')
    args = ap.parse_args()
    fe_root = Path(args.root).resolve()
    pkg_root = fe_root / 'packages'
    if not pkg_root.is_dir():
        raise SystemExit(f'packages directory not found: {pkg_root}')

    # Snapshot all TS/TSX files & package.json before deleting (for module resolution)
    all_ts = [p.resolve() for p in pkg_root.rglob('*') if p.is_file() and p.suffix in ('.ts', '.tsx') and 'node_modules' not in p.parts and 'dist' not in p.parts]
    rel_map = {}
    for f in all_ts:
        rel_map[f.relative_to(pkg_root).as_posix()] = f

    pkg_name_map = {}
    for pj in pkg_root.rglob('package.json'):
        if 'node_modules' in pj.parts or 'dist' in pj.parts:
            continue
        try:
            data = json.loads(pj.read_text(encoding='utf-8'))
        except Exception:
            continue
        nm = data.get('name')
        if nm:
            pkg_name_map[nm] = pj.parent.resolve()

    def find_pkg_root(f: Path):
        cur = f.parent
        while cur != cur.parent:
            if 'node_modules' in cur.parts:
                return None
            pj = cur / 'package.json'
            if pj.exists():
                return cur
            cur = cur.parent
        return None

    def resolve_spec(from_file: Path, spec: str):
        candidates = []
        if spec.startswith('.'):
            base = posixpath.normpath(posixpath.join(from_file.parent.relative_to(pkg_root).as_posix(), spec))
            candidates = [base + ext for ext in ('', '.ts', '.tsx', '/index.ts', '/index.tsx')]
        elif spec.startswith('@/'):
            pr = find_pkg_root(from_file)
            if pr and (pr / 'src').is_dir():
                base_rel = (pr / 'src').relative_to(pkg_root).as_posix() + '/' + spec[2:]
                base = posixpath.normpath(base_rel)
                candidates = [base + ext for ext in ('', '.ts', '.tsx', '/index.ts', '/index.tsx')]
        else:
            # workspace package name prefix match (longest first)
            for nm in sorted(pkg_name_map.keys(), key=len, reverse=True):
                if spec == nm or spec.startswith(nm + '/'):
                    sub = spec[len(nm):].lstrip('/')
                    pdir = pkg_name_map[nm]
                    base_dir = pdir / sub if sub else pdir
                    # check package.json exports or src fallback for common workspace aliases
                    paths = []
                    if sub:
                        paths.append(posixpath.normpath(f'{pdir.relative_to(pkg_root).as_posix()}/{sub}'))
                        if not sub.startswith('src/'):
                            paths.append(posixpath.normpath(f'{pdir.relative_to(pkg_root).as_posix()}/src/{sub}'))
                    else:
                        paths.append(posixpath.normpath(f'{pdir.relative_to(pkg_root).as_posix()}/src/index'))
                    for b in paths:
                        for ext in ('', '.ts', '.tsx', '/index.ts', '/index.tsx'):
                            candidates.append(b + ext)
                    break
        for c in candidates:
            if c in rel_map:
                return rel_map[c]
        return None

    # 1. Record deleted directories and delete on disk
    deleted_dir_abs = []
    for rel in DEL_DIRS:
        d = pkg_root / rel
        if d.exists():
            deleted_dir_abs.append(d.resolve())
            shutil.rmtree(d)
    for rel in DEL_FILES:
        f = pkg_root / rel
        if f.exists():
            f.unlink()

    deleted_file_targets = []
    for rel in DEL_FILES:
        deleted_file_targets.append((pkg_root / rel).resolve())
        stem_p = (pkg_root / rel).resolve().with_suffix('')
        deleted_file_targets.append(stem_p)

    def points_into_deleted_dir(from_file: Path, spec: str) -> bool:
        # Direct filesystem resolution (also catches non-ts assets or index resolution)
        target = None
        if spec.startswith('.'):
            target = (from_file.parent / spec).resolve()
        elif spec.startswith('@/'):
            pr = find_pkg_root(from_file)
            if pr:
                target = (pr / 'src' / spec[2:]).resolve()
        else:
            for nm in sorted(pkg_name_map.keys(), key=len, reverse=True):
                if spec == nm or spec.startswith(nm + '/'):
                    sub = spec[len(nm):].lstrip('/')
                    pd = pkg_name_map[nm]
                    for cand in [pd / sub, pd / 'src' / sub]:
                        for dd in deleted_dir_abs:
                            if cand == dd or dd in cand.parents:
                                return True
                    break
        if target is not None:
            for dd in deleted_dir_abs:
                if target == dd or dd in target.parents:
                    return True
            for df in deleted_file_targets:
                if target == df:
                    return True
        return False

    # Surviving files after deletion
    surviving = [p.resolve() for p in pkg_root.rglob('*') if p.is_file() and p.suffix in ('.ts', '.tsx') and 'node_modules' not in p.parts and 'dist' not in p.parts]
    surviving_set = set(surviving)

    # 2. Remove imports/exports pointing into deleted directories & removed symbols from knowledge client
    k_client_pred = lambda m: m in ('@newcoze-arch/idl/knowledge', '@newcoze-arch/bot-api/knowledge')
    for f in surviving:
        t = f.read_text(encoding='utf-8')
        orig = t
        t = pre_file_edits(f.relative_to(pkg_root).as_posix(), t)
        t, _ = edit_named_imports(t, lambda m, ff=f: points_into_deleted_dir(ff, m), drop_module=True)
        # Move ColumnType imports from knowledge client to memory client before removing removed symbols
        t = move_column_type_to_memory(t)
        # Remove removed symbols from knowledge client imports FIRST (clean import clauses)
        t, _ = edit_named_imports(t, k_client_pred, remove_symbols=REMOVED_TS_SYMBOLS - {'ColumnType'})
        # Then apply semantic-preserving enum/type/field rewrites to code tokens (outside strings/comments)
        t = apply_generic_enum_and_type_maps(t)
        # Bare imports of deleted modules
        t = BARE_IMPORT_STMT.sub(lambda m: '' if points_into_deleted_dir(f, re.search(r"['\"]([^'\"]+)['\"]", m.group(0)).group(1)) else m.group(0), t)
        if t != orig:
            f.write_text(t, encoding='utf-8', newline='\n')

    # 3. Targeted structural fixes on surviving files (idempotent exact edits)
    def edit_rel(rel_pkg: str, pairs, regex_pairs=None):
        p = pkg_root / rel_pkg
        if not p.exists():
            return
        t = p.read_text(encoding='utf-8')
        for old, new in pairs:
            if old in t:
                t = t.replace(old, new)
            elif new in t:
                pass
            else:
                raise RuntimeError(f'anchor missing in {rel_pkg}: {old[:120]!r}')
        if regex_pairs:
            for pat, rep in regex_pairs:
                t = re.sub(pat, rep, t, flags=re.S)
        p.write_text(t, encoding='utf-8', newline='\n')

    # 3a. Remove local `export { name }` of symbols already removed from imports across knowledge barrels
    #     handled above by edit_named_imports local export cleanup.

    # adapter config.ts: drop table/image configs and keep text entries only
    edit_rel('data/knowledge/knowledge-resource-processor-adapter/src/scenes/base/config.ts', [
        ("import { TableResegmentConfig } from '@newcoze-data/knowledge-resource-processor-base/features/resegment/table';\n", ''),
        ("import { TableLocalIncrementalConfig } from '@newcoze-data/knowledge-resource-processor-base/features/knowledge-type/table/first-party/local/incremental';\n", ''),
        ("import { TableLocalAddConfig } from '@newcoze-data/knowledge-resource-processor-base/features/knowledge-type/table/first-party/local/add';\n", ''),
        ("import { TableCustomIncrementalConfig } from '@newcoze-data/knowledge-resource-processor-base/features/knowledge-type/table/first-party/custom/incremental';\n", ''),
        ("import { TableCustomAddConfig } from '@newcoze-data/knowledge-resource-processor-base/features/knowledge-type/table/first-party/custom/add';\n", ''),
        ("import { ImageFileAddConfig } from '@newcoze-data/knowledge-resource-processor-base/features/knowledge-type/image/file';\n", ''),
        ("  [UnitType.TABLE]: {\n    [OptType.RESEGMENT]: TableResegmentConfig,\n  },\n", ''),
        ("  [UnitType.TABLE_DOC]: {\n    [OptType.ADD]: TableLocalAddConfig,\n    [OptType.INCREMENTAL]: TableLocalIncrementalConfig,\n  },\n", ''),
        ("  [UnitType.TABLE_CUSTOM]: {\n    [OptType.ADD]: TableCustomAddConfig,\n    [OptType.INCREMENTAL]: TableCustomIncrementalConfig,\n  },\n", ''),
        ("  [UnitType.IMAGE_FILE]: {\n    [OptType.ADD]: ImageFileAddConfig,\n  },\n", ''),
    ])

    # hooks/index.ts: drop useVectorModelList re-export (file deleted above)
    edit_rel('workflow/playground/src/form-extensions/hooks/index.ts', [
        ("export { useVectorModelList } from './use-vector-model-list';\n", ''),
    ])

    # cross-space validator: drop DatasetWrite enum reference
    edit_rel('workflow/playground/src/shortcuts/contributions/paste/validators/cross-space-node-validator.ts', [
        ('  StandardNodeType.DatasetWrite,\n', ''),
    ])

    # node-type.ts: retire DatasetWrite enum literal
    p_nt = pkg_root / 'workflow/base/src/types/node-type.ts'
    if p_nt.exists():
        nt = p_nt.read_text(encoding='utf-8')
        nt2 = re.sub(r"^\s*DatasetWrite\s*=\s*'27',\s*\n", '', nt, flags=re.M)
        if nt2 != nt:
            p_nt.write_text(nt2, encoding='utf-8', newline='\n')

    # GetIcon -> GetIconForDataset on KnowledgeApi (same service client, request/response types in knowledge namespace)
    for rel in [
        'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/add-type-content/newcoze-knowledge/index.tsx',
        'data/memory/database-v2-base/src/components/base-info-modal/index.tsx',
    ]:
        p = pkg_root / rel
        if p.exists():
            t = p.read_text(encoding='utf-8').replace('KnowledgeApi.GetIcon(', 'KnowledgeApi.GetIconForDataset(')
            t = re.sub(r'\bformat_type\s*:\s*[^,\n]+,?\s*\n', '', t)
            p.write_text(t, encoding='utf-8', newline='\n')

    # useModals: drop update frequency modal hook and props (rewrite compact clean file)
    p_um = pkg_root / 'data/knowledge/knowledge-ide-base/src/features/text-knowledge-workspace/hooks/use-case/use-modals.ts'
    if p_um.exists():
        p_um.write_text('''/* eslint-disable */
import { type ReactNode } from 'react';
import { useDeleteUnitModal } from '@newcoze-data/knowledge-modal-base';

export interface UseModalsProps {
  docId?: string;
  onDelete?: () => void;
}

export interface UseModalsReturn {
  deleteModalNode: ReactNode;
  showDeleteModal: () => void;
}

export const useModals = (props: UseModalsProps): UseModalsReturn => {
  const { docId, onDelete } = props;
  const { node: deleteModalNode, delete: showDeleteModal } = useDeleteUnitModal({
    docId,
    onDel: () => {
      onDelete?.();
    },
  });
  return { deleteModalNode, showDeleteModal };
};
''', encoding='utf-8', newline='\n')

    # v3 explicit cleanups for remaining named consumers & barrels

    def rewrite_rel(rel_pkg: str, content: str):
        p = pkg_root / rel_pkg
        if p.exists():
            p.write_text(content, encoding='utf-8', newline='\n')

    rewrite_rel('data/knowledge/knowledge-ide-adapter/src/scenes/base/index.tsx', """import { type BaseKnowledgeIDEProps } from './types';
import { BaseKnowledgeTextIDE } from './text-ide';

export type { BaseKnowledgeIDEProps };

export const BaseKnowledgeIDE = (props: BaseKnowledgeIDEProps) => {
  return <BaseKnowledgeTextIDE {...props} />;
};
""")

    rewrite_rel('data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source-select/base/index.tsx', """import { type ImportKnowledgeSourceSelectModule } from '../module';
import { TextKnowledgeSourceSelect } from './text-knowledge-source-select';

export const ImportKnowledgeSourceSelect: ImportKnowledgeSourceSelectModule =
  props => {
    const { initValue, onChange } = props;
    return (
      <TextKnowledgeSourceSelect initValue={initValue} onChange={onChange} />
    );
  };
""")

    rewrite_rel('data/knowledge/knowledge-ide-base/src/features/import-knowledge-source-radio-group/index.tsx', """import { type UnitType } from '@newcoze-data/knowledge-resource-processor-core';
import { KnowledgeSourceRadioGroup as KnowledgeSourceRadioGroupComponent } from '../../components/knowledge-source-radio-group';
import { importTextKnowledgeSourceRadioGroupContributes } from './import-text-knowledge-source-contributes';

export interface ImportKnowledgeSourceRadioGroupProps {
  formatType?: number;
  value?: UnitType;
  onChange?: (val: UnitType) => void;
  importKnowledgeSourceRegistry?: unknown;
}

export const ImportKnowledgeSourceRadioGroup = (
  props: ImportKnowledgeSourceRadioGroupProps,
) => {
  const { value, onChange } = props;
  return (
    <KnowledgeSourceRadioGroupComponent
      value={value}
      onChange={e => {
        onChange?.(e.target.value);
      }}
    >
      {importTextKnowledgeSourceRadioGroupContributes.entries().map(([key, { Component }]) => (
        <Component key={key} />
      ))}
    </KnowledgeSourceRadioGroupComponent>
  );
};
""")

    # setters/index.tsx remove DatasetWrite setter identifiers in arrays
    p_set = pkg_root / 'workflow/playground/src/form-extensions/setters/index.tsx'
    if p_set.exists():
        s = p_set.read_text(encoding='utf-8')
        s = re.sub(r'^\s*DatasetWrite(?:Index|Parse|Chunk)Setter,\s*\n', '', s, flags=re.M)
        p_set.write_text(s, encoding='utf-8', newline='\n')

    # remove deleted re-export names from barrels
    for b_rel in [
        'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/index.ts',
        'data/knowledge/knowledge-modal-base/src/create-knowledge-modal-v2/features/import-knowledge-source/index.ts',
    ]:
        pb = pkg_root / b_rel
        if pb.exists():
            bt = pb.read_text(encoding='utf-8')
            bt, _ = edit_named_imports(bt, lambda m: 'import-knowledge-source' in m, remove_symbols={'TableCustom', 'TableLocal', 'ImageLocal'})
            pb.write_text(bt, encoding='utf-8', newline='\n')

    # remove JSX usages of deleted components from nav bars
    for nb_rel, tags in [
        ('data/knowledge/knowledge-ide-base/src/components/knowledge-modal-nav-bar/index.tsx', ['PhotoFilter']),
        ('data/knowledge/knowledge-ide-base/src/components/knowledge-nav-bar/index.tsx', ['PhotoFilter', 'RelatedBotsList']),
    ]:
        pnb = pkg_root / nb_rel
        if pnb.exists():
            nt = pnb.read_text(encoding='utf-8')
            for tg in tags:
                nt = re.sub(rf'<{tg}\b[^>]*?/>', 'null', nt, flags=re.S)
            nt = remove_named_import_names(nt, tags)
            pnb.write_text(nt, encoding='utf-8', newline='\n')

    # fixture map entry for retired DatasetWrite node type
    p_fix = pkg_root / 'workflow/base/src/utils/schema-extractor/__tests__/resource/workflow-config.ts'
    if p_fix.exists():
        ft = p_fix.read_text(encoding='utf-8')
        ft2 = re.sub(r'  \[StandardNodeType\.DatasetWrite\]: \[[\s\S]*?\n  \],\n', '', ft, count=1)
        if ft2 != ft:
            p_fix.write_text(ft2, encoding='utf-8', newline='\n')

    # Built-in self-check: zero surviving imports of removed symbols from knowledge client
    bad_imports = []
    for fp in pkg_root.rglob('*'):
        if not fp.is_file() or fp.suffix not in ('.ts', '.tsx'):
            continue
        if 'node_modules' in fp.parts or 'dist' in fp.parts:
            continue
        tt = fp.read_text(encoding='utf-8')
        for m in IMPORT_EXPORT_STMT.finditer(tt):
            if m.group('mod') in ('@newcoze-arch/idl/knowledge', '@newcoze-arch/bot-api/knowledge'):
                br = re.search(r'\{([\s\S]*?)\}', m.group('clause'))
                if br:
                    for part in br.group(1).split(','):
                        nm = strip_type_kw(part).split(' as ')[0].strip()
                        if nm in (REMOVED_TS_SYMBOLS - {'ColumnType'}):
                            bad_imports.append(f'{fp}: {nm}')
    if bad_imports:
        raise SystemExit('[cleanup-knowledge-fe] residual removed-symbol imports:\n' + '\n'.join(bad_imports[:30]))

    print(f'[cleanup-knowledge-fe] deleted dirs={len(deleted_dir_abs)} (expected <= {len(DEL_DIRS)}), processed files={len(surviving)}')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())

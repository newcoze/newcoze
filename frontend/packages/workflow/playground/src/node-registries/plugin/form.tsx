/*
 * Copyright 2025 coze-dev Authors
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

import { useEffect, useMemo } from 'react';

import { useShallow } from 'zustand/react/shallow';
import { nanoid } from 'nanoid';
import { variableUtils } from '@newcoze-workflow/variable';
import {
  BatchMode,
  ViewVariableType,
  type ViewVariableTreeNode,
} from '@newcoze-workflow/base';
import { I18n } from '@newcoze-arch/i18n';
import { type FormRenderProps } from '@flowgram-adapter/free-layout-editor';

import { useReadonly } from '@/nodes-v2/hooks/use-readonly';
import { Batch } from '@/nodes-v2/components/batch/batch';
import { NodeConfigForm } from '@/node-registries/common/components';
import { useWatch } from '@/form';

import { InputsKVField, OutputsField, BatchModeField } from '../common/fields';
import { getApiNodeIdentifier } from './utils';
import type { ApiNodeFormData } from './types';
import { usePluginNodeServiceStore } from './hooks/use-plugin-node-service';
import { BATCH_MODE_PATH, INPUT_PARAMS_PATH } from './constants';
import { ViewExample } from './components/view-example';
import { PluginLink } from './components/plugin-link';

interface JsonSchemaNode {
  type?: string;
  description?: string;
  properties?: Record<string, JsonSchemaNode>;
  items?: JsonSchemaNode;
  required?: string[];
}

const jsonSchemaTypeToViewType = (
  type?: string,
): ViewVariableType => {
  switch (type) {
    case 'integer':
      return ViewVariableType.Integer;
    case 'number':
      return ViewVariableType.Number;
    case 'boolean':
      return ViewVariableType.Boolean;
    case 'object':
      return ViewVariableType.Object;
    case 'array':
      return ViewVariableType.ArrayString;
    default:
      return ViewVariableType.String;
  }
};

const jsonSchemaPropertiesToViewMetas = (
  properties?: Record<string, JsonSchemaNode>,
  requiredKeys?: string[],
): ViewVariableTreeNode[] => {
  if (!properties || typeof properties !== 'object') {
    return [];
  }
  return Object.entries(properties)
    .filter(([name]) => Boolean(name))
    .map(([name, def]) => {
      const nodeDef = def || {};
      const isObject =
        nodeDef.type === 'object' || Boolean(nodeDef.properties);
      let type = jsonSchemaTypeToViewType(nodeDef.type);
      let children: ViewVariableTreeNode[] | undefined;
      if (isObject) {
        type = ViewVariableType.Object;
        children = jsonSchemaPropertiesToViewMetas(
          nodeDef.properties,
          nodeDef.required,
        );
      } else if (nodeDef.type === 'array') {
        const itemType = nodeDef.items?.type;
        if (itemType === 'object' || nodeDef.items?.properties) {
          type = ViewVariableType.ArrayObject;
          children = jsonSchemaPropertiesToViewMetas(
            nodeDef.items?.properties,
            nodeDef.items?.required,
          );
        } else if (itemType === 'integer') {
          type = ViewVariableType.ArrayInteger;
        } else if (itemType === 'number') {
          type = ViewVariableType.ArrayNumber;
        } else if (itemType === 'boolean') {
          type = ViewVariableType.ArrayBoolean;
        }
      }
      return {
        key: nanoid(),
        name,
        type,
        description: nodeDef.description,
        ...(requiredKeys ? { required: requiredKeys.includes(name) } : {}),
        ...(children ? { children } : {}),
      };
    });
};

const extractSchemaOutputMetas = (
  apiDetail: unknown,
): ViewVariableTreeNode[] => {
  if (!apiDetail || typeof apiDetail !== 'object') {
    return [];
  }
  const detail = apiDetail as {
    outputs?: Parameters<typeof variableUtils.dtoMetaToViewMeta>[0][];
    output_schema?: JsonSchemaNode;
    outputSchema?: JsonSchemaNode;
    tool?: { output_schema?: JsonSchemaNode };
  };
  const byName = new Map<string, ViewVariableTreeNode>();

  (detail.outputs || []).forEach(meta => {
    if (!meta?.name) {
      return;
    }
    try {
      byName.set(meta.name, variableUtils.dtoMetaToViewMeta(meta));
    } catch {
      // Ignore invalid meta entries and continue filling from raw output_schema
    }
  });

  const rawSchema =
    detail.output_schema || detail.outputSchema || detail.tool?.output_schema;
  if (rawSchema?.properties) {
    jsonSchemaPropertiesToViewMetas(
      rawSchema.properties,
      (rawSchema.required as unknown as string[]) || undefined,
    ).forEach(item => {
      if (!byName.has(item.name)) {
        byName.set(item.name, item);
      }
    });
  }

  return Array.from(byName.values());
};

export const FormRender = ({ form }: FormRenderProps<ApiNodeFormData>) => {
  const { loading, getApiNodeDetail } = usePluginNodeServiceStore(
    useShallow(s => ({
      loading: s.loading,
      getApiNodeDetail: s.getData,
    })),
  );

  const indentifier = getApiNodeIdentifier(
    form.initialValues?.inputs?.apiParam || [],
  );

  const apiDetail = getApiNodeDetail(indentifier);
  const inputsDef = apiDetail?.inputs ?? [];

  const readonly = useReadonly();
  const batchMode = useWatch<string>(BATCH_MODE_PATH);
  const outputs = useWatch<ViewVariableTreeNode[] | undefined>('outputs');

  const schemaOutputMetas = useMemo(
    () => extractSchemaOutputMetas(apiDetail),
    [apiDetail],
  );

  useEffect(() => {
    if (readonly || loading || !apiDetail || !schemaOutputMetas.length) {
      return;
    }
    const latestFormOutputs = (
      form.getValueIn ? form.getValueIn('outputs') : undefined
    ) as ViewVariableTreeNode[] | undefined;
    const currentOutputs = Array.isArray(latestFormOutputs)
      ? latestFormOutputs
      : Array.isArray(outputs)
        ? outputs
        : [];
    const isBatchMode = batchMode === BatchMode.Batch;
    const batchWrapperName = variableUtils.DEFAULT_OUTPUT_NAME[BatchMode.Batch];
    const isBatchWrapped =
      isBatchMode &&
      currentOutputs.length > 0 &&
      currentOutputs[0]?.type === ViewVariableType.ArrayObject &&
      currentOutputs[0]?.name === batchWrapperName &&
      Array.isArray(currentOutputs[0]?.children);
    const targetList = isBatchWrapped
      ? currentOutputs[0].children || []
      : currentOutputs;

    const existingNames = new Set(
      targetList.map(item => item?.name).filter(Boolean),
    );
    const missingMetas: ViewVariableTreeNode[] = [];
    const addedNames = new Set<string>();
    schemaOutputMetas.forEach(meta => {
      if (
        meta?.name &&
        !existingNames.has(meta.name) &&
        !addedNames.has(meta.name)
      ) {
        addedNames.add(meta.name);
        missingMetas.push({ ...meta, key: meta.key || nanoid() });
      }
    });

    if (!missingMetas.length) {
      return;
    }

    let nextOutputs: ViewVariableTreeNode[];
    if (isBatchWrapped) {
      nextOutputs = [
        {
          ...currentOutputs[0],
          children: [...targetList, ...missingMetas],
        },
        ...currentOutputs.slice(1),
      ];
    } else if (isBatchMode) {
      nextOutputs = [
        {
          key: nanoid(),
          type: ViewVariableType.ArrayObject,
          name: variableUtils.DEFAULT_OUTPUT_NAME[BatchMode.Batch],
          children: [...targetList, ...missingMetas],
        },
      ];
    } else {
      nextOutputs = [...targetList, ...missingMetas];
    }

    try {
      form.setValueIn('outputs', nextOutputs);
    } catch {
      // Form may be disposing during node switch
    }
  }, [
    apiDetail,
    batchMode,
    form,
    loading,
    outputs,
    readonly,
    schemaOutputMetas,
  ]);

  if (loading) {
    return null;
  }

  return (
    <NodeConfigForm
      extraOperation={<PluginLink identifier={indentifier} />}
      batchModePath={BATCH_MODE_PATH}
    >
      <BatchModeField name={BATCH_MODE_PATH} />

      <Batch batchModeName={BATCH_MODE_PATH} name={'inputs.batch'} />

      <InputsKVField
        name={INPUT_PARAMS_PATH}
        inputsDef={inputsDef}
        hasFeedback={false}
      />

      <div className="relative node-v2-outputs">
        <OutputsField
          title={I18n.t('workflow_detail_node_output')}
          tooltip={I18n.t('node_http_response_data')}
          id="plugin-node-outputs"
          name="outputs"
          batchMode={batchMode}
          topLevelReadonly={true}
          customReadonly
        />

        <ViewExample
          inputs={inputsDef}
          debugExample={apiDetail?.debug_example}
        />
      </div>
    </NodeConfigForm>
  );
};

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

import { get, isEmpty, omit } from 'lodash-es';
import { PublicScopeProvider } from '@newcoze-workflow/variable';
import { ViewVariableType } from '@newcoze-workflow/nodes';
import {
  BlockInput,
  type InputValueDTO,
  type ValueExpression,
  ValueExpressionType,
} from '@newcoze-workflow/base';
import { I18n, tr } from '@newcoze-arch/i18n';
import {
  Field,
  FieldArray,
  type FieldArrayRenderProps,
  type FieldRenderProps,
  type FormMetaV2,
  type FormRenderProps,
  nanoid,
  ValidateTrigger,
} from '@flowgram-adapter/free-layout-editor';
import { IconCozMinus, IconCozPlus } from '@coze-arch/coze-design/icons';
import { IconButton, Select } from '@coze-arch/coze-design';

import { type IModelValue } from '@/typing';
import { WorkflowModelsService } from '@/services';
import { provideNodeOutputVariablesEffect } from '@/nodes-v2/materials/provide-node-output-variables';
import { nodeMetaValidate } from '@/nodes-v2/materials/node-meta-validate';
import { fireNodeTitleChange } from '@/nodes-v2/materials/fire-node-title-change';
import { createValueExpressionInputValidate } from '@/nodes-v2/materials/create-value-expression-input-validate';
import {
  getDefaultLLMParams,
  modelItemToBlockInput,
  reviseLLMParamPair,
} from '@/nodes-v2/llm/utils';
import { UserPrompt } from '@/nodes-v2/llm/user-prompt';
import { SystemPrompt } from '@/nodes-v2/llm/system-prompt';
import { ChatHistory } from '@/nodes-v2/llm/chat-history';
import { useReadonly } from '@/nodes-v2/hooks/use-readonly';
import { ValueExpressionInput } from '@/nodes-v2/components/value-expression-input';
import { SettingOnError } from '@/nodes-v2/components/setting-on-error';
import { Outputs } from '@/nodes-v2/components/outputs';
import NodeMeta from '@/nodes-v2/components/node-meta';
import { createNodeInputNameValidate } from '@/nodes-v2/components/node-input-name/validate';
import { NodeInputName } from '@/nodes-v2/components/node-input-name';
import { FormItemFeedback } from '@/nodes-v2/components/form-item-feedback';
import { useGetWorkflowMode } from '@/hooks';
import { FormCard } from '@/form-extensions/components/form-card';
import { ColumnsTitleWithAction } from '@/form-extensions/components/columns-title-with-action';
import { ModelSelect } from '@/components/model-select';

import { type AgentFormData, type AgentParamDTO } from './types';
import { AgentResourcesPanel } from './agent-resources-panel';
import { AgentControlPanel } from './agent-control-panel';

const DEFAULT_CHAT_ROUND = 3;

const Render = ({ form }: FormRenderProps<AgentFormData>) => {
  const readonly = useReadonly();
  const { isChatflow } = useGetWorkflowMode();

  return (
    <PublicScopeProvider>
      <>
        <NodeMeta deps={['outputs']} outputsPath={'outputs'} />

        {/* 1. Chat Model */}
        <Field name={'model'}>
          {({ field }: FieldRenderProps<IModelValue | undefined>) => (
            <FormCard
              header={tr('模型分组', 'Model Group')}
              tooltip={tr(
                '选择驱动 Agent 自主拆解步骤与多轮工具调用的模型分组（线上遇到限流或故障时按分组主备自动接力）',
                'Select the Model Group powering autonomous step planning and multi-turn tool calls (with automatic primary/backup failover)',
              )}
            >
              <ModelSelect {...field} readonly={readonly} />
            </FormCard>
          )}
        </Field>

        {/* 2. Input Variables */}
        <FieldArray
          name={'$$input_decorator$$.inputParameters'}
          defaultValue={[
            { name: 'task', input: { type: ValueExpressionType.REF } },
          ]}
        >
          {({
            field,
          }: FieldArrayRenderProps<{
            name: string;
            input: { type: ValueExpressionType };
          }>) => (
            <FormCard
              header={I18n.t('workflow_detail_node_parameter_input')}
              tooltip={tr(
                '传入给 Agent 角色设定与任务指令引用的业务上下文变量（在提示词中通过 {{变量名}} 引用）',
                'Context variables passed into the Agent system and task prompts (referenced via {{variable_name}})',
              )}
            >
              <ColumnsTitleWithAction
                columns={[
                  {
                    title: I18n.t('workflow_detail_variable_input_name'),
                    style: { flex: 2 },
                  },
                  {
                    title: I18n.t('workflow_detail_variable_input_value'),
                    style: { flex: 3 },
                  },
                ]}
                readonly={readonly}
                actionButton={
                  <IconButton
                    color="highlight"
                    size="small"
                    theme="borderless"
                    icon={<IconCozPlus />}
                    onClick={() => {
                      field.append({
                        name: '',
                        input: { type: ValueExpressionType.REF },
                      });
                    }}
                  />
                }
              />
              {field.map((child, index) => (
                <div
                  key={child.key}
                  className="flex items-start gap-[4px] mb-[6px]"
                >
                  <div style={{ flex: 2 }}>
                    <Field<string> name={`${child.name}.name`}>
                      {({
                        field: childField,
                        fieldState: childState,
                      }: FieldRenderProps<string>) => (
                        <>
                          <NodeInputName
                            {...childField}
                            inputParameters={field.value}
                            isError={Boolean(childState?.errors?.length)}
                          />
                          <FormItemFeedback errors={childState?.errors} />
                        </>
                      )}
                    </Field>
                  </div>
                  <div style={{ flex: 3 }}>
                    <Field<ValueExpression> name={`${child.name}.input`}>
                      {({
                        field: childField,
                        fieldState: childState,
                      }: FieldRenderProps<ValueExpression>) => (
                        <>
                          <ValueExpressionInput
                            {...childField}
                            isError={Boolean(childState?.errors?.length)}
                          />
                          <FormItemFeedback errors={childState?.errors} />
                        </>
                      )}
                    </Field>
                  </div>
                  {!readonly && (field.value?.length ?? 0) > 1 ? (
                    <IconButton
                      size="small"
                      theme="borderless"
                      icon={<IconCozMinus />}
                      onClick={() => field.delete(index)}
                    />
                  ) : null}
                </div>
              ))}
            </FormCard>
          )}
        </FieldArray>

        {isChatflow ? (
          <Field name="$$input_decorator$$.chatHistorySetting">
            {({
              field,
            }: FieldRenderProps<{
              enableChatHistory?: boolean;
              chatHistoryRound?: number;
            }>) => <ChatHistory {...field} readonly={readonly} />}
          </Field>
        ) : null}

        {/* 3. Task Goal & Role Prompt */}
        <Field
          name="$$prompt_decorator$$.systemPrompt"
          deps={['$$input_decorator$$.inputParameters']}
        >
          {({ field }: FieldRenderProps<string>) => (
            <SystemPrompt
              {...field}
              readonly={readonly}
              inputParameters={form.getValueIn(
                '$$input_decorator$$.inputParameters',
              )}
            />
          )}
        </Field>
        <Field
          name="$$prompt_decorator$$.taskPrompt"
          deps={['$$input_decorator$$.inputParameters', 'model']}
        >
          {({ field, fieldState }: FieldRenderProps<string>) => (
            <UserPrompt field={field} fieldState={fieldState} />
          )}
        </Field>

        {/* 4. Bound Resources: Skills, Tools, Knowledge */}
        <Field name="agentParam">
          {({ field }: FieldRenderProps<AgentParamDTO>) => (
            <>
              <AgentResourcesPanel
                value={field.value}
                readonly={readonly}
                onChange={next => field.onChange(next)}
              />
              <AgentControlPanel
                value={field.value?.control}
                readonly={readonly}
                onChange={ctrl =>
                  field.onChange({ ...(field.value ?? {}), control: ctrl })
                }
              />
              <FormCard
                header={tr('输出格式', 'Output Format')}
                defaultExpand={false}
              >
                <Select
                  size="small"
                  className="w-full"
                  disabled={readonly}
                  value={field.value?.output_format ?? 'text'}
                  onChange={v =>
                    field.onChange({
                      ...(field.value ?? {}),
                      output_format: v as 'text' | 'markdown' | 'json',
                    })
                  }
                  optionList={[
                    { label: tr('纯文本 (Text)', 'Plain Text'), value: 'text' },
                    { label: 'Markdown', value: 'markdown' },
                    {
                      label: tr(
                        '结构化 JSON（便于后续节点或 SDK 解析）',
                        'Structured JSON (for downstream / SDK parsing)',
                      ),
                      value: 'json',
                    },
                  ]}
                />
              </FormCard>
            </>
          )}
        </Field>

        {/* 5. Outputs & Error Handling */}
        <Field name="outputs">
          {({
            field,
            fieldState,
          }: FieldRenderProps<AgentFormData['outputs']>) => (
            <Outputs
              id={form.initialValues?.nodeMeta?.title || 'agent-outputs'}
              value={field.value}
              onChange={field.onChange}
              readonly={readonly}
              errors={fieldState?.errors}
              withDescription
            />
          )}
        </Field>

        <SettingOnError />
      </>
    </PublicScopeProvider>
  );
};

export const AGENT_FORM_META: FormMetaV2<AgentFormData> = {
  render: props => <Render {...props} />,
  validateTrigger: ValidateTrigger.onChange,
  validate: {
    nodeMeta: nodeMetaValidate,
    '$$input_decorator$$.inputParameters.*.name': createNodeInputNameValidate(
      {},
    ),
    '$$input_decorator$$.inputParameters.*.input':
      createValueExpressionInputValidate({ required: true }),
  },
  effect: {
    nodeMeta: fireNodeTitleChange,
    outputs: provideNodeOutputVariablesEffect,
  },
  formatOnInit(value, context) {
    const { node } = context;
    const modelsService = node.getService<WorkflowModelsService>(
      WorkflowModelsService,
    );
    const models = modelsService.getModels();
    let llmParam = get(value, 'inputs.llmParam') as InputValueDTO[] | undefined;
    if (!llmParam || !Array.isArray(llmParam) || llmParam.length === 0) {
      llmParam = getDefaultLLMParams(models);
    }

    const model: Record<string, unknown> = {};
    llmParam.forEach((d: InputValueDTO) => {
      const [k, v] = reviseLLMParamPair(d);
      model[k] = v;
    });
    const fallbackPrompt = (model.prompt as string) || '';
    const fallbackSysPrompt = (model.systemPrompt as string) || '';
    delete model.prompt;
    delete model.systemPrompt;
    delete model.enableChatHistory;

    const agentParam = (get(value, 'inputs.agentParam') || {}) as AgentParamDTO;
    const inputParameters = get(value, 'inputs.inputParameters');
    const outputs = get(value, 'outputs');

    return {
      nodeMeta: value?.nodeMeta,
      model: omit(model, ['chatHistoryRound']) as unknown as IModelValue,
      $$input_decorator$$: {
        inputParameters:
          !inputParameters || inputParameters.length === 0
            ? [{ name: 'task', input: { type: ValueExpressionType.REF } }]
            : inputParameters,
        chatHistorySetting: {
          enableChatHistory:
            get(
              llmParam.find(item => item.name === 'enableChatHistory'),
              'input.value.content',
            ) || false,
          chatHistoryRound: Number(
            get(
              llmParam.find(item => item.name === 'chatHistoryRound'),
              'input.value.content',
              DEFAULT_CHAT_ROUND,
            ),
          ),
        },
      },
      $$prompt_decorator$$: {
        systemPrompt: agentParam.system_prompt ?? fallbackSysPrompt,
        taskPrompt: agentParam.task_prompt ?? fallbackPrompt,
      },
      agentParam: {
        output_format: agentParam.output_format ?? 'text',
        skills: agentParam.skills ?? [],
        mcp_tools: agentParam.mcp_tools ?? [],
        knowledge_list: agentParam.knowledge_list ?? [],
        knowledge_setting: agentParam.knowledge_setting,
        control: {
          max_iterations: 10,
          timeout_ms: 120000,
          max_total_tokens: 0,
          tool_permission_mode: 'allow_all',
          approval_policy: 'sensitive_only',
          on_max_iterations: 'force_summary',
          ...agentParam.control,
        },
      },
      outputs: isEmpty(outputs)
        ? [{ name: 'output', type: ViewVariableType.String, key: nanoid() }]
        : outputs,
    };
  },
  formatOnSubmit(value, context) {
    const { node, playgroundContext } = context;
    const { globalState } = playgroundContext;
    const models = node
      .getService<WorkflowModelsService>(WorkflowModelsService)
      .getModels();
    const modelMeta = models.find(m => m.model_type === value.model?.modelType);
    const llmParam = modelItemToBlockInput(value.model, modelMeta);

    const enableChatHistory = BlockInput.createBoolean(
      'enableChatHistory',
      globalState.isChatflow
        ? Boolean(
            get(
              value,
              '$$input_decorator$$.chatHistorySetting.enableChatHistory',
            ),
          )
        : false,
    );
    const chatHistoryRound = BlockInput.createInteger(
      'chatHistoryRound',
      get(
        value,
        '$$input_decorator$$.chatHistorySetting.chatHistoryRound',
        DEFAULT_CHAT_ROUND,
      ),
    );
    const systemPrompt = value.$$prompt_decorator$$?.systemPrompt ?? '';
    const taskPrompt = value.$$prompt_decorator$$?.taskPrompt ?? '';
    llmParam.push(
      BlockInput.createString('systemPrompt', systemPrompt),
      BlockInput.createString('prompt', taskPrompt),
      enableChatHistory,
      chatHistoryRound,
    );

    const agentParam: AgentParamDTO = {
      ...(value.agentParam ?? {}),
      system_prompt: systemPrompt,
      task_prompt: taskPrompt,
    };

    return {
      nodeMeta: value.nodeMeta,
      inputs: {
        inputParameters: get(value, '$$input_decorator$$.inputParameters'),
        llmParam,
        agentParam,
      },
      outputs: value.outputs,
    };
  },
};

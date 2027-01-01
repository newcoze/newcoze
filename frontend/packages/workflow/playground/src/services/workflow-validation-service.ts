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

import { createWithEqualityFn } from 'zustand/traditional';
import { shallow } from 'zustand/shallow';
import { inject, injectable } from 'inversify';
import {
  FlowNodeFormData,
  getNodeError,
} from '@flowgram-adapter/free-layout-editor';
import {
  WorkflowDocument,
  type WorkflowNodeMeta,
  type WorkflowNodeEntity,
  WorkflowNodePortsData,
  type WorkflowPortEntity,
  WorkflowNodeLinesData,
} from '@flowgram-adapter/free-layout-editor';
import { GlobalVariableService } from '@newcoze-workflow/variable';
import { SETTING_ON_ERROR_PORT } from '@newcoze-workflow/nodes';
import {
  type ValidationService,
  type ValidationState,
  type ValidateErrorMap,
  type ValidateError,
  type ValidateResult,
  type WorkflowValidateErrorMap,
} from '@newcoze-workflow/base/services';
import { workflowApi, StandardNodeType } from '@newcoze-workflow/base';
import { I18n, type I18nKeysNoOptionsType } from '@newcoze-arch/i18n';
import { Toast } from '@coze-arch/coze-design';
import {
  ValidateErrorType,
  type ValidateTreeRequest,
  type ValidateErrorData,
  type ValidateTreeInfo,
} from '@newcoze-arch/bot-api/workflow_api';

import { WorkflowGlobalStateEntity } from '../entities';

const createStore = () =>
  createWithEqualityFn<ValidationState>(
    () => ({
      errors: {},
      errorsV2: {},
      validating: false,
    }),
    shallow,
  );

const isLineError = (data: ValidateErrorData) =>
  data.type === ValidateErrorType.BotConcurrentPathErr ||
  data.type === ValidateErrorType.BotValidatePathErr;
const formatSchemaError2ValidateError = (
  data?: ValidateErrorData[],
): ValidateErrorMap => {
  const map: ValidateErrorMap = {};
  if (!data) {
    return map;
  }

  data.forEach(item => {
    const { node_error, path_error } = item;
    const isLine = isLineError(item);
    const nodeId = (isLine ? path_error?.start : node_error?.node_id) || '';
    const targetNodeId = isLine ? path_error?.end : undefined;
    const errorType = isLine ? 'line' : 'node';
    const error: ValidateError = {
      nodeId,
      targetNodeId,
      errorType,
      errorInfo:
        item.message ||
        (item as unknown as { msg?: string })?.msg ||
        I18n.t(
          'workflow_validation_failed_check_node' as I18nKeysNoOptionsType,
          {},
          '工作流校验未通过，请检查节点配置',
        ),
      errorLevel: 'error',
    };
    const errors = map[nodeId] || [];
    errors.push(error);
    map[nodeId] = errors;
  });

  return map;
};
type NormalizedValidateTreeInfo = Omit<
  ValidateTreeInfo,
  'workflow_id' | 'errors'
> & {
  workflow_id: string;
  errors: ValidateErrorData[];
};

const normalizeValidateTreeErrors = (
  data: unknown,
  fallbackWorkflowId: string,
): NormalizedValidateTreeInfo[] => {
  if (!Array.isArray(data) || !data.length) {
    return [];
  }
  const normalized: NormalizedValidateTreeInfo[] = [];
  data.forEach(raw => {
    if (!raw || typeof raw !== 'object') {
      if (typeof raw === 'string' && raw) {
        normalized.push({
          workflow_id: fallbackWorkflowId,
          errors: [{ message: raw } as ValidateErrorData],
        });
      }
      return;
    }
    const item = raw as ValidateTreeInfo & Partial<ValidateErrorData>;
    if (Array.isArray(item.errors)) {
      if (item.errors.length) {
        const { workflow_id, errors, ...rest } = item;
        normalized.push({
          ...rest,
          workflow_id: workflow_id || fallbackWorkflowId,
          errors,
        });
      }
      return;
    }
    if (item.message || item.node_error || item.path_error) {
      normalized.push({
        workflow_id:
          (item as unknown as { workflow_id?: string }).workflow_id ||
          fallbackWorkflowId,
        errors: [item as ValidateErrorData],
      });
    }
  });
  return normalized;
};

const formatSchemaError2WorkflowError = (
  normalized: NormalizedValidateTreeInfo[],
) => {
  const map: WorkflowValidateErrorMap = {};
  normalized.forEach(({ errors, workflow_id, ...rest }) => {
    if (!errors?.length) {
      return;
    }
    const nextNodeErrors = formatSchemaError2ValidateError(errors);
    const existing = map[workflow_id];
    if (!existing) {
      map[workflow_id] = {
        ...rest,
        workflowId: workflow_id,
        errors: nextNodeErrors,
      } as WorkflowValidateErrorMap[string];
    } else {
      Object.entries(rest).forEach(([key, value]) => {
        if (
          value !== undefined &&
          (existing as unknown as Record<string, unknown>)[key] === undefined
        ) {
          (existing as unknown as Record<string, unknown>)[key] = value;
        }
      });
      Object.entries(nextNodeErrors).forEach(([nodeId, list]) => {
        existing.errors[nodeId] = [...(existing.errors[nodeId] || []), ...list];
      });
    }
  });
  return map;
};

/**
 * Workflow Execution Status Validation Service
 */
@injectable()
export class WorkflowValidationService implements ValidationService {
  @inject(WorkflowDocument) private readonly document: WorkflowDocument;
  @inject(WorkflowGlobalStateEntity)
  readonly globalState: WorkflowGlobalStateEntity;
  @inject(GlobalVariableService)
  private readonly globalVariable: GlobalVariableService;

  store = createStore();

  /** Verified node */
  public validatedNodeMap: Record<string, boolean> = {};

  /** Clear Verified Node State */
  public clearValidatedNodeMap() {
    this.validatedNodeMap = {};
  }

  /** check node */
  public async validateNode(node: WorkflowNodeEntity): Promise<ValidateResult> {
    const nodeErrorResult = this.validateNodeError(node);
    const formValidateResult = await this.validateForm(node);
    const subCanvasPortValidateResult = this.validateSubCanvasPort(node);
    const settingOnErrorResult = this.validateSettingOnErrorPort(node);

    const validateResults = [
      nodeErrorResult,
      formValidateResult,
      subCanvasPortValidateResult,
      settingOnErrorResult,
    ].filter(Boolean) as ValidateResult[];

    return this.mergeValidateResult(...validateResults);
  }

  /** validation workflow */
  public async validateWorkflow(): Promise<ValidateResult> {
    const nodes = this.document.getAssociatedNodes();
    const results: ValidateResult[] = await Promise.all(
      nodes.map(this.validateNode.bind(this)),
    );
    return this.mergeValidateResult(...results);
  }

  /** merge validation result */
  private mergeValidateResult(...result: ValidateResult[]): ValidateResult {
    const hasError = result.some(item => item.hasError);

    const nodeErrorMap = result.reduce<ValidateErrorMap>(
      (errorMap, nodeValidateResult) => {
        if (!nodeValidateResult.hasError) {
          return errorMap;
        }
        Object.entries(nodeValidateResult.nodeErrorMap).forEach(
          ([nodeId, nodeErrors]) => {
            errorMap[nodeId] = errorMap[nodeId] ?? [];
            errorMap[nodeId].push(...nodeErrors);
          },
        );
        return errorMap;
      },
      {},
    );

    return {
      hasError,
      nodeErrorMap,
    };
  }

  /** check node error */
  private validateNodeError(
    node: WorkflowNodeEntity,
  ): ValidateResult | undefined {
    const invalidError = getNodeError(node);
    if (!invalidError) {
      return;
    }
    return {
      hasError: true,
      nodeErrorMap: {
        [node.id]: [
          {
            errorInfo: invalidError.message,
            errorLevel: 'error',
            errorType: 'node',
            nodeId: node.id,
          },
        ],
      },
    };
  }

  /** Verify Node Form */
  private async validateForm(
    node: WorkflowNodeEntity,
  ): Promise<ValidateResult | undefined> {
    const invalidError = getNodeError(node);
    const formData = node?.getData<FlowNodeFormData>(FlowNodeFormData);

    if (invalidError || !formData.formModel.initialized) {
      return;
    }

    // Node Form Validation
    const feedbacks = await formData.formModel.validateWithFeedbacks();
    const nodeFormError = feedbacks
      .filter(
        feedback =>
          feedback.feedbackStatus === 'warning' ||
          feedback.feedbackStatus === 'error',
      )
      .map(feedback => {
        let feedbackText = feedback.feedbackText || '';
        // The output feedbacks need to be parsed, and there is no good way to judge different feedbacks for the time being.
        try {
          const parsedError = JSON.parse(feedbackText);
          const { issues, name } = parsedError;
          if (name === 'ZodError' && issues?.[0]?.message) {
            feedbackText = issues?.[0].message;
          }
        } catch {
          // Fallback to original feedbackText when not valid JSON
        }
        return {
          errorInfo: feedbackText,
          errorLevel: feedback.feedbackStatus,
          errorType: 'node',
          nodeId: node.id,
        };
      }) as ValidateError[];
    const hasError = !!nodeFormError.length;

    this.validatedNodeMap[node.id] = true;

    const formValidateResult: ValidateResult = {
      hasError,
      nodeErrorMap: {
        [node.id]: nodeFormError,
      },
    };

    return formValidateResult;
  }

  /** check subcanvas port */
  private validateSubCanvasPort(
    node: WorkflowNodeEntity,
  ): ValidateResult | undefined {
    const nodeMeta = node.getNodeMeta<WorkflowNodeMeta>();
    const subCanvas = nodeMeta.subCanvas?.(node);
    if (!subCanvas || !subCanvas.isCanvas) {
      return;
    }
    const { parentNode, canvasNode } = subCanvas;
    const portsData = node.getData<WorkflowNodePortsData>(
      WorkflowNodePortsData,
    );
    const { allPorts: ports } = portsData;
    const inputPort = ports.find(port =>
      String(port.portID).endsWith('function-inline-output'),
    );
    const outputPort = ports.find(port =>
      String(port.portID).endsWith('function-inline-input'),
    );
    if (!inputPort || !outputPort) {
      return;
    }
    const isInputPortEmpty = inputPort.allLines.length === 0;
    const isOutputPortEmpty = outputPort.allLines.length === 0;
    const errors: ValidateError[] = [];
    if (isInputPortEmpty) {
      const errorMessage =
        parentNode.flowNodeType === StandardNodeType.Loop
          ? I18n.t('workflow_testrun_check list_loopbody_start_unconnect')
          : I18n.t('workflow_testrun_check list_batchbody_start_unconnect');
      errors.push({
        errorInfo: errorMessage,
        errorLevel: 'error',
        errorType: 'node',
        nodeId: node.id,
      });
      (
        inputPort as WorkflowPortEntity & {
          errorMessage?: string;
        }
      ).errorMessage = errorMessage;
      inputPort.hasError = true;
    } else {
      inputPort.hasError = false;
    }
    // All leaf nodes are end nodes
    const isAllLeafEnds = canvasNode.collapsedChildren
      .filter(
        childNode =>
          childNode.getData(WorkflowNodeLinesData).outputNodes.length === 0,
      )
      .every(childNode => childNode.getNodeMeta().isNodeEnd);
    if (isOutputPortEmpty && !isAllLeafEnds) {
      const errorMessage =
        parentNode.flowNodeType === StandardNodeType.Loop
          ? I18n.t('workflow_testrun_check list_loopbody_end_unconnect')
          : I18n.t('workflow_testrun_check list_batchbody_end_unconnect');
      errors.push({
        errorInfo: errorMessage,
        errorLevel: 'error',
        errorType: 'node',
        nodeId: node.id,
      });
      (
        outputPort as WorkflowPortEntity & {
          errorMessage?: string;
        }
      ).errorMessage = errorMessage;
      outputPort.hasError = true;
    } else {
      outputPort.hasError = false;
    }
    return {
      hasError: !!errors.length,
      nodeErrorMap: {
        [node.id]: errors,
      },
    };
  }

  /**
   * check exception setting port
   */
  private validateSettingOnErrorPort(
    node: WorkflowNodeEntity,
  ): ValidateResult | undefined {
    const portsData = node.getData<WorkflowNodePortsData>(
      WorkflowNodePortsData,
    );
    const { allPorts: ports } = portsData;
    const settingOnErrorPort = ports.find(
      port => String(port.portID) === SETTING_ON_ERROR_PORT,
    );

    if (!settingOnErrorPort) {
      return;
    }
    const isSettingOnErrorEmpty = settingOnErrorPort.allLines.length === 0;
    const errors: ValidateError[] = [];
    if (isSettingOnErrorEmpty) {
      const errorMessage = I18n.t(
        'workflow_250407_214',
        undefined,
        '需要完善节点的异常处理流程',
      );
      errors.push({
        errorInfo: errorMessage,
        errorLevel: 'error',
        errorType: 'node',
        nodeId: node.id,
      });
      (
        settingOnErrorPort as WorkflowPortEntity & {
          errorMessage?: string;
        }
      ).errorMessage = errorMessage;
      settingOnErrorPort.hasError = true;
    } else {
      settingOnErrorPort.hasError = false;
    }

    return {
      hasError: !!errors.length,
      nodeErrorMap: {
        [node.id]: errors,
      },
    };
  }

  /** Validation canvas schema */
  public async validateSchema() {
    const json = await this.document.toJSON();
    const params =
      this.globalVariable.state.type === 'project'
        ? {
            bind_project_id: this.globalVariable.state.id,
          }
        : {
            bind_bot_id: this.globalVariable.state.id,
          };
    const { data } = await workflowApi.ValidateSchema({
      schema: JSON.stringify(json),
      ...params,
    });
    const hasError = !!data?.length;
    const nodeErrorMap = formatSchemaError2ValidateError(data);

    return {
      hasError,
      nodeErrorMap,
    };
  }

  private lastValidateApiToastAt = 0;

  private toastValidateApiError(msg: string) {
    const now = Date.now();
    if (now - this.lastValidateApiToastAt > 3000) {
      this.lastValidateApiToastAt = now;
      Toast.error(msg);
    }
  }

  /** New validation canvas schema */
  public async validateSchemaV2() {
    const params: ValidateTreeRequest = {
      workflow_id: this.globalState.workflowId,
    };
    if (this.globalVariable.state.type === 'project') {
      params.bind_project_id = this.globalVariable.state.id;
    } else {
      params.bind_bot_id = this.globalVariable.state.id;
    }
    try {
      const json = await this.document.toJSON();
      const resp = await workflowApi.ValidateTree({
        schema: JSON.stringify(json),
        ...params,
      });
      const respCode = (resp as unknown as { code?: number })?.code;
      if (typeof respCode === 'number' && respCode !== 0) {
        const errMsg =
          (resp as unknown as { msg?: string })?.msg ||
          I18n.t(
            'workflow_validation_api_error' as I18nKeysNoOptionsType,
            { code: respCode },
            `工作流校验接口返回错误 (code: ${respCode})`,
          );
        this.toastValidateApiError(errMsg);
        return { hasError: true, errors: {} };
      }

      const data = resp?.data;
      const normalized = normalizeValidateTreeErrors(
        data,
        this.globalState.workflowId || '0',
      );
      const errors = formatSchemaError2WorkflowError(normalized);
      const hasError = Object.values(errors).some(workflowErrors =>
        Object.values(workflowErrors.errors || {}).some(
          list => Array.isArray(list) && list.length > 0,
        ),
      );

      return {
        hasError,
        errors,
      };
    } catch (error) {
      const err = error as { msg?: string; message?: string } | null;
      const errMsg =
        err?.msg ||
        err?.message ||
        I18n.t(
          'workflow_validation_request_failed' as I18nKeysNoOptionsType,
          {},
          '工作流校验请求失败，请稍后重试',
        );
      this.toastValidateApiError(errMsg);
      return { hasError: true, errors: {} };
    }
  }

  getErrors(id: string) {
    return this.store.getState().errors[id] || [];
  }
  setErrors(errors: ValidateErrorMap, force?: boolean) {
    const prev = this.store.getState().errors;
    const next = force ? errors : { ...prev, ...errors };
    this.store.setState({
      errors: next,
    });
  }
  clearErrors() {
    this.store.setState({ errors: {}, errorsV2: {} });
  }

  setErrorsV2(errors: WorkflowValidateErrorMap) {
    this.store.setState({
      errorsV2: errors,
    });
  }
  isLineError(fromId: string, toId?: string) {
    const errors = this.store.getState().errorsV2;
    /** Find only line errors for this workflow */
    const myErrors = errors[this.globalState.workflowId]?.errors;
    if (!myErrors) {
      return false;
    }
    const nodeErrors = myErrors[fromId] || [];
    const lineError = nodeErrors.find(
      error => error.errorType === 'line' && error.targetNodeId === toId,
    );
    return !!lineError;
  }

  /** Non-responsive, use with caution */
  get validating() {
    return this.store.getState().validating;
  }
  set validating(value: boolean) {
    this.store.setState({
      validating: value,
    });
  }
}

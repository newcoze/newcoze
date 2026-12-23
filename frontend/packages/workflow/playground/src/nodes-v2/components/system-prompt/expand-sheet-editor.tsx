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

import { type FC, useMemo } from 'react';

import { useGlobalVariableServiceState } from '@newcoze-workflow/variable';
import {
  NLPromptButton,
  NLPromptModal,
  NlPromptAction,
  NlPromptShortcut,
} from '@newcoze-workflow/resources-adapter';
import { type ExpressionEditorTreeNode } from '@newcoze-workflow/components';
import { useNodeTestId } from '@newcoze-workflow/base';
import { type EditorAPI, useEditor } from '@newcoze-common/prompt-kit-base/editor';
import {
  ContentSearchPopover,
  type ContentSearchPopoverProps,
} from '@newcoze-common/editor-plugins/library-variable-insert';
import {
  type ILibraryItem,
  LibraryBlockWidget,
} from '@newcoze-common/editor-plugins/library-insert';
import { InputSlotWidget } from '@newcoze-common/editor-plugins/input-slot';
import {
  Completion,
  Validation,
  HighlightExpressionOnActive,
} from '@newcoze-common/editor-plugins/expression';
import { InsertInputSlotAction } from '@newcoze-common/editor-plugins/actions';
import { ActionBar } from '@newcoze-common/editor-plugins/action-bar';
import { I18n } from '@newcoze-arch/i18n';
import { IconCozCrossFill } from '@coze-arch/coze-design/icons';
import { IconButton } from '@coze-arch/coze-design';

import { focusToAnchor } from '@/nodes-v2/components/system-prompt/utils';
import { useNodeFormPanelState } from '@/hooks/use-node-side-sheet-store';
import { useGlobalState } from '@/hooks';
import { useLLMPromptHistory } from '@/form-extensions/hooks';
import { useTestRunResult } from '@/components/test-run/img-log/use-test-run-result';
import { ExpandEditorContainer } from '@/components/editor-container';

import { useVariableTree } from '../expression-editor/hooks';
import { type ExpressionEditorProps } from '../expression-editor';
import { useLibrariesStore } from './use-libraries-store';
import { SystemPromptEditor } from './system-prompt-editor';

import styles from './index.module.less';
interface ExpandSheetEditorProps
  extends ExpressionEditorProps,
    ContentSearchPopoverProps {
  readonly?: boolean;
  onAddLibrary?: (library: ILibraryItem) => void;
}

export const ExpandSheetEditor: FC<ExpandSheetEditorProps> = props => {
  const { getNodeSetterId } = useNodeTestId();
  const dataTestID = getNodeSetterId(props.name);
  const editor = useEditor<EditorAPI>();
  const { id, type } = useGlobalVariableServiceState();

  const { libraries } = useLibrariesStore(state => ({
    libraries: state.libraries,
  }));

  const variableTree: ExpressionEditorTreeNode[] = useVariableTree();

  const { setFullscreenPanel } = useNodeFormPanelState();

  const {
    spaceId,
    info: { name = '', desc = '' },
  } = useGlobalState();
  const isHitLLMPromptSkills = true;

  const testRunResult = useTestRunResult();
  const contextHistory = useLLMPromptHistory(props?.value, testRunResult);

  const getConversationId = () => '';
  const getPromptContextInfo = useMemo(
    () => () => ({
      // No need to pass bot_id workflow scenario
      botId: '',
      name,
      description: desc,
      contextHistory,
    }),
    [name, desc, contextHistory],
  );

  return (
    <>
      <ExpandEditorContainer
        id={'system-prompt-expand-editor'}
        closeButton={
          <div className="flex items-center gap-[8px]">
            {/* will support soon */}
            {IS_OPEN_SOURCE ? null : (
              <NLPromptButton disabled={props?.readonly} onlyIcon />
            )}

            <IconButton
              onClick={() => setFullscreenPanel(null)}
              color="secondary"
              icon={<IconCozCrossFill color="#060709CC" />}
            />
          </div>
        }
        containerClassName="bg-[#FCFCFF]"
        headerClassName="bg-[#FCFCFF] text-[16px] leading-[22px] font-medium mb-[12px] !p-[20px]"
        editorTitle={
          <div className="flex items-center gap-[8px]">
            <div
              className="text-[16px] leading-[22px] font-medium"
              style={{
                color: 'var(--Fg-COZ-fg-plus, rgba(6, 7, 9, 0.96))',
              }}
            >
              {I18n.t('workflow_LLM_node_sp_title')}
            </div>
          </div>
        }
        contentClassName={styles['editor-content']}
        editorContent={
          <>
            <div className="relative w-full h-full pl-[8px] pr-[20px]">
              <SystemPromptEditor
                defaultValue={props?.value}
                onChange={props?.onChange}
                readonly={props?.readonly}
                placeholder={props?.placeholder as React.ReactNode}
                wrapperClassName={styles['prompt-editor']}
                wrapperStyle={{
                  height: '100%',
                }}
                dataTestID={dataTestID}
              />

              <InputSlotWidget mode="input" />
              <LibraryBlockWidget
                {...(isHitLLMPromptSkills
                  ? {
                      librarys: libraries,
                      disabledTooltips: props.readonly,
                    }
                  : {
                      librarys: [],
                      readonly: true,
                    })}
                spaceId={spaceId}
                projectId={type === 'project' ? id : undefined}
                onAddLibrary={props.onAddLibrary}
                onRename={pos => focusToAnchor(editor, pos)}
              />
              <NlPromptShortcut shortcutKey="/" />

              <HighlightExpressionOnActive />
              {isHitLLMPromptSkills ? (
                <ContentSearchPopover
                  variableTree={variableTree}
                  libraries={libraries}
                  readonly={props.readonly}
                  onInsert={pos => focusToAnchor(editor, pos)}
                />
              ) : (
                <Completion variableTree={variableTree} />
              )}

              <Validation variableTree={variableTree} />

              {!props?.readonly && (
                <ActionBar>
                  <NlPromptAction />
                  <InsertInputSlotAction />
                </ActionBar>
              )}
            </div>
            <NLPromptModal
              getConversationId={getConversationId}
              getPromptContextInfo={getPromptContextInfo}
            />
          </>
        }
      />
    </>
  );
};

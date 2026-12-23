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

import { type FC, useContext } from 'react';

import WorkflowModalContext from '../workflow-modal-context';
import { type WorkFlowModalModeProps } from '../type';
import { useWorkflowSearch } from '../hooks/use-workflow-search';

import styles from './index.module.less';

/**
 * The header of the workflow picker only carries the search box. The
 * condition filters live in the left navigation and there is no create entry
 * inside the picker.
 */
const WorkflowModalFilter: FC<WorkFlowModalModeProps> = () => {
  const context = useContext(WorkflowModalContext);
  const searchNode = useWorkflowSearch();

  if (!context) {
    return null;
  }

  return (
    <div className={`${styles.header} flex-1 min-w-0`}>
      <div className="flex items-center gap-[12px] flex-1 min-w-0 flex-wrap">
        {searchNode ? <div className="w-[220px]">{searchNode}</div> : null}
      </div>
    </div>
  );
};

export { WorkflowModalFilter };

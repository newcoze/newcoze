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

import { KNOWLEDGE_MAX_DOC_SIZE } from '@newcoze-data/knowledge-modal-base';
import { I18n } from '@newcoze-arch/i18n';
import { type Dataset } from '@newcoze-arch/bot-api/knowledge';

/**
 * Disable hints for handling default type datasets
 */
export const getDefaultFormatTooltip = (dataSetDetail: Dataset): string => {
  // @ts-expect-error -- linter-disable-autofix
  if (dataSetDetail?.doc_count >= KNOWLEDGE_MAX_DOC_SIZE) {
    return I18n.t('kl2_003');
  }

  if (dataSetDetail?.processing_file_id_list?.length) {
    return I18n.t('knowledge_add_content_processing_tips');
  }

  return '';
};

/**
 * Create prompt text when button is disabled
 * @param dataSetDetail - Dataset Details
 * @Returns prompt text
 */
export const createBtnDisableToolTip = (dataSetDetail: Dataset): string =>
  getDefaultFormatTooltip(dataSetDetail);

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

import { KnowledgeE2e } from '@newcoze-data/e2e';
import { I18n } from '@newcoze-arch/i18n';
import { formatBytes } from '@newcoze-arch/bot-utils';
import { type Dataset, type DocumentInfo, DocumentStatus } from '@newcoze-arch/bot-api/knowledge';
import { Space, Tag } from '@coze-arch/coze-design';

export interface HeaderTagProps {
  dataSetDetail: Dataset;
  docInfo?: DocumentInfo;
}
// eslint-disable-next-line complexity
export const HeaderTags = ({
  dataSetDetail,
  docInfo,
}: HeaderTagProps) => {
  return (
    <div className="flex pb-[4px]" data-testid={KnowledgeE2e.UnitDetailTags}>
      <Space spacing={4} className="[&_.semi-tag-content]:font-medium">
        {/* file size */}
        {dataSetDetail?.all_file_size ? (
          <Tag size="mini" color="primary">
            {formatBytes(parseInt(String(dataSetDetail.all_file_size)))}
          </Tag>
        ) : null}

        {/* doc count */}
        {!!dataSetDetail?.doc_count && (
          <Tag size="mini" color="primary">
            {I18n.t('kl2_009', {
              num: dataSetDetail?.doc_count ?? 0,
            })}
          </Tag>
        )}

        {/*  Do not display when no document is added */}
        {!!dataSetDetail?.doc_count && (
          <>
            {/* slice count  */}
            <Tag size="mini" color="primary">
              {I18n.t('datasets_segment_tag_segments', {
                num: dataSetDetail?.slice_count ?? 0,
              })}
            </Tag>
            {/* hit count  */}
            <Tag size="mini" color="primary">
              {I18n.t('datasets_segment_card_hit', {
                num: dataSetDetail?.hit_count,
              })}
            </Tag>
          </>
        )}

        {/* loading */}
        {Boolean(dataSetDetail?.processing_file_id_list) &&
          Boolean(dataSetDetail?.processing_file_id_list?.length) && (
            <Tag
              size="mini"
              color="blue"
              data-testid={KnowledgeE2e.UnitDetailTagsProcessing}
            >
              {I18n.t('datasets_segment_tag_processing')}
            </Tag>
          )}

        {docInfo?.status === DocumentStatus.Failed && (
          <Tag
            size="mini"
            color="red"
            data-testid={KnowledgeE2e.UnitDetailTagsFailed}
          >
            {docInfo?.status_descript || I18n.t('dataset_process_fail')}
          </Tag>
        )}
      </Space>
    </div>
  );
};

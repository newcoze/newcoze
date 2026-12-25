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

import { merge } from 'lodash-es';
import { type UnitItem } from '@newcoze-data/knowledge-resource-processor-core';
import { type CreateDocumentRequest, type DocumentBase, DocumentSource, type Review } from '@newcoze-arch/bot-api/knowledge';

import { convertFilterStrategyToParams } from '@/utils/convert-filter-strategy-to-params';
import { type CustomSegmentRule, type SegmentMode } from '@/types';
import { getCustomValues } from '@/features/knowledge-type/text/utils';
import {
  type LevelChunkStrategy,
  type PDFDocumentFilterValue,
} from '@/features/knowledge-type/text/interface';

export function filterTextList(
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
}


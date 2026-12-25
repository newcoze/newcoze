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

import { type UnitItem } from '@newcoze-data/knowledge-resource-processor-core';
import { type DocumentTaskInfo } from '@newcoze-arch/bot-api/memory';
import { type ChunkStrategy, ChunkType, DocumentSource } from '@newcoze-arch/bot-api/knowledge';

import {
  SegmentMode,
  SeperatorType,
  PreProcessRule,
  type CustomSegmentRule,
} from '@/types';

import { type LevelChunkStrategy } from './interface';

/**
 * 后端 hz 生成模型对 i64 字段统一带 `json:",string"` tag（避免 JS number 精度丢失），
 * hertz/sonic 绑定只接受字符串形式（数字会报 Mismatch type string with value number），
 * 因此这里把所有 i64 值转成字符串再下发。
 */
const toInt64 = (value?: number): string | undefined =>
  value === undefined || value === null ? undefined : String(value);

export const getCustomValues = (
  segmentMode: SegmentMode,
  segmentRule: CustomSegmentRule,
  levelChunkStrategy?: LevelChunkStrategy,
): ChunkStrategy => {
  if (segmentMode === SegmentMode.AUTO) {
    return {
      chunk_type: ChunkType.DefaultChunk,
    };
  }
  if (segmentMode === SegmentMode.LEVEL) {
    return {
      chunk_type: ChunkType.LevelChunk,
      max_level: toInt64(levelChunkStrategy?.maxLevel),
      save_title: levelChunkStrategy?.isSaveTitle,
    };
  }
  const separator =
    segmentRule.separator.type === SeperatorType.CUSTOM
      ? segmentRule.separator.customValue
      : segmentRule.separator.type;
  return {
    separator,
    max_tokens: toInt64(segmentRule.maxTokens),
    remove_extra_spaces: segmentRule?.preProcessRules?.includes(
      PreProcessRule.REMOVE_SPACES,
    ),
    remove_urls_emails: segmentRule?.preProcessRules?.includes(
      PreProcessRule.REMOVE_EMAILS,
    ),
    chunk_type: ChunkType.CustomChunk,
    overlap: toInt64(segmentRule.overlap),
  };
};

export function filterTextList(
  unitList: UnitItem[],
  documentSourceType?: DocumentSource,
): DocumentTaskInfo[] {
  return unitList.map(item => ({
    name: item.name,
    source_info: {
      tos_uri: item.uri,
      document_source: documentSourceType ?? DocumentSource.Document,
    },
  }));
}

export function validateSegmentRules(
  segmentMode: SegmentMode,
  segmentRule: CustomSegmentRule,
): boolean {
  if (segmentMode === SegmentMode.CUSTOM) {
    const maxTokens = segmentRule?.maxTokens || 0;
    const separator = segmentRule?.separator;
    const isCustomSeperatorEmpty =
      separator?.type === SeperatorType.CUSTOM && !separator?.customValue;

    if (maxTokens === 0 || isCustomSeperatorEmpty) {
      false;
    }
  }
  return true;
}

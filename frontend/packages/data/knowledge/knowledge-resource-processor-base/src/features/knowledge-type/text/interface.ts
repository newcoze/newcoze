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

import {
  type UploadBaseAction,
  type UploadBaseState,
} from '@newcoze-data/knowledge-resource-processor-core';
import { type DocumentInfo, type ParsingStrategy } from '@newcoze-arch/idl/knowledge';

import type { SegmentMode, CustomSegmentRule } from '@/types';

export interface UploadTextState<T extends number> extends UploadBaseState<T> {
  segmentRule: CustomSegmentRule;
  segmentMode: SegmentMode;
  enableStorageStrategy: boolean;
  storageLocation: number;
  openSearchConfig: Record<string, any>;
  testConnectionSuccess: boolean;
}

export interface UploadTextAction<T extends number>
  extends UploadBaseAction<T> {
  setSegmentRule: (rule: CustomSegmentRule) => void;
  setSegmentMode: (mode: SegmentMode) => void;
  setEnableStorageStrategy: (enable: boolean) => void;
  setStorageLocation: (location: number) => void;
  setOpenSearchConfig: (config: Record<string, any>) => void;
  setTestConnectionSuccess: (testConnectionSuccess: boolean) => void;
}

export type UploadTextStore<T extends number> = UploadTextState<T> &
  UploadTextAction<T>;

export interface FilterPageConfig {
  // Note that page numbers start at 1
  pageIndex: number;
  isFilter: boolean;
}

/**
 * The business implication is the distance between the crop box and the four edges as a percentage of the entire pdf size
 * Value [0,1] particle size 0.01
 */
export interface CropperSizePercent {
  topPercent: number;
  bottomPercent: number;
  leftPercent: number;
  rightPercent: number;
}

export interface PDFDocumentFilterValue {
  uri: string;
  filterPagesConfig: FilterPageConfig[];
  cropperSizePercent: CropperSizePercent | null;
}

export interface LevelChunkStrategy {
  maxLevel?: number | string;
  isSaveTitle?: boolean;
}

export interface LocalTextCustomResegmentState {
  parsingStrategy: ParsingStrategy;
  indexStrategy: Record<string, any>;
  filterStrategy: PDFDocumentFilterValue[];
  levelChunkStrategy: LevelChunkStrategy;
}

export interface TextCustomResegmentState {
  documentInfo: DocumentInfo | null;
}

export interface TextCustomResegmentAction {
  setDocumentInfo: (doc: DocumentInfo) => void;
}

export interface LocalTextCustomResegmentAction {
  setParsingStrategyByMerge: (strategy: ParsingStrategy) => void;
  setIndexStrategyByMerge: (strategy: Record<string, any>) => void;
  setFilterStrategy: (strategy: PDFDocumentFilterValue[]) => void;
  setLevelChunkStrategy: (
    key: keyof LevelChunkStrategy,
    value: LevelChunkStrategy[keyof LevelChunkStrategy],
  ) => void;
}

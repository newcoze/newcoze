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

/* eslint-disable complexity */
import {
  OptType,
  UnitType,
} from '@newcoze-data/knowledge-resource-processor-core';
import { I18n } from '@newcoze-arch/i18n';
import { type DropDownMenuItemItem } from '@newcoze-arch/bot-semi/Dropdown';
import { type DocumentInfo } from '@newcoze-arch/bot-api/knowledge';
import { DocumentSource } from '@newcoze-arch/bot-api/knowledge';

import { type ActionType } from '@/types';

import { getBasicConfig } from './preview';

export const getUnitType = (doc: any) => {
  if (doc?.source_type === DocumentSource.Custom) {
    return UnitType.TEXT_CUSTOM;
  }
  return UnitType.TEXT_DOC;
};
export const DOCUMENT_SOURCE_TYPE_MAP: Record<number, string> = {
  [DocumentSource.Document]: I18n.t('dataset_detail_source_local'),
  [DocumentSource.Custom]: I18n.t('dataset_detail_source_custom'),
};

/**
 * Get source name
 */
export const getSourceName = (docInfo: DocumentInfo) => {
  return DOCUMENT_SOURCE_TYPE_MAP[docInfo?.source_type ?? 0] || '-';
};

interface JumpToResegmentUrlParams {
  spaceID: string;
  datasetID: string;
  docID?: string;
  sourceType?: DocumentSource;
}
interface JumpToAddDocParams {
  spaceID: string;
  datasetID: string;
  docID?: string;
  type?: UnitType;
  /** The function is to bring the Douyin mark in the url when jumping to the upload page to distinguish the views on the upload page */
  isDouyinBot?: boolean;
}

export const jumpToResegmentUrl = (
  params: JumpToResegmentUrlParams,
  jump: (url: string) => void,
) => {
  jump(
    `/space/${params.spaceID}/knowledge/${params.datasetID}/upload?type=text&opt=${
      OptType.RESEGMENT
    }${params?.docID ? `&doc_id=${params?.docID}` : ''}`,
  );
};

export const getAddContentUrl = ({
  spaceID,
  datasetID,
  type,
  pageMode,
  botId,
  actionType,
  isDouyinBot,
}: JumpToAddDocParams & {
  pageMode?: string;
  botId?: string;
  actionType?: ActionType;
}) => {
  const baseUrl = `/space/${spaceID}/knowledge/${datasetID}/upload`;

  const queryParams: Record<string, string> = { type: type ?? '' };

  if (pageMode) {
    queryParams.page_mode = pageMode;
  }

  if (botId) {
    queryParams.bot_id = botId;
  }

  if (actionType) {
    queryParams.action_type = actionType;
  }

  if (isDouyinBot) {
    queryParams.is_douyin = 'true';
  }

  const params = new URLSearchParams(queryParams);

  return `${baseUrl}?${params.toString()}`;
};

export const jumpToAddDocUrl = (
  params: JumpToAddDocParams,
  jump: (url: string) => void,
) => {
  jump(getAddContentUrl(params));
};

export const getAddContentMenu = ({
  publicConfig,
  isGoogleEnabled,
  isFeishuEnabled,
  isNotionEnabled,
  isLarkEnabled,
  isWechatEnabled,
}: {
  publicConfig: Omit<Partial<DropDownMenuItemItem>, 'onClick'> & {
    onClick: (unitType: UnitType) => void;
  };
  isGoogleEnabled: boolean;
  isNotionEnabled: boolean;
  isFeishuEnabled: boolean;
  isLarkEnabled: boolean;
  isWechatEnabled: boolean;
}): (DropDownMenuItemItem & {
  unitType: UnitType;
})[] => {
  const { onClick } = publicConfig;
  const basicConfig = getBasicConfig();
  const validOptions = [
    UnitType.TEXT_DOC,
    UnitType.TEXT_URL,
    UnitType.TEXT_FEISHU,
    UnitType.TEXT_WECHAT,
    UnitType.TEXT_NOTION,
    UnitType.TEXT_LARK,
    UnitType.TEXT_GOOGLE_DRIVE,
    UnitType.TEXT_CUSTOM,
  ];
  return validOptions
    .filter(value => {
      if (value === UnitType.TEXT_GOOGLE_DRIVE) {
        return isGoogleEnabled;
      }
      if (value === UnitType.TEXT_NOTION) {
        return isNotionEnabled;
      }
      if (value === UnitType.TEXT_FEISHU) {
        return isFeishuEnabled;
      }
      if (value === UnitType.TEXT_LARK) {
        return isLarkEnabled;
      }
      if (value === UnitType.TEXT_WECHAT) {
        return isWechatEnabled;
      }
      return true;
    })
    .map(item => ({
      // @ts-expect-error -- linter-disable-autofix
      'data-dtestid': `${KnowledgeE2e.SegmentDetailDropdownItem}.${basicConfig[item].name}`,
      node: 'item',
      // @ts-expect-error -- linter-disable-autofix
      ...basicConfig[item],
      ...publicConfig,
      // @ts-expect-error -- linter-disable-autofix
      onClick: () => onClick(basicConfig[item]?.unitType),
    })) as unknown as (DropDownMenuItemItem & {
    unitType: UnitType;
  })[];
};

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
  EntityStatus,
  UploadStatus,
} from '@newcoze-data/knowledge-resource-processor-core';
import {
  IconUploadPDF,
  IconUploadCSV,
  IconUploadDoc,
  IconUploadTxt,
  IconUploadXLS,
  IconUploadTextUrl,
  IconUploadMD,
} from '@newcoze-arch/bot-icons';

import { ProcessStatus } from '../../types';

enum UploadType {
  PDF = 'pdf',
  DOCX = 'docx',
  TXT = 'txt',
  XLSX = 'xlsx',
  XLTX = 'xltx',
  CSV = 'csv',
  XLS = 'xls',
  MD = 'md',
}
export const getTypeIcon = (params: {
  type: string | undefined;
  url?: string;
  inModal?: boolean;
}) => {
  const { type } = params;
  if (type === UploadType.MD) {
    return <IconUploadMD />;
  }
  if (type === UploadType.PDF) {
    return <IconUploadPDF />;
  }
  if (type === UploadType.DOCX) {
    return <IconUploadDoc />;
  }
  if (type === UploadType.TXT) {
    return <IconUploadTxt />;
  }
  if (
    type === UploadType.XLSX ||
    type === UploadType.XLTX ||
    type === UploadType.XLS
  ) {
    return <IconUploadXLS />;
  }
  if (type === UploadType.CSV) {
    return <IconUploadCSV />;
  }

  return <IconUploadTextUrl />;
};

export const getProcessStatus = (
  status: UploadStatus | number | EntityStatus,
) => {
  if (
    status === UploadStatus.UPLOADING ||
    status === UploadStatus.VALIDATING ||
    status === UploadStatus.WAIT ||
    status === (0 as number) ||
    status === EntityStatus.EntityStatusProcess
  ) {
    return ProcessStatus.Processing;
  }

  if (
    status === UploadStatus.SUCCESS ||
    status === (1 as number) ||
    status === EntityStatus.EntityStatusSuccess
  ) {
    return ProcessStatus.Complete;
  }

  if (
    status === UploadStatus.VALIDATE_FAIL ||
    status === UploadStatus.UPLOAD_FAIL ||
    status === (2 as number) ||
    status === EntityStatus.EntityStatusFail
  ) {
    return ProcessStatus.Failed;
  }
  return ProcessStatus.Processing;
};

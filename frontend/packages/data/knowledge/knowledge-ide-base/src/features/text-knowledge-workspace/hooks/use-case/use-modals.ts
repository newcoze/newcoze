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

/* eslint-disable */
import { type ReactNode } from 'react';
import { useDeleteUnitModal } from '@newcoze-data/knowledge-modal-base';

export interface UseModalsProps {
  docId?: string;
  onDelete?: () => void;
}

export interface UseModalsReturn {
  deleteModalNode: ReactNode;
  showDeleteModal: () => void;
}

export const useModals = (props: UseModalsProps): UseModalsReturn => {
  const { docId, onDelete } = props;
  const { node: deleteModalNode, delete: showDeleteModal } = useDeleteUnitModal({
    docId,
    onDel: () => {
      onDelete?.();
    },
  });
  return { deleteModalNode, showDeleteModal };
};

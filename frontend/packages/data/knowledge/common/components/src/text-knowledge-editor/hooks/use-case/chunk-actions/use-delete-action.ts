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

import { useCallback, useRef, useEffect } from 'react';

import { I18n, type I18nKeysNoOptionsType } from '@newcoze-arch/i18n';
import { Toast } from '@coze-arch/coze-design';

import { type Chunk } from '@/text-knowledge-editor/types/chunk';
import { useDeleteChunk } from '@/text-knowledge-editor/hooks/inner/use-delete-chunk';

interface UseDeleteActionProps {
  chunks: Chunk[];
  onChunksChange?: (params: { chunks: Chunk[]; targetChunk: Chunk }) => void;
}

/**
 * Remove sharding hook
 *
 * Provides the ability to remove specific shardings
 */
export const useDeleteAction = ({
  chunks,
  onChunksChange,
}: UseDeleteActionProps) => {
  // Use ref to save the latest chunks reference
  const chunksRef = useRef<Chunk[]>(chunks);
  const { deleteSlice } = useDeleteChunk();

  // Every time props.chunks is updated, update the ref.
  useEffect(() => {
    chunksRef.current = chunks;
  }, [chunks]);

  /**
   * Remove specific shardings
   */
  const handleDeleteChunk = useCallback(
    (chunk: Chunk) => {
      // Get the latest chunks from the ref
      const currentChunks = chunksRef.current;
      const updatedChunks = currentChunks.filter(
        c =>
          c.text_knowledge_editor_chunk_uuid !==
          chunk.text_knowledge_editor_chunk_uuid,
      );
      if (!chunk.slice_id) {
        return;
      }
      deleteSlice(chunk.slice_id)
        .then(() => {
          onChunksChange?.({
            chunks: updatedChunks,
            targetChunk: chunk,
          });
        })
        .catch((error: unknown) => {
          const err = error as { msg?: string; message?: string } | null;
          Toast.error(
            err?.msg ||
              err?.message ||
              I18n.t(
                'knowledge_chunk_delete_failed' as I18nKeysNoOptionsType,
                {},
                '切片删除失败，请稍后重试',
              ),
          );
        });
    },
    [onChunksChange, deleteSlice],
  );

  return {
    deleteChunk: handleDeleteChunk,
  };
};

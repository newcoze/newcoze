/*
 * Copyright 2026 newcoze Authors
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

import { useParams, useSearchParams } from 'react-router-dom';
import { useEffect, useState } from 'react';

import { Spin } from '@coze-arch/coze-design';

import { KnowledgePreview } from '../../routes/async-components';
import { ExternalKnowledgeDetailPage } from './external-knowledge-detail-page';

/**
 * Routes `/space/:space_id/knowledge/:dataset_id` to either the built-in
 * KnowledgePreview IDE or the ExternalKnowledgeDetailPage based on `source_type`.
 */
export const KnowledgeDetailRouter = () => {
  const { dataset_id = '' } = useParams();
  const [searchParams] = useSearchParams();
  const sourceHint = searchParams.get('source');
  const [mode, setMode] = useState<'loading' | 'internal' | 'external'>(() =>
    sourceHint === 'external' ? 'external' : 'loading',
  );

  useEffect(() => {
    if (sourceHint === 'external') {
      setMode('external');
      return;
    }
    if (!dataset_id) {
      setMode('internal');
      return;
    }
    let cancelled = false;
    fetch('/api/knowledge/external/detail', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ dataset_id }),
    })
      .then(r => r.json())
      .then(json => {
        if (cancelled) {
          return;
        }
        const st = json?.data?.source_type ?? json?.source_type ?? 0;
        setMode(st === 1 ? 'external' : 'internal');
      })
      .catch(() => {
        if (!cancelled) {
          setMode('internal');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [dataset_id, sourceHint]);

  if (mode === 'loading') {
    return (
      <div className="h-full w-full flex items-center justify-center">
        <Spin size="large" />
      </div>
    );
  }
  if (mode === 'external') {
    return <ExternalKnowledgeDetailPage />;
  }
  return <KnowledgePreview />;
};

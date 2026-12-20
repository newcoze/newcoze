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

import { useEffect, useRef, useState, type ReactNode } from 'react';

import { renderAsync } from 'docx-preview';
import cls from 'classnames';
import { I18n } from '@newcoze-arch/i18n';
import { Spin } from '@coze-arch/coze-design';

export interface IPreviewDocxProps {
  fileUrl: string;
  /** Placeholder rendered when fileUrl is empty (e.g. while the review is still processing). */
  emptyNode?: ReactNode;
}

const UNSAFE_TAGS = 'script,iframe,object,embed,link,meta,base';
const URL_ATTRS = ['href', 'src', 'xlink:href', 'formaction', 'action'];
const DANGEROUS_PROTOCOL_RE = /^\s*(javascript|vbscript):/i;

/**
 * Remove potentially executable nodes, inline event handlers, and dangerous URL
 * schemes from the DOM tree produced by docx-preview before mounting it.
 */
export const sanitizeDocxContainer = (root: HTMLElement): void => {
  root.querySelectorAll(UNSAFE_TAGS).forEach(node => {
    node.remove();
  });

  root.querySelectorAll('*').forEach(el => {
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      if (name.startsWith('on')) {
        el.removeAttribute(attr.name);
        continue;
      }
      if (URL_ATTRS.includes(name) && DANGEROUS_PROTOCOL_RE.test(attr.value)) {
        el.removeAttribute(attr.name);
      }
    }
  });
};

export const PreviewDocx = (props: IPreviewDocxProps) => {
  const { fileUrl, emptyNode } = props;
  const [loading, setLoading] = useState(Boolean(fileUrl));
  const [error, setError] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!fileUrl) {
      setLoading(false);
      setError(false);
      if (container) {
        container.innerHTML = '';
      }
      return;
    }

    const controller = new AbortController();
    setLoading(true);
    setError(false);

    const render = async () => {
      try {
        const res = await fetch(fileUrl, { signal: controller.signal });
        if (!res.ok) {
          throw new Error(`Failed to fetch docx: ${res.status}`);
        }
        const buffer = await res.arrayBuffer();
        if (controller.signal.aborted) {
          return;
        }

        const staging = document.createElement('div');
        await renderAsync(buffer, staging, undefined, {
          inWrapper: true,
          ignoreWidth: false,
          ignoreHeight: false,
          breakPages: true,
          useBase64URL: true,
        });
        sanitizeDocxContainer(staging);

        if (controller.signal.aborted || !containerRef.current) {
          return;
        }
        containerRef.current.innerHTML = '';
        while (staging.firstChild) {
          containerRef.current.appendChild(staging.firstChild);
        }
        setLoading(false);
      } catch (err) {
        if (controller.signal.aborted) {
          return;
        }
        if ((err as Error)?.name === 'AbortError') {
          return;
        }
        if (containerRef.current) {
          containerRef.current.innerHTML = '';
        }
        setError(true);
        setLoading(false);
      }
    };

    void render();

    return () => {
      controller.abort();
    };
  }, [fileUrl]);

  const unavailableNode = (
    <div className="flex items-center justify-center w-full h-full text-[13px] coz-fg-secondary">
      {I18n.t('knowledge_level_020')}
    </div>
  );

  if (!fileUrl || error) {
    return (
      <div className="flex flex-col items-center justify-center w-full h-full relative coz-bg-primary">
        {!fileUrl && emptyNode ? emptyNode : unavailableNode}
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center w-full h-full relative coz-bg-primary">
      <div
        className={cls(
          'absolute top-0 left-0 right-0 bottom-0 flex items-center justify-center h-full',
          'z-10',
          !loading && 'invisible',
        )}
      >
        <Spin />
      </div>
      <div
        ref={containerRef}
        className={cls(
          'w-full h-full overflow-auto',
          '[&_.docx-wrapper]:!bg-transparent [&_.docx-wrapper]:!p-4',
          '[&_section.docx]:!mx-auto [&_section.docx]:!mb-4 [&_section.docx]:!shadow-sm',
          loading && 'invisible',
        )}
      />
    </div>
  );
};

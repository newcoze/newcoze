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

import { type CSSProperties, type FC, useEffect, useState } from 'react';

import { resolveResourceIconUrl } from '@newcoze-arch/bot-icons';

const DEFAULT_NODE_ICON_FALLBACK_URL = resolveResourceIconUrl('mcp', '');
const failedIconUrlCache = new Set<string>();
const verifiedIconUrlCache = new Set<string>();
const probingIconUrls = new Set<string>();

export interface SafeIconImgProps {
  src?: string;
  alt?: string;
  width?: number | string;
  height?: number | string;
  className?: string;
  style?: CSSProperties;
}

export const SafeIconImg: FC<SafeIconImgProps> = ({
  src,
  alt = '',
  width,
  height,
  className,
  style,
}) => {
  const getTargetSrc = () =>
    !src || failedIconUrlCache.has(src)
      ? DEFAULT_NODE_ICON_FALLBACK_URL
      : src;

  const [displaySrc, setDisplaySrc] = useState<string>(getTargetSrc);

  useEffect(() => {
    let active = true;
    if (!src || failedIconUrlCache.has(src)) {
      setDisplaySrc(DEFAULT_NODE_ICON_FALLBACK_URL);
      return () => {
        active = false;
      };
    }
    if (verifiedIconUrlCache.has(src)) {
      setDisplaySrc(src);
      return () => {
        active = false;
      };
    }

    setDisplaySrc(src);
    if (!probingIconUrls.has(src)) {
      probingIconUrls.add(src);
      const probe = new window.Image();
      probe.onload = () => {
        probingIconUrls.delete(src);
        verifiedIconUrlCache.add(src);
        if (active) {
          setDisplaySrc(src);
        }
      };
      probe.onerror = () => {
        probingIconUrls.delete(src);
        failedIconUrlCache.add(src);
        if (active) {
          setDisplaySrc(DEFAULT_NODE_ICON_FALLBACK_URL);
        }
      };
      probe.src = src;
    }

    return () => {
      active = false;
    };
  }, [src]);

  return (
    <img
      className={className}
      src={displaySrc || DEFAULT_NODE_ICON_FALLBACK_URL}
      alt={alt}
      width={width}
      height={height}
      data-fallback={
        displaySrc === DEFAULT_NODE_ICON_FALLBACK_URL ? 'true' : undefined
      }
      style={{
        objectFit: 'cover',
        ...style,
      }}
      onError={e => {
        const img = e.currentTarget;
        if (img.dataset.fallback === 'true') {
          return;
        }
        img.dataset.fallback = 'true';
        img.src = DEFAULT_NODE_ICON_FALLBACK_URL;
        if (src) {
          failedIconUrlCache.add(src);
        }
        if (displaySrc !== DEFAULT_NODE_ICON_FALLBACK_URL) {
          setDisplaySrc(DEFAULT_NODE_ICON_FALLBACK_URL);
        }
      }}
    />
  );
};

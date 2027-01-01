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
const MAX_FAILED_CACHE_SIZE = 500;
const FAILED_URL_TTL_MS = 5 * 60 * 1000;

const failedIconUrlCache = new Map<string, number>();

const isAllowedIconUrl = (url?: string): url is string => {
  if (!url) {
    return false;
  }
  const trimmed = url.trim();
  if (!trimmed) {
    return false;
  }
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) {
    return true;
  }
  if (trimmed.toLowerCase().startsWith('data:image/')) {
    return true;
  }
  try {
    const parsed = new URL(trimmed);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
};

const isFailedCached = (url: string): boolean => {
  const failedAt = failedIconUrlCache.get(url);
  if (failedAt === undefined) {
    return false;
  }
  if (Date.now() - failedAt >= FAILED_URL_TTL_MS) {
    failedIconUrlCache.delete(url);
    return false;
  }
  return true;
};

const markFailedUrl = (url: string): void => {
  const now = Date.now();
  if (failedIconUrlCache.has(url)) {
    failedIconUrlCache.delete(url);
  } else if (failedIconUrlCache.size >= MAX_FAILED_CACHE_SIZE) {
    for (const [key, ts] of failedIconUrlCache) {
      if (now - ts >= FAILED_URL_TTL_MS) {
        failedIconUrlCache.delete(key);
      }
    }
    if (failedIconUrlCache.size >= MAX_FAILED_CACHE_SIZE) {
      const oldestKey = failedIconUrlCache.keys().next().value;
      if (oldestKey !== undefined) {
        failedIconUrlCache.delete(oldestKey);
      }
    }
  }
  failedIconUrlCache.set(url, now);
};

const resolveInitialSrc = (src?: string): string => {
  if (!isAllowedIconUrl(src)) {
    return DEFAULT_NODE_ICON_FALLBACK_URL;
  }
  const trimmed = src.trim();
  return isFailedCached(trimmed) ? DEFAULT_NODE_ICON_FALLBACK_URL : trimmed;
};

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
  const [displaySrc, setDisplaySrc] = useState<string>(() =>
    resolveInitialSrc(src),
  );

  useEffect(() => {
    setDisplaySrc(resolveInitialSrc(src));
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
        const trimmed = src?.trim();
        if (trimmed) {
          markFailedUrl(trimmed);
        }
        if (displaySrc !== DEFAULT_NODE_ICON_FALLBACK_URL) {
          setDisplaySrc(DEFAULT_NODE_ICON_FALLBACK_URL);
        }
      }}
    />
  );
};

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
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */

import { describe, it, expect, afterEach } from 'vitest';

import { generatePdfAssetsUrl } from '../src/generate-assets';

describe('generatePdfAssetsUrl', () => {
  const originalRegion = global.REGION;

  afterEach(() => {
    global.REGION = originalRegion;
  });

  it('returns self-hosted cmaps URL regardless of region', () => {
    global.REGION = 'cn';
    expect(generatePdfAssetsUrl('cmaps')).toBe('/static/pdfjs-shadow/cmaps/');

    global.REGION = 'va';
    expect(generatePdfAssetsUrl('cmaps')).toBe('/static/pdfjs-shadow/cmaps/');
  });

  it('returns self-hosted pdf.worker URL regardless of region', () => {
    global.REGION = 'cn';
    expect(generatePdfAssetsUrl('pdf.worker')).toBe(
      '/static/pdfjs-shadow/worker.js',
    );

    global.REGION = 'va';
    expect(generatePdfAssetsUrl('pdf.worker')).toBe(
      '/static/pdfjs-shadow/worker.js',
    );
  });

  it('throws on invalid asset type', () => {
    expect(() => generatePdfAssetsUrl('invalid' as any)).toThrow(
      'Only "cmaps" and "pdf.worker" pdfjs assets are supported.',
    );
  });
});

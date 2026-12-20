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

import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';

vi.mock('docx-preview', () => ({
  renderAsync: vi.fn(),
}));

vi.mock('@newcoze-arch/i18n', () => ({
  I18n: {
    t: (key: string) => key,
  },
}));

vi.mock('@coze-arch/coze-design', () => ({
  Spin: () => <div data-testid="spin" />,
}));

import { PreviewDocx, sanitizeDocxContainer } from './preview-docx';

describe('sanitizeDocxContainer', () => {
  it('removes unsafe tags, inline handlers, and javascript URLs while keeping safe content', () => {
    const root = document.createElement('div');
    root.innerHTML = [
      '<section class="docx">',
      '<script>alert(1)</script>',
      '<iframe src="https://evil.example"></iframe>',
      '<p onclick="alert(2)" style="color:red">Hello</p>',
      '<a href="javascript:alert(3)">bad</a>',
      '<a href="https://newcoze.com">ok</a>',
      '<img src="data:image/png;base64,abc" onerror="alert(4)" />',
      '</section>',
    ].join('');

    sanitizeDocxContainer(root);

    expect(root.querySelector('script')).toBeNull();
    expect(root.querySelector('iframe')).toBeNull();
    const p = root.querySelector('p');
    expect(p?.getAttribute('onclick')).toBeNull();
    expect(p?.textContent).toBe('Hello');
    const links = root.querySelectorAll('a');
    expect(links[0]?.getAttribute('href')).toBeNull();
    expect(links[1]?.getAttribute('href')).toBe('https://newcoze.com');
    const img = root.querySelector('img');
    expect(img?.getAttribute('onerror')).toBeNull();
    expect(img?.getAttribute('src')).toBe('data:image/png;base64,abc');
  });
});

describe('PreviewDocx', () => {
  it('renders unavailable placeholder when fileUrl is empty without emptyNode', () => {
    render(<PreviewDocx fileUrl="" />);
    expect(screen.getByText('knowledge_level_020')).toBeTruthy();
  });

  it('renders custom emptyNode when fileUrl is empty', () => {
    render(<PreviewDocx fileUrl="" emptyNode={<span>loading-custom</span>} />);
    expect(screen.getByText('loading-custom')).toBeTruthy();
  });
});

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

import { type FC } from 'react';

/**
 * Self drawn illustration for the "page not found / no access" state.
 *
 * It replaces the third party illustration that used to be pulled from
 * `@douyinfe/semi-illustrations`: those assets are designed by an external
 * team, so keeping them would add an extra licensing dependency for a single
 * spot in the product. Drawing it here keeps the whole asset owned by this
 * repository and lets the palette follow the product brand color.
 */
export const NoAccessIllustration: FC<{ width?: number; height?: number }> = ({
  width = 140,
  height = 140,
}) => (
  <svg
    width={width}
    height={height}
    viewBox="0 0 140 140"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    role="presentation"
  >
    {/* soft background */}
    <circle cx="70" cy="70" r="54" fill="#EEF2FF" />
    <circle cx="70" cy="70" r="42" fill="#F7F9FF" />

    {/* browser frame */}
    <rect
      x="30"
      y="34"
      width="64"
      height="56"
      rx="9"
      fill="#FFFFFF"
      stroke="#C7D5FF"
      strokeWidth="2"
    />
    <path d="M30 46H94" stroke="#C7D5FF" strokeWidth="2" />
    <circle cx="38" cy="40" r="2" fill="#C7D5FF" />
    <circle cx="45" cy="40" r="2" fill="#C7D5FF" />
    <circle cx="52" cy="40" r="2" fill="#C7D5FF" />

    {/* placeholder content lines */}
    <rect
      x="39"
      y="55"
      width="26"
      height="5"
      rx="2.5"
      fill="#2B5CFF"
      opacity="0.32"
    />
    <rect x="39" y="66" width="42" height="5" rx="2.5" fill="#DCE5FF" />
    <rect x="39" y="77" width="32" height="5" rx="2.5" fill="#DCE5FF" />

    {/* magnifier with a cross inside */}
    <circle
      cx="93"
      cy="85"
      r="16"
      fill="#FFFFFF"
      stroke="#2B5CFF"
      strokeWidth="3.5"
    />
    <path
      d="M86.5 78.5L99.5 91.5M99.5 78.5L86.5 91.5"
      stroke="#2B5CFF"
      strokeWidth="3"
      strokeLinecap="round"
      opacity="0.45"
    />
    <path
      d="M104.5 96.5L113.5 105.5"
      stroke="#2B5CFF"
      strokeWidth="4.5"
      strokeLinecap="round"
    />

    {/* small accents */}
    <circle cx="26" cy="60" r="2.5" fill="#2B5CFF" opacity="0.35" />
    <circle cx="110" cy="52" r="2" fill="#2B5CFF" opacity="0.25" />
  </svg>
);

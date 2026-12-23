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

/**
 * The default landing page of a workspace.
 *
 * It always mirrors the first entry of the primary navigation (对话流), so
 * clicking the logo in the top-left corner and logging in both land on the
 * very same page. Keep it in sync with the navigation order defined in
 * `global-layout-composed`.
 */
export const DEFAULT_SPACE_SUB_MENU = 'chatflows';

/** Human readable title of the default landing page. */
export const DEFAULT_SPACE_SUB_MENU_TITLE = '对话流';

/**
 * Builds the path of the default landing page for the given space.
 */
export const buildDefaultSpacePath = (spaceId: string): string =>
  `/space/${spaceId}/${DEFAULT_SPACE_SUB_MENU}`;

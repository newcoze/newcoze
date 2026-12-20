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

import path from 'path';
import type { Rule } from 'eslint';

const isValidContributor = (name: unknown): boolean =>
  typeof name === 'string' && name.trim().length > 0;

export const requireAuthorRule: Rule.RuleModule = {
  meta: {
    docs: {
      description: 'validate author & maintainer property in package.json',
    },
    messages: {
      requireAuthor:
        'package.json must provide a non-empty author field',
      invalidAuthor:
        'package.json author field must be a non-empty string',
      invalidMaintainers:
        'package.json maintainers field must be an array of non-empty strings',
    },
  },

  create(context) {
    const filename = context.getFilename();
    if (path.basename(filename) !== 'package.json') {
      return {};
    }

    return {
      AssignmentExpression(node) {
        const json = node.right;
        const authorProp = (json as any).properties.find(
          p => p.key.value === 'author',
        );
        if (!authorProp) {
          context.report({
            node: json,
            messageId: 'requireAuthor',
          });
        } else {
          const authorValue = authorProp.value;
          if (!isValidContributor(authorValue.value)) {
            context.report({
              node: authorValue,
              messageId: 'invalidAuthor',
              data: { author: authorValue.value },
            });
          }
        }

        const maintainerProp = (json as any).properties.find(
          p => p.key.value === 'maintainers',
        );
        if (maintainerProp) {
          const maintainers = maintainerProp.value;
          if (maintainers.elements?.some(p => !isValidContributor(p.value))) {
            context.report({
              node: maintainers,
              messageId: 'invalidMaintainers',
            });
          }
        }
      },
    };
  },
};

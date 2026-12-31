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

import { injectable } from 'inversify';
import {
  type OperationContribution,
  type OperationRegistry,
} from '@flowgram-adapter/free-layout-editor';

import { operationMetas } from './operation-metas';

@injectable()
export class WorklfowHistoryOperationsContribution
  implements OperationContribution
{
  registerOperationMeta(operationRegistry: OperationRegistry): void {
    const internalRegistry = operationRegistry as unknown as {
      _operationMetas?: Map<string, (typeof operationMetas)[number]>;
      __cozDedupeRegisterMeta?: boolean;
    };

    // free-history-plugin registers default addNode/addLine metas unconditionally via
    // registerOperationMeta, which logs a warning if our contribution ran first. Guard
    // this registry instance once so duplicate types are skipped silently.
    if (!internalRegistry.__cozDedupeRegisterMeta) {
      const origRegister = operationRegistry.registerOperationMeta.bind(
        operationRegistry,
      );
      operationRegistry.registerOperationMeta = (meta: (typeof operationMetas)[number]) => {
        if (
          internalRegistry._operationMetas instanceof Map &&
          internalRegistry._operationMetas.has(meta.type)
        ) {
          return { dispose: () => undefined };
        }
        return origRegister(meta);
      };
      internalRegistry.__cozDedupeRegisterMeta = true;
    }

    operationMetas.forEach(operationMeta => {
      if (internalRegistry._operationMetas instanceof Map) {
        // Override the default meta (whether registered before or after us) silently
        internalRegistry._operationMetas.set(operationMeta.type, operationMeta);
      } else if (!operationRegistry.getOperationMeta?.(operationMeta.type)) {
        operationRegistry.registerOperationMeta(operationMeta);
      }
    });
  }
}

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

import { useNavigate } from 'react-router-dom';
import { useEffect, useState } from 'react';

import { useShallow } from 'zustand/react/shallow';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { localStorageService } from '@newcoze-foundation/local-storage';
import { REPORT_EVENTS as ReportEventNames } from '@newcoze-arch/report-events';
import { useErrorHandler, reporter } from '@newcoze-arch/logger';
import { I18n } from '@newcoze-arch/i18n';
import { CustomError } from '@newcoze-arch/bot-error';

import { DEFAULT_SPACE_SUB_MENU } from '../const';

const getFallbackWorkspaceURL = async (
  fallbackSpaceID: string,
  fallbackSpaceMenu: string,
  checkSpaceID: (id: string) => boolean,
) => {
  const targetSpaceId =
    (await localStorageService.getValueSync('workspace-spaceId')) ??
    fallbackSpaceID;

  // The landing page is always the default page (the first entry of the
  // primary navigation). The last visited resource type is deliberately not
  // restored here, so logging in and clicking the logo behave the same.
  const targetSpaceSubMenu = fallbackSpaceMenu;

  if (targetSpaceId && checkSpaceID(targetSpaceId)) {
    return `/space/${targetSpaceId}/${targetSpaceSubMenu}`;
  }

  return `/space/${fallbackSpaceID}/${targetSpaceSubMenu}`;
};

const ALLOWED_SUB_MENUS = new Set([
  'workflows',
  'chatflows',
  'knowledge',
  'mcp',
  'skills',
  'files',
  'databases',
]);

export const useInitSpace = ({
  spaceId,
  fetchSpacesWithSpaceId,
  isReady,
}: {
  spaceId?: string;
  fetchSpacesWithSpaceId?: (spaceId: string) => Promise<unknown>;
  isReady?: boolean;
} = {}) => {
  const [isError, setIsError] = useState<boolean>(false);
  const navigate = useNavigate();
  const capture = useErrorHandler();

  const { space, spaceListLoading, spaceList } = useSpaceStore(
    useShallow(
      store =>
        ({
          space: store.space,
          spaceListLoading: store.loading,
          spaceList: store.spaceList,
        }) as const,
    ),
  );

  useEffect(() => {
    let cancelled = false;
    setIsError(false);

    (async () => {
      try {
        if (!isReady) {
          return;
        }

        if (!spaceId) {
          await useSpaceStore.getState().fetchSpaces(true);
          if (cancelled) {
            return;
          }
          const list = useSpaceStore.getState().spaceList;
          const firstSpaceID = list[0]?.id ?? '';
          const { checkSpaceID } = useSpaceStore.getState();

          if (!firstSpaceID) {
            navigate('/no-space', { replace: true });
            return;
          }
          // Always land on the default page, no matter which resource type
          // was visited last.
          const safeSub = ALLOWED_SUB_MENUS.has(DEFAULT_SPACE_SUB_MENU)
            ? DEFAULT_SPACE_SUB_MENU
            : 'chatflows';
          if (cancelled) {
            return;
          }
          const targetURL = await getFallbackWorkspaceURL(
            firstSpaceID,
            safeSub,
            checkSpaceID,
          );
          if (!cancelled) {
            navigate(targetURL, { replace: true });
          }
        } else {
          await fetchSpacesWithSpaceId?.(spaceId);
          if (cancelled) {
            return;
          }
          const list = useSpaceStore.getState().spaceList;
          if (list.length === 0) {
            navigate('/no-space', { replace: true });
            return;
          }
          if (!useSpaceStore.getState().checkSpaceID(spaceId)) {
            setIsError(true);
            capture(
              new CustomError(ReportEventNames.errorPath, 'space id error', {
                customGlobalErrorConfig: {
                  title: I18n.t('workspace_no_permission_access'),
                  subtitle:
                    'You do not have permission to access this space or the space ID does not exist',
                },
              }),
            );
          } else {
            useSpaceStore.getState().setSpace(spaceId);
            localStorageService.setValue('workspace-spaceId', spaceId);
          }
        }
      } catch (e) {
        if (cancelled) {
          return;
        }
        reporter.error({
          message: 'init_space_error',
          error: e as Error,
        });
        setIsError(true);
        capture(
          new CustomError(ReportEventNames.errorPath, 'space id error', {
            customGlobalErrorConfig: {
              title: I18n.t('workspace_no_permission_access'),
              subtitle: (e as Error).message,
            },
          }),
        );
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [spaceId, isReady]);

  return { loading: !space.id, isError, spaceListLoading, spaceList };
};

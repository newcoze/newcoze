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

import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';

import { Button, Empty } from '@coze-arch/coze-design';
import { IconCozIllusAdd } from '@coze-arch/coze-design/illustrations';
import { tr } from '@newcoze-arch/i18n';
import { useIsSettled, useUserInfo } from '@newcoze-arch/foundation-sdk';
import { useSpaceStore } from '@newcoze-foundation/space-store';
import { buildDefaultSpacePath } from '@newcoze-foundation/space-ui-adapter';

export const NoSpacePage = () => {
  const navigate = useNavigate();
  const isSettled = useIsSettled();
  const userInfo = useUserInfo() as { is_admin?: boolean } | null;
  const fetchSpaces = useSpaceStore(state => state.fetchSpaces);

  useEffect(() => {
    // Wait until the user profile (including is_admin) is loaded, otherwise an
    // admin could be mis-detected as a normal user before hydration finishes.
    if (!isSettled) {
      return;
    }
    fetchSpaces(true)
      .then(res => {
        const firstId = res?.bot_space_list?.[0]?.id;
        if (firstId) {
          navigate(buildDefaultSpacePath(firstId), { replace: true });
        } else if (userInfo?.is_admin) {
          // System admins are not auto-joined to any space. Skip the empty
          // "no space" page and take them straight to the admin console.
          navigate('/admin/spaces', { replace: true });
        }
      })
      .catch(() => undefined);
  }, [isSettled, userInfo, fetchSpaces, navigate]);

  return (
    <div className="h-full w-full flex items-center justify-center p-[24px]">
      <Empty
        image={<IconCozIllusAdd width="160" height="160" />}
        title={tr('未加入工作空间', 'No Workspace Assigned')}
        description={
          userInfo?.is_admin
            ? tr(
                '工作空间用于按业务线或项目隔离流程、知识库与 SDK API Key。管理员账号不会自动加入所有空间，请先在管理后台创建工作空间并将自己或团队成员加入。',
                'Workspaces isolate flows, knowledge bases, and SDK API keys by project or business line. System admins are not automatically added to workspaces—create one in the Admin Console and add yourself or your team.',
              )
            : tr(
                '当前账号尚未加入任何工作空间。请联系系统管理员将你添加到对应业务空间后再进入编排或调试。',
                'Your account has not been added to any workspace yet. Contact a system administrator to join a workspace before building or testing resources.',
              )
        }
      >
        <div className="flex items-center justify-center gap-[12px] mt-[16px]">
          <Button
            color="primary"
            onClick={() => {
              fetchSpaces(true)
                .then(res => {
                  const firstId = res?.bot_space_list?.[0]?.id;
                  if (firstId) {
                    navigate(buildDefaultSpacePath(firstId), { replace: true });
                  }
                })
                .catch(() => undefined);
            }}
          >
            {tr('刷新工作空间列表', 'Refresh Workspaces')}
          </Button>
          {userInfo?.is_admin ? (
            <Button
              color="hgltplus"
              onClick={() => navigate('/admin/spaces')}
            >
              {tr('前往管理后台', 'Go to Admin Console')}
            </Button>
          ) : null}
        </div>
      </Empty>
    </div>
  );
};

export default NoSpacePage;

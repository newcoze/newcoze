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
        title="未加入工作空间"
        description={
          userInfo?.is_admin
            ? '管理员不会自动加入所有工作空间。请前往管理后台创建工作空间并将自己或成员加入后再开始使用。'
            : '你当前尚未加入任何工作空间，请联系系统管理员将你添加到目标工作空间。'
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
            刷新工作空间列表
          </Button>
          {userInfo?.is_admin ? (
            <Button
              color="hgltplus"
              onClick={() => navigate('/admin/spaces')}
            >
              前往管理后台
            </Button>
          ) : null}
        </div>
      </Empty>
    </div>
  );
};

export default NoSpacePage;

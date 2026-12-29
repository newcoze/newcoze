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

package openauth

import (
	"context"
	"strings"

	"github.com/newcoze/newcoze/backend/application/user"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth"
	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	userentity "github.com/newcoze/newcoze/backend/domain/user/entity"
)

type OpenAuthApplicationService struct {
	OpenAPIDomainSVC openapiauth.APIAuth
}

var OpenAuthApplication = &OpenAuthApplicationService{}

func (s *OpenAuthApplicationService) CreateSpaceAPIKey(ctx context.Context, req *entity.CreateApiKey) (*entity.ApiKey, error) {
	return s.OpenAPIDomainSVC.Create(ctx, req)
}

func (s *OpenAuthApplicationService) ListSpaceAPIKeys(ctx context.Context, req *entity.ListApiKey) (*entity.ListApiKeyResp, error) {
	return s.OpenAPIDomainSVC.List(ctx, req)
}

func (s *OpenAuthApplicationService) UpdateAPIKeySpaces(ctx context.Context, id int64, allSpaces bool, spaceIDs []int64) error {
	return s.OpenAPIDomainSVC.UpdateSpaces(ctx, id, allSpaces, spaceIDs)
}

func (s *OpenAuthApplicationService) SetAPIKeyStatus(ctx context.Context, id int64, status int16) error {
	return s.OpenAPIDomainSVC.SetStatus(ctx, id, status)
}

func (s *OpenAuthApplicationService) RevokeAPIKey(ctx context.Context, id int64) error {
	return s.OpenAPIDomainSVC.Revoke(ctx, id)
}

func (s *OpenAuthApplicationService) AuthenticateToken(ctx context.Context, plainToken string) (*entity.ApiKey, error) {
	if strings.HasPrefix(plainToken, openapiauth.WebTokenPrefix) {
		apiKey, err := openapiauth.AuthenticateWebToken(plainToken)
		if err != nil || apiKey == nil {
			return nil, err
		}
		if user.UserApplicationSVC == nil || user.UserApplicationSVC.DomainSVC == nil {
			return nil, nil
		}
		// Verify live user status, active session, and space membership on every request so
		// disabled, logged-out, or removed users' web impersonation tokens fail immediately.
		u, err := user.UserApplicationSVC.DomainSVC.GetUserInfo(ctx, apiKey.CreatedBy)
		if err != nil || u == nil || u.Status != 1 {
			return nil, nil
		}
		hasSess, err := user.UserApplicationSVC.DomainSVC.HasActiveSession(ctx, apiKey.CreatedBy)
		if err != nil || !hasSess {
			return nil, nil
		}
		role, ok, err := user.UserApplicationSVC.DomainSVC.GetSpaceUserRole(ctx, apiKey.SpaceID, apiKey.CreatedBy)
		if err != nil || !ok {
			return nil, nil
		}
		if role == userentity.SpaceRoleViewer {
			// Strictly forbid space viewers from calling execute/clear /v1/* endpoints.
			apiKey.Scopes = []string{"workflows:read", "datasets:read", "datasets:retrieve"}
		} else if role == userentity.SpaceRoleEditor {
			apiKey.Scopes = []string{entity.DefaultAPIKeyScope}
		} else {
			return nil, nil
		}
		return apiKey, nil
	}
	return s.OpenAPIDomainSVC.Authenticate(ctx, plainToken)
}

func (s *OpenAuthApplicationService) TouchLastUsed(ctx context.Context, id int64) error {
	return s.OpenAPIDomainSVC.TouchLastUsed(ctx, id)
}

func (s *OpenAuthApplicationService) CreateWebImpersonationToken(userID, spaceID, durationSeconds int64) (string, int64, error) {
	return openapiauth.CreateWebImpersonationToken(userID, spaceID, durationSeconds)
}

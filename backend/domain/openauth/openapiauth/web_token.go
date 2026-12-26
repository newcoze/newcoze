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

package openapiauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/newcoze/newcoze/backend/domain/openauth/openapiauth/entity"
	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

const (
	// WebTokenPrefix marks short-lived tokens issued to the built-in web UI for
	// internal OpenAPI calls (chatflow debugging/chat), bound to a user + space.
	WebTokenPrefix = "nczweb_"
	// WebImpersonationIDBase keeps synthetic conversation/api-key ids clearly
	// separated from real database ids.
	WebImpersonationIDBase int64 = 1 << 60
	// WebTokenDefaultDurationSeconds is the default TTL for web impersonation tokens (5 minutes).
	WebTokenDefaultDurationSeconds int64 = 300
	// WebTokenMaxDurationSeconds is the maximum allowed TTL for web impersonation tokens (15 minutes).
	WebTokenMaxDurationSeconds int64 = 900
)

var webTokenSubKeyPurpose = []byte("newcoze-web-impersonation-token-v1")

type webTokenClaims struct {
	UserID  int64
	SpaceID int64
	Expiry  int64
}

func signWebTokenPayload(payload []byte) (string, error) {
	key, err := secretbox.DeriveSubKey(string(webTokenSubKeyPurpose))
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// CreateWebImpersonationToken issues a short-lived, signed, space-bound token for the web UI.
func CreateWebImpersonationToken(userID, spaceID, durationSeconds int64) (string, int64, error) {
	if userID <= 0 || spaceID <= 0 {
		return "", 0, errors.New("invalid user or space")
	}
	if durationSeconds <= 0 {
		durationSeconds = WebTokenDefaultDurationSeconds
	}
	if durationSeconds > WebTokenMaxDurationSeconds {
		durationSeconds = WebTokenMaxDurationSeconds
	}
	expiry := time.Now().Add(time.Duration(durationSeconds) * time.Second).Unix()
	payload := []byte(strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(spaceID, 10) + ":" + strconv.FormatInt(expiry, 10))
	sig, err := signWebTokenPayload(payload)
	if err != nil {
		return "", 0, err
	}
	token := WebTokenPrefix + base64.RawURLEncoding.EncodeToString(payload) + "." + sig
	return token, durationSeconds, nil
}

// AuthenticateWebToken verifies a signed web impersonation token.
func AuthenticateWebToken(token string) (*entity.ApiKey, error) {
	if !strings.HasPrefix(token, WebTokenPrefix) {
		return nil, nil
	}
	body := strings.TrimPrefix(token, WebTokenPrefix)
	parts := strings.Split(body, ".")
	if len(parts) != 2 {
		return nil, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, nil
	}
	expectedSig, err := signWebTokenPayload(payload)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(expectedSig), []byte(parts[1])) != 1 {
		return nil, nil
	}
	claims := strings.Split(string(payload), ":")
	if len(claims) != 3 {
		return nil, nil
	}
	userID, err1 := strconv.ParseInt(claims[0], 10, 64)
	spaceID, err2 := strconv.ParseInt(claims[1], 10, 64)
	expiry, err3 := strconv.ParseInt(claims[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || userID <= 0 || spaceID <= 0 {
		return nil, nil
	}
	if time.Now().Unix() > expiry {
		return nil, nil
	}
	return &entity.ApiKey{
		ID:          WebImpersonationIDBase + userID,
		SpaceID:     spaceID,
		Name:        "web_impersonation",
		Scopes:      []string{entity.DefaultAPIKeyScope},
		Status:      entity.ApiKeyStatusActive,
		ExpiredAtMs: expiry * 1000,
		CreatedBy:   userID,
	}, nil
}

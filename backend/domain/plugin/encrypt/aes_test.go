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

package encrypt

import (
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newcoze/newcoze/backend/pkg/secretbox"
)

func TestDecryptByAES(t *testing.T) {
	mockey.PatchConvey("unsafe encryption compatibility", t, func() {
		secret := "test_secret_1234"
		plaintext := []byte("test_plaintext")

		encrypted, err := UnsafeEncryptByAES(plaintext, secret)
		assert.NoError(t, err)

		decrypted, err := DecryptByAES(encrypted, secret)
		assert.NoError(t, err)
		assert.Equal(t, plaintext, decrypted)
	})

	mockey.PatchConvey("safe encryption", t, func() {
		secret := "test_secret_1234"
		plaintext := []byte("test_plaintext")

		encrypted, err := EncryptByAES(plaintext, secret)
		assert.NoError(t, err)

		decrypted, err := DecryptByAES(encrypted, secret)
		assert.NoError(t, err)
		assert.Equal(t, plaintext, decrypted)
	})
}

func TestDerivedSubKeysRoundTrip(t *testing.T) {
	require.NoError(t, secretbox.SetMasterKeyString("0123456789abcdef0123456789abcdef0123456789abcdef"))

	authKey, err := AuthSecret()
	require.NoError(t, err)
	stateKey, err := StateSecret()
	require.NoError(t, err)
	oauthKey, err := OAuthTokenSecret()
	require.NoError(t, err)

	require.Len(t, authKey, 32)
	require.Len(t, stateKey, 32)
	require.Len(t, oauthKey, 32)
	require.NotEqual(t, authKey, stateKey)
	require.NotEqual(t, stateKey, oauthKey)
	require.NotEqual(t, authKey, oauthKey)

	enc, err := EncryptByAES([]byte("top-secret-payload"), authKey)
	require.NoError(t, err)
	dec, err := DecryptByAES(enc, authKey)
	require.NoError(t, err)
	require.Equal(t, []byte("top-secret-payload"), dec)

	// Decrypting with a different domain-separated key must fail.
	_, err = DecryptByAES(enc, stateKey)
	require.Error(t, err)
}

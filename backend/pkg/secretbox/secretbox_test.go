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

package secretbox

import (
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecretboxRoundTripAndValidation(t *testing.T) {
	rawKey := make([]byte, 32)
	_, err := rand.Read(rawKey)
	require.NoError(t, err)

	require.ErrorIs(t, SetMasterKeyString(""), ErrKeyMissing)
	require.ErrorIs(t, SetMasterKeyString("too-short"), ErrKeyInvalid)

	require.NoError(t, SetMasterKeyString(base64.StdEncoding.EncodeToString(rawKey)))

	enc, err := Encrypt("sk-super-secret-value")
	require.NoError(t, err)
	assert.Contains(t, enc, EncryptedPrefix)
	assert.NotContains(t, enc, "sk-super-secret-value")

	// Encrypting already-encrypted payload is idempotent.
	enc2, err := Encrypt(enc)
	require.NoError(t, err)
	assert.Equal(t, enc, enc2)

	dec, err := Decrypt(enc)
	require.NoError(t, err)
	assert.Equal(t, "sk-super-secret-value", dec)

	// Empty strings pass through.
	emptyEnc, err := Encrypt("")
	require.NoError(t, err)
	assert.Empty(t, emptyEnc)
	emptyDec, err := Decrypt("")
	require.NoError(t, err)
	assert.Empty(t, emptyDec)

	// Non-prefixed payload is rejected.
	_, err = Decrypt("plaintext-secret")
	require.ErrorIs(t, err, ErrCiphertext)

	// Derived subkeys are domain-separated.
	k1, err := DeriveSubKey("session-hmac")
	require.NoError(t, err)
	k2, err := DeriveSubKey("other-purpose")
	require.NoError(t, err)
	assert.Len(t, k1, 32)
	assert.NotEqual(t, k1, k2)
}

func TestSecretboxRejectsPlaceholdersAndSupportsRotation(t *testing.T) {
	require.ErrorIs(t, SetMasterKeyString("CHANGE_ME_GENERATE_WITH_OPENSSL_RAND_HEX_32"), ErrKeyInvalid)
	require.ErrorIs(t, SetMasterKeyString("change-me-please-generate-a-real-key-1234"), ErrKeyInvalid)
	require.ErrorIs(t, SetMasterKeyString("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), ErrKeyInvalid)

	oldKey := make([]byte, 32)
	newKey := make([]byte, 32)
	_, err := rand.Read(oldKey)
	require.NoError(t, err)
	_, err = rand.Read(newKey)
	require.NoError(t, err)
	oldKeyB64 := base64.StdEncoding.EncodeToString(oldKey)
	newKeyB64 := base64.StdEncoding.EncodeToString(newKey)

	require.NoError(t, SetMasterKeyString(oldKeyB64))
	require.NoError(t, SetMasterKeyID("k1"))
	encOld, err := Encrypt("secret-before-rotation")
	require.NoError(t, err)
	assert.Contains(t, encOld, "enc:v1:k1:")

	// Rotate to k2 with k1 in fallback keyring.
	require.NoError(t, SetMasterKeyString(newKeyB64))
	require.NoError(t, SetMasterKeyID("k2"))
	require.NoError(t, SetFallbackKeysString("k1:"+oldKeyB64))

	decOld, err := Decrypt(encOld)
	require.NoError(t, err)
	assert.Equal(t, "secret-before-rotation", decOld)

	encNew, err := Encrypt("secret-after-rotation")
	require.NoError(t, err)
	assert.Contains(t, encNew, "enc:v1:k2:")
	decNew, err := Decrypt(encNew)
	require.NoError(t, err)
	assert.Equal(t, "secret-after-rotation", decNew)
}

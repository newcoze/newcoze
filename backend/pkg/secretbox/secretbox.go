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

// Package secretbox provides AES-256-GCM authenticated encryption and domain-separated
// sub-key derivation backed by the mandatory CONFIG_ENCRYPT_KEY environment variable.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const (
	EnvKey          = "CONFIG_ENCRYPT_KEY"
	EncryptedPrefix = "enc:v1:"
)

var (
	ErrKeyMissing = errors.New("CONFIG_ENCRYPT_KEY environment variable is required")
	ErrKeyInvalid = errors.New("CONFIG_ENCRYPT_KEY must be a base64-encoded 32-byte key or at least 32 raw bytes")
	ErrCiphertext = errors.New("invalid encrypted payload")

	mu        sync.RWMutex
	masterKey []byte
)

// InitFromEnv loads and validates CONFIG_ENCRYPT_KEY. Call during server startup
// so missing/invalid encryption keys fail fast.
func InitFromEnv() error {
	raw := strings.TrimSpace(os.Getenv(EnvKey))
	return SetMasterKeyString(raw)
}

// SetMasterKeyString validates and configures the master encryption key from a string
// (standard/URL base64 encoding of 32 bytes, or raw UTF-8 string of >= 32 bytes).
func SetMasterKeyString(raw string) error {
	if raw == "" {
		return ErrKeyMissing
	}
	var key []byte
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		key = decoded
	} else if decoded, err := base64.RawStdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		key = decoded
	} else if len(raw) >= 32 {
		// Derive fixed 32-byte key from high-entropy raw string via SHA-256.
		sum := sha256.Sum256([]byte(raw))
		key = sum[:]
	} else {
		return ErrKeyInvalid
	}

	mu.Lock()
	masterKey = append([]byte(nil), key...)
	mu.Unlock()
	return nil
}

func getKey() ([]byte, error) {
	mu.RLock()
	k := masterKey
	mu.RUnlock()
	if len(k) != 32 {
		return nil, ErrKeyMissing
	}
	return k, nil
}

// DeriveSubKey returns a domain-separated 32-byte key via HMAC-SHA256(masterKey, purpose).
func DeriveSubKey(purpose string) ([]byte, error) {
	k, err := getKey()
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, k)
	mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

// Encrypt encrypts plaintext and returns a tagged base64 string ("enc:v1:...").
// Empty strings pass through unchanged.
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if strings.HasPrefix(plaintext, EncryptedPrefix) {
		return plaintext, nil
	}
	k, err := getKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return EncryptedPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a string created by Encrypt.
// Empty strings pass through unchanged; strings without EncryptedPrefix return ErrCiphertext
// only if strict, or the plaintext as-is when reading legacy unencrypted values?
// Greenfield policy: reject tampered payloads; pass through empty strings only.
func Decrypt(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, EncryptedPrefix) {
		return "", fmt.Errorf("%w: missing prefix", ErrCiphertext)
	}
	k, err := getKey()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, EncryptedPrefix))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCiphertext, err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", ErrCiphertext
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCiphertext, err)
	}
	return string(plain), nil
}

// RandomHex generates n random bytes encoded as lowercase hex.
func RandomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	const digits = "0123456789abcdef"
	out := make([]byte, n*2)
	for i, b := range buf {
		out[i*2] = digits[b>>4]
		out[i*2+1] = digits[b&0x0f]
	}
	return string(out), nil
}

// MaskSecret masks a configured secret for API responses while keeping a short
// recognisable prefix/suffix. Empty values stay empty.
func MaskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "******"
	}
	return s[:3] + "***" + s[len(s)-4:]
}

// IsMaskedOrEmpty reports whether s is empty or a masked placeholder produced by
// MaskSecret (used to decide whether a saved config should keep the stored secret).
func IsMaskedOrEmpty(s string) bool {
	return s == "" || strings.Contains(s, "***")
}

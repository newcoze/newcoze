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
	EnvKeyID        = "CONFIG_ENCRYPT_KEY_ID"
	EnvFallbackKeys = "CONFIG_ENCRYPT_FALLBACK_KEYS"
	DefaultKeyID    = "k1"
	EncryptedPrefix = "enc:v1:"
)

var (
	ErrKeyMissing = errors.New("CONFIG_ENCRYPT_KEY environment variable is required")
	ErrKeyInvalid = errors.New("CONFIG_ENCRYPT_KEY must be a high-entropy base64-encoded 32-byte key or at least 32 raw bytes")
	ErrCiphertext = errors.New("invalid encrypted payload")

	mu            sync.RWMutex
	masterKey     []byte
	masterKeyID   = DefaultKeyID
	fallbackKeys  = map[string][]byte{}
	fallbackOrder []string
)

// InitFromEnv loads and validates CONFIG_ENCRYPT_KEY, optional CONFIG_ENCRYPT_KEY_ID,
// and optional CONFIG_ENCRYPT_FALLBACK_KEYS. Call during server startup so missing or
// invalid encryption keys fail fast.
func InitFromEnv() error {
	raw := strings.TrimSpace(os.Getenv(EnvKey))
	if err := SetMasterKeyString(raw); err != nil {
		return err
	}
	kid := strings.TrimSpace(os.Getenv(EnvKeyID))
	if kid == "" {
		kid = DefaultKeyID
	}
	if err := SetMasterKeyID(kid); err != nil {
		return err
	}
	if fb := strings.TrimSpace(os.Getenv(EnvFallbackKeys)); fb != "" {
		if err := SetFallbackKeysString(fb); err != nil {
			return err
		}
	} else {
		mu.Lock()
		fallbackKeys = map[string][]byte{}
		fallbackOrder = nil
		mu.Unlock()
	}
	return nil
}

// SetMasterKeyID configures the active key ID embedded into newly encrypted payloads.
func SetMasterKeyID(kid string) error {
	kid = strings.TrimSpace(kid)
	if kid == "" || strings.ContainsAny(kid, ":, \t\r\n") {
		return fmt.Errorf("%w: invalid key id %q", ErrKeyInvalid, kid)
	}
	mu.Lock()
	masterKeyID = kid
	mu.Unlock()
	return nil
}

func parseKeyString(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrKeyMissing
	}
	upper := strings.ToUpper(raw)
	if strings.Contains(upper, "CHANGE_ME") || strings.Contains(upper, "CHANGE-ME") {
		return nil, fmt.Errorf("%w: placeholder key is not allowed", ErrKeyInvalid)
	}
	// Reject trivial low-entropy strings (e.g. all-same-char "aaaa...").
	uniq := make(map[rune]struct{}, 8)
	for _, r := range raw {
		uniq[r] = struct{}{}
		if len(uniq) >= 4 {
			break
		}
	}
	if len(uniq) < 4 {
		return nil, fmt.Errorf("%w: key has insufficient entropy", ErrKeyInvalid)
	}

	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if len(raw) >= 32 {
		// Derive fixed 32-byte key from high-entropy raw string via SHA-256.
		sum := sha256.Sum256([]byte(raw))
		return sum[:], nil
	}
	return nil, ErrKeyInvalid
}

// SetMasterKeyString validates and configures the master encryption key from a string
// (standard/URL base64 encoding of 32 bytes, or raw UTF-8 string of >= 32 bytes).
func SetMasterKeyString(raw string) error {
	key, err := parseKeyString(raw)
	if err != nil {
		return err
	}
	mu.Lock()
	masterKey = append([]byte(nil), key...)
	mu.Unlock()
	return nil
}

// SetFallbackKeysString configures comma-separated "kid:key" fallback keys used for
// decrypting payloads encrypted under previous master keys during key rotation.
func SetFallbackKeysString(raw string) error {
	parsed := make(map[string][]byte)
	var order []string
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		kid, keyStr, ok := strings.Cut(entry, ":")
		kid = strings.TrimSpace(kid)
		keyStr = strings.TrimSpace(keyStr)
		if !ok || kid == "" || strings.ContainsAny(kid, ":, \t\r\n") {
			return fmt.Errorf("%w: malformed fallback key entry", ErrKeyInvalid)
		}
		k, err := parseKeyString(keyStr)
		if err != nil {
			return fmt.Errorf("invalid fallback key %q: %w", kid, err)
		}
		if _, exists := parsed[kid]; !exists {
			order = append(order, kid)
		}
		parsed[kid] = k
	}
	mu.Lock()
	fallbackKeys = parsed
	fallbackOrder = order
	mu.Unlock()
	return nil
}

func getKey() ([]byte, string, error) {
	mu.RLock()
	k := masterKey
	kid := masterKeyID
	mu.RUnlock()
	if len(k) != 32 {
		return nil, "", ErrKeyMissing
	}
	if kid == "" {
		kid = DefaultKeyID
	}
	return k, kid, nil
}

// DeriveSubKey returns a domain-separated 32-byte key via HMAC-SHA256(masterKey, purpose).
func DeriveSubKey(purpose string) ([]byte, error) {
	k, _, err := getKey()
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, k)
	mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

// Encrypt encrypts plaintext and returns a tagged base64 string ("enc:v1:<kid>:<base64>").
// Empty strings pass through unchanged.
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if strings.HasPrefix(plaintext, EncryptedPrefix) {
		return plaintext, nil
	}
	k, kid, err := getKey()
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
	return EncryptedPrefix + kid + ":" + base64.StdEncoding.EncodeToString(sealed), nil
}

func openGCM(k []byte, raw []byte) (string, error) {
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

// Decrypt decrypts a string created by Encrypt, supporting both "enc:v1:<kid>:<base64>"
// and legacy "enc:v1:<base64>" envelopes across the active key and fallback keyring.
func Decrypt(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, EncryptedPrefix) {
		return "", fmt.Errorf("%w: missing prefix", ErrCiphertext)
	}
	rest := strings.TrimPrefix(ciphertext, EncryptedPrefix)

	mu.RLock()
	primary := masterKey
	primaryID := masterKeyID
	fbMap := fallbackKeys
	fbOrder := fallbackOrder
	mu.RUnlock()

	if len(primary) != 32 {
		return "", ErrKeyMissing
	}

	if kid, b64, hasKID := strings.Cut(rest, ":"); hasKID {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrCiphertext, err)
		}
		if kid == primaryID {
			if plain, err := openGCM(primary, raw); err == nil {
				return plain, nil
			}
		}
		if fk, ok := fbMap[kid]; ok {
			if plain, err := openGCM(fk, raw); err == nil {
				return plain, nil
			}
		}
		// If key ID changed during rotation without updating the tag, try primary as last resort.
		if kid != primaryID {
			if plain, err := openGCM(primary, raw); err == nil {
				return plain, nil
			}
		}
		return "", fmt.Errorf("%w: decryption failed for key id %q", ErrCiphertext, kid)
	}

	// Legacy format: enc:v1:<base64> (no key ID).
	raw, err := base64.StdEncoding.DecodeString(rest)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCiphertext, err)
	}
	if plain, err := openGCM(primary, raw); err == nil {
		return plain, nil
	}
	for _, kid := range fbOrder {
		if fk, ok := fbMap[kid]; ok {
			if plain, err := openGCM(fk, raw); err == nil {
				return plain, nil
			}
		}
	}
	return "", fmt.Errorf("%w: decryption failed", ErrCiphertext)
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

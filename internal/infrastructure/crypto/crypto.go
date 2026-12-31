// Package crypto encrypts key codes with AES-256-GCM.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

const keySize = 32

var ErrInvalidKey = errors.New("encryption key must be 64 hex characters (openssl rand -hex 32)")

type Cipher struct {
	aead    cipher.AEAD
	hashKey []byte
}

func New(hexKey string) (*Cipher, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil || len(key) != keySize {
		return nil, ErrInvalidKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto.New: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("crypto.New: %w", err)
	}
	// Encrypting and hashing with the same key is bad practice, so the hash gets its own.
	hashKey, err := hkdf.Key(sha256.New, key, nil, "key code hash", keySize)
	if err != nil {
		return nil, fmt.Errorf("crypto.New: %w", err)
	}
	return &Cipher{aead: aead, hashKey: hashKey}, nil
}

// Encrypt returns the random nonce followed by the ciphertext.
func (c *Cipher) Encrypt(code string) []byte {
	return c.aead.Seal(nil, nil, []byte(code), nil)
}

func (c *Cipher) Decrypt(encrypted []byte) (string, error) {
	code, err := c.aead.Open(nil, nil, encrypted, nil)
	if err != nil {
		return "", fmt.Errorf("crypto.Decrypt: %w", err)
	}
	return string(code), nil
}

// Hash is the same for equal codes, unlike Encrypt, so the database can refuse duplicates.
func (c *Cipher) Hash(code string) string {
	mac := hmac.New(sha256.New, c.hashKey)
	mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

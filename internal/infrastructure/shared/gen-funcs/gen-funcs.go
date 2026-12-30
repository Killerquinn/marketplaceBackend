// Package genfuncs generates random codes, tokens and usernames.
package genfuncs

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
)

func GenerateCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func GenerateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never returns an error since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

func GenerateUsername() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "user_" + hex.EncodeToString(b)
}

// Package hashfuncs hashes tokens and codes before they are stored or looked up.
package hashfuncs

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// HashCode includes the email, so a hash is only valid for that email.
func HashCode(secret, email, code string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(email + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

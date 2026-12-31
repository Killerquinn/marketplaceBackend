package crypto

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func newCipher(t *testing.T, digit string) *Cipher {
	t.Helper()
	c, err := New(strings.Repeat(digit, 64))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEncryptAndDecrypt(t *testing.T) {
	const code = "AAAAA-BBBBB-CCCCC"
	c := newCipher(t, "a")

	first, second := c.Encrypt(code), c.Encrypt(code)
	if bytes.Equal(first, second) {
		t.Error("the nonce is not random")
	}
	if bytes.Contains(first, []byte(code)) {
		t.Error("the code is readable")
	}
	if len(first) != 12+len(code)+16 {
		t.Errorf("length = %d, want nonce + code + tag", len(first))
	}
	if got, err := c.Decrypt(first); err != nil || got != code {
		t.Errorf("got %q, %v", got, err)
	}

	changed := bytes.Clone(first)
	changed[len(changed)-1] ^= 1
	for name, encrypted := range map[string][]byte{"changed": changed, "short": {1, 2}, "empty": nil} {
		if _, err := c.Decrypt(encrypted); err == nil {
			t.Errorf("%s was decrypted", name)
		}
	}
	if _, err := newCipher(t, "b").Decrypt(first); err == nil {
		t.Error("decrypted with another key")
	}
}

func TestHash(t *testing.T) {
	c := newCipher(t, "a")
	if c.Hash("x") != c.Hash("x") || c.Hash("x") == c.Hash("y") {
		t.Error("equal codes need equal hashes, different codes different ones")
	}
	if c.Hash("x") == newCipher(t, "b").Hash("x") {
		t.Error("the key is ignored")
	}
}

func TestInvalidKeys(t *testing.T) {
	for _, key := range []string{"", "abc", strings.Repeat("a", 32), strings.Repeat("z", 64), strings.Repeat("a", 66)} {
		if _, err := New(key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
}

package hashfuncs

import "testing"

func TestHashToken(t *testing.T) {
	// Known SHA-256 of "abc".
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestHashCodeDependsOnEveryInput(t *testing.T) {
	base := HashCode("secret", "john@test.com", "123456")

	if HashCode("secret", "john@test.com", "123456") != base {
		t.Error("same input gave a different hash")
	}
	if HashCode("other", "john@test.com", "123456") == base {
		t.Error("secret is ignored")
	}
	if HashCode("secret", "other@test.com", "123456") == base {
		t.Error("email is ignored")
	}
	if HashCode("secret", "john@test.com", "654321") == base {
		t.Error("code is ignored")
	}
}

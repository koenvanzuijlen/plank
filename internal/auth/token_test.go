package auth

import "testing"

// TestHashSessionToken checks that the hash is plain SHA-256 in hex.
// The expected value is the SHA-256 test vector for "abc" from FIPS 180-2.
func TestHashSessionToken(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashSessionToken("abc"); got != want {
		t.Errorf("HashSessionToken(%q) = %q, want %q", "abc", got, want)
	}
}

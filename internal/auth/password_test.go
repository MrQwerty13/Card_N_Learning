package auth

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("secret-проверка1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("hash format = %q", hash)
	}
	if !VerifyPassword(hash, "secret-проверка1") {
		t.Error("correct password rejected")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Error("wrong password accepted")
	}
	if VerifyPassword(hash, "") {
		t.Error("empty password accepted")
	}
}

func TestPasswordHashesDiffer(t *testing.T) {
	a, _ := HashPassword("same-password")
	b, _ := HashPassword("same-password")
	if a == b {
		t.Error("two hashes of the same password are identical (no salt)")
	}
	if !VerifyPassword(a, "same-password") || !VerifyPassword(b, "same-password") {
		t.Error("both hashes must verify")
	}
}

func TestVerifyMalformed(t *testing.T) {
	for _, bad := range []string{
		"",
		"plaintext",
		"pbkdf2-sha256$abc$salt$key",
		"pbkdf2-sha256$100$!!!$!!!",
		"bcrypt$10$x$y",
		"pbkdf2-sha256$100$bm9wZQ$bm9wZQ", // decodes, but wrong key
	} {
		if VerifyPassword(bad, "secret") {
			t.Errorf("malformed hash accepted: %q", bad)
		}
	}
}

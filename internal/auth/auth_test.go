// Azad — medyait · designed by Saeed

package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h := HashPassword("s3cret-pass")
	if !strings.HasPrefix(h, "pbkdf2$") || strings.Contains(h, "s3cret") {
		t.Fatalf("bad hash format: %s", h)
	}
	if !CheckPassword("s3cret-pass", h) || CheckPassword("s3cret-pasS", h) || CheckPassword("", h) {
		t.Fatal("password verification wrong")
	}
	if h == HashPassword("s3cret-pass") {
		t.Fatal("hashes must be salted")
	}
	for _, bad := range []string{"", "x", "pbkdf2$1$a$b", "pbkdf2$999999999$AAAA$AAAA", "md5$1$a$b"} {
		if CheckPassword("x", bad) {
			t.Errorf("accepted malformed hash %q", bad)
		}
	}
}

func TestToken(t *testing.T) {
	tok := NewToken("secret", "admin", time.Hour)
	if u, ok := ParseToken("secret", tok); !ok || u != "admin" {
		t.Fatal("valid token rejected")
	}
	if _, ok := ParseToken("other-secret", tok); ok {
		t.Fatal("token verified with the wrong secret")
	}
	if _, ok := ParseToken("secret", NewToken("secret", "admin", -time.Second)); ok {
		t.Fatal("expired token accepted")
	}
	parts := strings.Split(tok, ".")
	if _, ok := ParseToken("secret", "x"+parts[0]+"."+parts[1]); ok {
		t.Fatal("tampered payload accepted")
	}
	if _, ok := ParseToken("", tok); ok {
		t.Fatal("empty secret must never validate")
	}
	if len(RandString(16)) != 16 || UUID() == UUID() {
		t.Fatal("random helpers broken")
	}
}

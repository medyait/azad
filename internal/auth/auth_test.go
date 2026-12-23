// Azad — MedyaIT · designed by Saeed

package auth

import (
	"strings"
	"testing"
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

func TestRandomHelpers(t *testing.T) {
	if len(RandString(16)) != 16 || UUID() == UUID() {
		t.Fatal("random helpers broken")
	}
}

func TestOldHashesStillWorkAndAreMarkedForReplacement(t *testing.T) {
	keep := Iterations
	defer func() { Iterations = keep }()
	Iterations = 120000 // what versions before 2.8.0 used
	old := HashPassword("s3cret-pass")
	Iterations = keep
	if !CheckPassword("s3cret-pass", old) || !NeedsRehash(old) {
		t.Fatal("an old hash must verify and be marked for replacement")
	}
	if NeedsRehash(HashPassword("s3cret-pass")) {
		t.Fatal("a new hash must not be marked")
	}
}

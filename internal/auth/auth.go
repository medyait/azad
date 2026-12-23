// Azad — MedyaIT · designed by Saeed

// Package auth: password hashing (PBKDF2-HMAC-SHA256), signed session tokens, random helpers.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const iters = 120000

var b64 = base64.RawStdEncoding

// RandString returns a random alphanumeric string of length n.
func RandString(n int) string {
	const al = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = al[int(b[i])%len(al)]
	}
	return string(b)
}

// UUID returns a random RFC 4122 v4 UUID.
func UUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func pbkdf2(pw, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, pw)
	hl := prf.Size()
	n := (keyLen + hl - 1) / hl
	var dk []byte
	buf := make([]byte, 4)
	for blk := 1; blk <= n; blk++ {
		prf.Reset()
		prf.Write(salt)
		buf[0], buf[1], buf[2], buf[3] = byte(blk>>24), byte(blk>>16), byte(blk>>8), byte(blk)
		prf.Write(buf)
		u := prf.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// HashPassword returns "pbkdf2$iters$salt$hash".
func HashPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	h := pbkdf2([]byte(pw), salt, iters, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iters, b64.EncodeToString(salt), b64.EncodeToString(h))
}

// CheckPassword verifies pw against a HashPassword result in constant time.
func CheckPassword(pw, enc string) bool {
	p := strings.Split(enc, "$")
	if len(p) != 4 || p[0] != "pbkdf2" {
		return false
	}
	n, err := strconv.Atoi(p[1])
	if err != nil || n < 1 || n > 5_000_000 {
		return false
	}
	salt, e1 := b64.DecodeString(p[2])
	want, e2 := b64.DecodeString(p[3])
	if e1 != nil || e2 != nil || len(want) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(pbkdf2([]byte(pw), salt, n, len(want)), want) == 1
}

func sign(secret, payload string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(payload))
	return m.Sum(nil)
}

// NewToken creates a signed session token valid for ttl.
func NewToken(secret, user string, ttl time.Duration) string {
	payload := fmt.Sprintf("%s|%d", user, time.Now().Add(ttl).Unix())
	return b64.EncodeToString([]byte(payload)) + "." + b64.EncodeToString(sign(secret, payload))
}

// ParseToken validates a token and returns the username.
func ParseToken(secret, tok string) (string, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 || secret == "" {
		return "", false
	}
	pb, e1 := b64.DecodeString(parts[0])
	sig, e2 := b64.DecodeString(parts[1])
	if e1 != nil || e2 != nil || !hmac.Equal(sig, sign(secret, string(pb))) {
		return "", false
	}
	s := string(pb)
	i := strings.LastIndex(s, "|")
	if i < 0 {
		return "", false
	}
	exp, err := strconv.ParseInt(s[i+1:], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	return s[:i], true
}

package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 authenticator apps use HMAC-SHA1
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Two-factor login with a time-based one-time password (RFC 6238: HMAC-SHA1, 6 digits, 30 seconds), the
// kind every authenticator app (Google Authenticator, Aegis, Microsoft Authenticator, 2FAS, ...) reads.

const (
	totpPeriod = 30
	totpDigits = 6
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a fresh 160-bit secret in base32, the form an authenticator app expects.
func NewTOTPSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic("auth: no randomness: " + err.Error())
	}
	return b32.EncodeToString(b)
}

// TOTPStep is the 30-second counter a moment belongs to.
func TOTPStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// TOTPCode computes the code of one counter value.
func TOTPCode(secret string, step int64) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", "")))
	if err != nil || len(key) == 0 {
		return "", fmt.Errorf("bad two-factor secret")
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	h := hmac.New(sha1.New, key)
	h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < totpDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", totpDigits, n%mod), nil
}

// CheckTOTP accepts the code of the current step or the one before or after it (clocks drift). A step at or
// below lastStep is refused, so a code that was already used once cannot be used again. On success it
// returns the step the code belonged to; the caller stores it as the new lastStep.
func CheckTOTP(secret, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0, false
	}
	cur := TOTPStep(now)
	var hit int64
	found := false
	for _, d := range []int64{-1, 0, 1} { // all three are always computed: the time taken does not say which matched
		want, err := TOTPCode(secret, cur+d)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && cur+d > lastStep && !found {
			hit, found = cur+d, true
		}
	}
	return hit, found
}

// TOTPURI is the otpauth:// address an authenticator app reads from the QR code.
func TOTPURI(issuer, account, secret string) string {
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", issuer)
	v.Set("algorithm", "SHA1")
	v.Set("digits", fmt.Sprint(totpDigits))
	v.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) + "?" + v.Encode()
}

// recoveryAlphabet has no 0/O/1/I/L, so a code written on paper is not misread.
const recoveryAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NewRecoveryCodes returns n one-time codes like "K7M2-9QXT". Each is used once in place of the app's code,
// for the day the phone is lost.
func NewRecoveryCodes(n int) []string {
	out := make([]string, n)
	for i := range out {
		b := make([]byte, 8)
		if _, err := rand.Read(b); err != nil {
			panic("auth: no randomness: " + err.Error())
		}
		var sb strings.Builder
		for k, c := range b {
			if k == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(c)%len(recoveryAlphabet)])
		}
		out[i] = sb.String()
	}
	return out
}

// NormRecovery turns whatever was typed ("k7m2 9qxt") into the stored form ("K7M2-9QXT"); "" if it cannot be one.
func NormRecovery(s string) string {
	s = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
	if len(s) != 8 {
		return ""
	}
	for _, c := range s {
		if !strings.ContainsRune(recoveryAlphabet, c) {
			return ""
		}
	}
	return s[:4] + "-" + s[4:]
}

// HashRecovery is what is kept in the database instead of the code itself.
func HashRecovery(code string) string {
	h := sha256.Sum256([]byte(NormRecovery(code)))
	return hex.EncodeToString(h[:])
}

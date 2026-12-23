package auth

import (
	"strings"
	"testing"
	"time"
)

// The SHA-1 test vectors of RFC 6238, appendix B. The RFC lists 8 digits; a 6-digit code is the last six.
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // base32 of the ASCII string 12345678901234567890

func TestTOTPMatchesRFC6238(t *testing.T) {
	for _, v := range []struct {
		unix int64
		want string
	}{
		{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"},
	} {
		got, err := TOTPCode(rfcSecret, TOTPStep(time.Unix(v.unix, 0)))
		if err != nil || got != v.want {
			t.Errorf("t=%d: got %q (err %v), want %q", v.unix, got, err, v.want)
		}
	}
}

func TestCheckTOTPWindowAndReplay(t *testing.T) {
	now := time.Unix(1111111111, 0)
	step := TOTPStep(now)
	code, _ := TOTPCode(rfcSecret, step)
	if s, ok := CheckTOTP(rfcSecret, code, now, 0); !ok || s != step {
		t.Fatalf("the current code must pass, got step %d ok=%v", s, ok)
	}
	// one step either side is allowed (clock drift) ...
	prev, _ := TOTPCode(rfcSecret, step-1)
	next, _ := TOTPCode(rfcSecret, step+1)
	if _, ok := CheckTOTP(rfcSecret, prev, now, 0); !ok {
		t.Error("the previous step must pass")
	}
	if _, ok := CheckTOTP(rfcSecret, next, now, 0); !ok {
		t.Error("the next step must pass")
	}
	// ... two are not
	far, _ := TOTPCode(rfcSecret, step+2)
	if _, ok := CheckTOTP(rfcSecret, far, now, 0); ok {
		t.Error("a code two steps away must fail")
	}
	old, _ := TOTPCode(rfcSecret, step-2)
	if _, ok := CheckTOTP(rfcSecret, old, now, 0); ok {
		t.Error("a code two steps back must fail")
	}
	// a code that was already used cannot be used again, nor an older one
	if _, ok := CheckTOTP(rfcSecret, code, now, step); ok {
		t.Error("replaying the code of the last accepted step must fail")
	}
	if _, ok := CheckTOTP(rfcSecret, prev, now, step); ok {
		t.Error("an older step than the last accepted one must fail")
	}
	// a newer step than the last accepted one still passes
	if _, ok := CheckTOTP(rfcSecret, next, now, step); !ok {
		t.Error("a newer step must still pass after the current one was used")
	}
}

func TestCheckTOTPRejectsJunk(t *testing.T) {
	now := time.Unix(1111111111, 0)
	for _, c := range []string{"", "12345", "1234567", "abcdef", "05047", "0504711", "      "} {
		if _, ok := CheckTOTP(rfcSecret, c, now, 0); ok {
			t.Errorf("%q must not pass", c)
		}
	}
	if _, ok := CheckTOTP("not base32 !!", "050471", now, 0); ok {
		t.Error("a broken secret must not pass")
	}
	// spaces typed by the user ("050 471") are fine
	if _, ok := CheckTOTP(rfcSecret, " 050 471 ", now, 0); !ok {
		t.Error("spaces inside the code must be ignored")
	}
}

func TestTOTPSecretAndURI(t *testing.T) {
	a, b := NewTOTPSecret(), NewTOTPSecret()
	if a == b || len(a) != 32 || strings.Trim(a, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		t.Fatalf("secrets must be random 160-bit base32: %q %q", a, b)
	}
	u := TOTPURI("Azad", "owner@panel", a)
	for _, want := range []string{"otpauth://totp/Azad:owner@panel?", "secret=" + a, "issuer=Azad", "digits=6", "period=30"} {
		if !strings.Contains(u, want) {
			t.Errorf("uri %q lacks %q", u, want)
		}
	}
}

func TestRecoveryCodes(t *testing.T) {
	cs := NewRecoveryCodes(8)
	seen := map[string]bool{}
	for _, c := range cs {
		if len(c) != 9 || c[4] != '-' || NormRecovery(c) != c {
			t.Errorf("odd code %q", c)
		}
		if seen[c] {
			t.Errorf("duplicate code %q", c)
		}
		seen[c] = true
	}
	c := cs[0]
	// typed in lower case, with a space or without the dash, it is the same code
	for _, typed := range []string{strings.ToLower(c), strings.Replace(c, "-", " ", 1), strings.Replace(c, "-", "", 1)} {
		if HashRecovery(typed) != HashRecovery(c) {
			t.Errorf("%q must hash like %q", typed, c)
		}
	}
	if HashRecovery(cs[0]) == HashRecovery(cs[1]) {
		t.Error("different codes must hash differently")
	}
	for _, bad := range []string{"", "1234", "ABCD-EFG0", "ABCD-EFGHI"} { // 0 and a wrong length are not in the alphabet
		if NormRecovery(bad) != "" {
			t.Errorf("%q must not be a code", bad)
		}
	}
}

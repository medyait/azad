package tgapp

import (
	"crypto/ed25519"
	"net/url"
	"strings"
	"testing"
	"time"
)

const tok = "123456:ABC-test-token"

var now = time.Unix(1_800_000_000, 0)

func TestVerifyAccepts(t *testing.T) {
	d := Sign(tok, User{ID: 42, Username: "saeed"}, now.Add(-time.Minute))
	u, err := Verify(d, tok, time.Hour, now)
	if err != nil || u.ID != 42 || u.Username != "saeed" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestVerifyRejects(t *testing.T) {
	good := Sign(tok, User{ID: 42}, now.Add(-time.Minute))
	v, _ := url.ParseQuery(good)

	other := Sign("999:other", User{ID: 42}, now.Add(-time.Minute))
	swapped := url.Values{}
	for k, x := range v {
		swapped[k] = x
	}
	swapped.Set("user", `{"id":7}`) // someone else's id under the same signature

	hashless := url.Values{}
	for k, x := range v {
		if k != "hash" {
			hashless[k] = x
		}
	}
	cases := []struct {
		name, data, token string
		age               time.Duration
		want              error
	}{
		{"wrong bot token", good, "999:other", time.Hour, ErrBad},
		{"signed by another bot", other, tok, time.Hour, ErrBad},
		{"changed user id", swapped.Encode(), tok, time.Hour, ErrBad},
		{"no hash", hashless.Encode(), tok, time.Hour, ErrBad},
		{"too old", good, tok, 30 * time.Second, ErrExpired},
		{"empty", "", tok, time.Hour, ErrBad},
		{"garbage", "hello", tok, time.Hour, ErrBad},
		{"no token configured", good, "", time.Hour, ErrNoToken},
		{"huge", strings.Repeat("a", 9000), tok, time.Hour, ErrBad},
	}
	for _, c := range cases {
		if _, err := Verify(c.data, c.token, c.age, now); err != c.want {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
	// launch data signed in the future (clock tricks) is refused
	fut := Sign(tok, User{ID: 42}, now.Add(time.Hour))
	if _, err := Verify(fut, tok, 24*time.Hour, now); err != ErrBad {
		t.Errorf("future auth_date: %v", err)
	}
}

// The signature must cover fields this code does not know about (Telegram adds some over time), and
// must not depend on parameter order.
func TestVerifyCoversUnknownFields(t *testing.T) {
	d := Sign(tok, User{ID: 42}, now)
	v, _ := url.ParseQuery(d)
	v.Set("signature", "extra-field-added-after-signing")
	if _, err := Verify(v.Encode(), tok, time.Hour, now); err != ErrBad {
		t.Fatalf("an added field must break the signature, got %v", err)
	}
}

// Admin access rests on Telegram's own signature, which the bot token cannot produce.
func TestTelegramSignature(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	keep := TelegramKey
	defer func() { TelegramKey = keep }()
	TelegramKey = pub
	u := User{ID: 42}
	good := SignWith(priv, tok, u, now)
	if err := VerifyTelegram(good, tok); err != nil {
		t.Fatalf("real signature refused: %v", err)
	}
	if _, err := Verify(good, tok, time.Hour, now); err != nil {
		t.Fatalf("the usual check must accept it too: %v", err)
	}
	if err := VerifyTelegram(Sign(tok, u, now), tok); err != ErrOldApp {
		t.Errorf("no signature: %v", err)
	}
	_, other, _ := ed25519.GenerateKey(nil)
	if err := VerifyTelegram(SignWith(other, tok, u, now), tok); err != ErrBad {
		t.Errorf("someone else's key: %v", err)
	}
	if err := VerifyTelegram(good, "654321:other-bot"); err != ErrBad {
		t.Errorf("launch data of another bot: %v", err)
	}
	v, _ := url.ParseQuery(good)
	v.Set("user", `{"id":7}`)
	if err := VerifyTelegram(v.Encode(), tok); err != ErrBad {
		t.Errorf("changed user: %v", err)
	}
}

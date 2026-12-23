// Azad — MedyaIT · designed by Saeed

// Package tgapp checks who is opening the Telegram mini app.
//
// Telegram hands the page a signed string (initData) when it opens it. The signature is an HMAC
// made with a key derived from the bot token, so only Telegram (or someone holding the token)
// can produce a valid one. The page sends it with every request and the server checks it again each time:
// there is no cookie and no server-side session.
package tgapp

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// User is the Telegram account that opened the app.
type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	Language  string `json:"language_code"`
}

var (
	ErrNoToken = errors.New("bot token is not set")
	ErrBad     = errors.New("invalid Telegram launch data")
	ErrExpired = errors.New("Telegram launch data is too old; reopen the app")
)

// Verify checks initData against the bot token and returns the user. maxAge limits how long ago
// Telegram signed it. The check follows https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func Verify(initData, botToken string, maxAge time.Duration, now time.Time) (User, error) {
	var u User
	if botToken == "" {
		return u, ErrNoToken
	}
	if len(initData) == 0 || len(initData) > 8192 {
		return u, ErrBad
	}
	vals, err := url.ParseQuery(initData)
	if err != nil {
		return u, ErrBad
	}
	got := vals.Get("hash")
	if got == "" {
		return u, ErrBad
	}
	var lines []string
	for k, v := range vals {
		if k == "hash" {
			continue
		}
		lines = append(lines, k+"="+v[0])
	}
	sort.Strings(lines)
	secret := mac([]byte("WebAppData"), []byte(botToken))
	want := hex.EncodeToString(mac(secret, []byte(strings.Join(lines, "\n"))))
	if !hmac.Equal([]byte(want), []byte(strings.ToLower(got))) {
		return u, ErrBad
	}
	sec, err := strconv.ParseInt(vals.Get("auth_date"), 10, 64)
	if err != nil || sec <= 0 {
		return u, ErrBad
	}
	at := time.Unix(sec, 0)
	if now.Sub(at) > maxAge {
		return u, ErrExpired
	}
	if at.Sub(now) > 5*time.Minute {
		return u, ErrBad
	}
	if json.Unmarshal([]byte(vals.Get("user")), &u) != nil || u.ID == 0 {
		return User{}, ErrBad
	}
	return u, nil
}

// TelegramKey is Telegram's own public key for mini app launch data ("validating data for third-party use" in the
// Bot API documentation). A variable only so tests can sign with a key of their own.
var TelegramKey = mustKey("e7bf03a2fa4602af4580703d88dda5bb59f32ed8b02a56c187fe7d34caed242d")

func mustKey(h string) ed25519.PublicKey {
	b, err := hex.DecodeString(h)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("tgapp: bad public key")
	}
	return b
}

// ErrOldApp means the launch data lacks Telegram's own signature: the Telegram app is from before late 2024.
var ErrOldApp = errors.New("update your Telegram app: this version does not send the signature admins need")

// VerifyTelegram checks the signature Telegram itself puts on the launch data (Ed25519). Unlike the hash, it cannot
// be made with the bot token, so a leaked token is not enough to pass for an admin. Call Verify as well: it checks
// the age and reads the user.
func VerifyTelegram(initData, botToken string) error {
	id, _, ok := strings.Cut(botToken, ":")
	if !ok || id == "" {
		return ErrNoToken
	}
	vals, err := url.ParseQuery(initData)
	if err != nil {
		return ErrBad
	}
	got := strings.TrimRight(vals.Get("signature"), "=")
	if got == "" {
		return ErrOldApp
	}
	sig, err := base64.RawURLEncoding.DecodeString(got)
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(TelegramKey, signedText(id, vals), sig) {
		return ErrBad
	}
	return nil
}

func signedText(botID string, vals url.Values) []byte {
	var lines []string
	for k, v := range vals {
		if k != "hash" && k != "signature" {
			lines = append(lines, k+"="+v[0])
		}
	}
	sort.Strings(lines)
	return []byte(botID + ":WebAppData\n" + strings.Join(lines, "\n"))
}

func mac(key, msg []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return h.Sum(nil)
}

// Sign builds launch data the way the holder of the bot token can. Real launch data comes from Telegram; this exists
// so tests and local tools can act as a Telegram client. It has no Telegram signature, so it never passes for an admin.
func Sign(botToken string, u User, at time.Time) string { return SignWith(nil, botToken, u, at) }

// SignWith also adds a signature made with key, for tests that put their own public key in TelegramKey.
func SignWith(key ed25519.PrivateKey, botToken string, u User, at time.Time) string {
	j, _ := json.Marshal(u)
	vals := url.Values{"auth_date": {strconv.FormatInt(at.Unix(), 10)}, "query_id": {"AAH-test"}, "user": {string(j)}}
	if key != nil {
		id, _, _ := strings.Cut(botToken, ":")
		vals.Set("signature", base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, signedText(id, vals))))
	}
	var lines []string
	for k, v := range vals {
		lines = append(lines, k+"="+v[0])
	}
	sort.Strings(lines)
	secret := mac([]byte("WebAppData"), []byte(botToken))
	vals.Set("hash", hex.EncodeToString(mac(secret, []byte(strings.Join(lines, "\n")))))
	return vals.Encode()
}

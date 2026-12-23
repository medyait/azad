// Azad — MedyaIT · designed by Saeed

// Package tgapp checks who is opening the Telegram mini app.
//
// Telegram hands the page a signed string (initData) when it opens it. The signature is an HMAC
// made with a key derived from the bot token, so only Telegram (or someone holding the token)
// can produce a valid one. The page sends it with every request and the server checks it again each time:
// there is no cookie and no server-side session.
package tgapp

import (
	"crypto/hmac"
	"crypto/sha256"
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

func mac(key, msg []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return h.Sum(nil)
}

// Sign builds valid initData for a user. Real launch data comes from Telegram; this exists so tests and
// local tools can act as a Telegram client.
func Sign(botToken string, u User, at time.Time) string {
	j, _ := json.Marshal(u)
	vals := url.Values{"auth_date": {strconv.FormatInt(at.Unix(), 10)}, "query_id": {"AAH-test"}, "user": {string(j)}}
	var lines []string
	for k, v := range vals {
		lines = append(lines, k+"="+v[0])
	}
	sort.Strings(lines)
	secret := mac([]byte("WebAppData"), []byte(botToken))
	vals.Set("hash", hex.EncodeToString(mac(secret, []byte(strings.Join(lines, "\n")))))
	return vals.Encode()
}

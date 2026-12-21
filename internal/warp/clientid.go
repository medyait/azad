package warp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// ErrNoClientID means the wgcf account file has no client_id. wgcf never
// writes it, so a fresh account always ends up here until FetchClientID runs.
var ErrNoClientID = errors.New("WARP account metadata has no client_id")

// APIBase and apiVersion match what wgcf itself talks to. APIBase is a
// variable so tests can point it at a local server.
var APIBase = "https://api.cloudflareclient.com"

const apiVersion = "v0a1922"

// tomlValue returns the value of key in a flat TOML file, quotes removed.
func tomlValue(raw, key string) string {
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(strings.SplitN(sc.Text(), "#", 2)[0])
		kv := strings.SplitN(line, "=", 2)
		if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), key) {
			return strings.Trim(strings.TrimSpace(kv[1]), "\"'")
		}
	}
	return ""
}

// FetchClientID asks Cloudflare for the account's client_id and appends it to
// the wgcf account file. The reserved bytes Xray needs are derived from it.
// It does nothing when the file already has one.
func FetchClientID(ctx context.Context, accountPath string) error {
	raw, err := os.ReadFile(accountPath)
	if err != nil {
		return fmt.Errorf("read WARP account file: %w", err)
	}
	if tomlValue(string(raw), "client_id") != "" {
		return nil
	}
	id, token := tomlValue(string(raw), "device_id"), tomlValue(string(raw), "access_token")
	if id == "" || token == "" {
		return errors.New("WARP account file has no device_id or access_token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, APIBase+"/"+apiVersion+"/reg/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "okhttp/3.12.1")
	req.Header.Set("CF-Client-Version", "a-6.3-1922")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("cloudflare request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cloudflare answered %d: %s", resp.StatusCode, strings.TrimSpace(string(body[:min(len(body), 200)])))
	}
	var out struct {
		Config struct {
			ClientID string `json:"client_id"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("cloudflare answer is not JSON: %w", err)
	}
	if out.Config.ClientID == "" {
		return errors.New("cloudflare answer has no client_id")
	}
	f, err := os.OpenFile(accountPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	prefix := ""
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		prefix = "\n"
	}
	_, err = fmt.Fprintf(f, "%sclient_id = '%s'\n", prefix, out.Config.ClientID)
	return err
}

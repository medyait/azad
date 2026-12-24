package node

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	signed "azad/internal/release"
)

// The tests must not depend on whether this copy of the project has a signing key.
func TestMain(m *testing.M) {
	ReleaseKeys = func() []string { return nil }
	os.Exit(m.Run())
}

// A node installs a release only when its checksum list carries the owner's signature for that very version.
func TestSignedReleaseIsRequired(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	line := base64.StdEncoding.EncodeToString(der)
	ReleaseKeys = func() []string { return []string{line} }
	defer func() { ReleaseKeys = func() []string { return nil } }()

	base, _ := release(t, "2.5.0", "2.5.0", false)
	resp, err := http.Get(base + "/checksums.txt")
	if err != nil {
		t.Fatal(err)
	}
	sums, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	serve := func(sig []byte) string { // the same release, plus a signature file
		front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/"+signed.SigName) {
				if sig == nil {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write(sig)
				return
			}
			up, err := http.Get(strings.TrimSuffix(base, "/v2.5.0") + r.URL.Path)
			if err != nil {
				w.WriteHeader(502)
				return
			}
			defer up.Body.Close()
			w.WriteHeader(up.StatusCode)
			_, _ = io.Copy(w, up.Body)
		}))
		t.Cleanup(front.Close)
		return front.URL + "/v2.5.0"
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	for name, sig := range map[string][]byte{
		"no signature":      nil,
		"another key":       ed25519.Sign(other, signed.Message("v2.5.0", sums)),
		"another version":   ed25519.Sign(priv, signed.Message("v2.4.0", sums)),
		"garbage signature": []byte("hello"),
	} {
		exe := installed(t)
		if err := InstallRelease(context.Background(), http.DefaultClient, serve(sig), "2.5.0", exe, nil); err == nil {
			t.Errorf("%s: installed", name)
		}
		if !strings.Contains(content(t, exe), "2.4.1") {
			t.Errorf("%s: the running binary was touched", name)
		}
	}
	exe := installed(t)
	if err := InstallRelease(context.Background(), http.DefaultClient, serve(ed25519.Sign(priv, signed.Message("v2.5.0", sums))), "2.5.0", exe, nil); err != nil {
		t.Fatalf("a properly signed release: %v", err)
	}
	if !strings.Contains(content(t, exe), "2.5.0") {
		t.Fatal("the signed release was not installed")
	}
}

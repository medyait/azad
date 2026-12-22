package warp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# reserved = 1, 2, 3
[Interface]
PrivateKey = priv
Address = 172.16.0.2/32
Address = 2606:4700:110:8301::2/128
DNS = 1.1.1.1
MTU = 1280

[Peer]
PublicKey = pub
AllowedIPs = 0.0.0.0/0
AllowedIPs = ::/0
Endpoint = engage.cloudflareclient.com:2408
PersistentKeepalive = 25
`

func TestParseAndRender(t *testing.T) {
	p, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if p.Endpoint != "engage.cloudflareclient.com:2408" || p.Keepalive != 25 || len(p.Addresses) != 2 || len(p.AllowedIPs) != 2 || len(p.Reserved) != 3 {
		t.Fatalf("bad parse: %+v", p)
	}
	x := p.XrayOutbound("warp")
	if x["protocol"] != "wireguard" {
		t.Fatalf("bad Xray outbound: %#v", x)
	}
	settings := x["settings"].(map[string]any)
	if settings["noKernelTun"] != true || len(settings["reserved"].([]int)) != 3 {
		t.Fatalf("WARP-specific Xray settings missing: %#v", settings)
	}
	sys := p.SystemConfig()
	if !strings.Contains(sys, "Table = off") || !strings.Contains(sys, "PrivateKey = priv") {
		t.Fatalf("bad system profile: %s", sys)
	}
}

func TestRejectIncomplete(t *testing.T) {
	if _, err := Parse([]byte("[Interface]\nPrivateKey = x\n")); err == nil {
		t.Fatal("expected incomplete profile error")
	}
}

func TestLoadWithAccountDerivesReserved(t *testing.T) {
	dir := t.TempDir()
	profilePath := filepath.Join(dir, "wgcf-profile.conf")
	accountPath := filepath.Join(dir, "wgcf-account.toml")
	if err := os.WriteFile(profilePath, []byte(strings.Replace(sample, "# reserved = 1, 2, 3\n", "", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(accountPath, []byte("[account]\nclient_id = \"qBoV\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadWithAccount(profilePath, accountPath)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{168, 26, 21}
	for i := range want {
		if p.Reserved[i] != want[i] {
			t.Fatalf("reserved=%v, want %v", p.Reserved, want)
		}
	}
}

func TestNormalizeRoutes(t *testing.T) {
	got, err := NormalizeRoutes([]string{"1.1.1.1/32", "1.1.1.1/32", "2606:4700:4700::1111/128"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("routes=%v", got)
	}
	if _, err := NormalizeRoutes([]string{"0.0.0.0/0"}); err == nil {
		t.Fatal("default route must be rejected")
	}
	if _, err := NormalizeRoutes([]string{"127.0.0.1/32"}); err == nil {
		t.Fatal("loopback route must be rejected")
	}
}

func TestFetchClientID(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		_, _ = w.Write([]byte(`{"config":{"client_id":"qBoV","peers":[]}}`))
	}))
	defer srv.Close()
	old := APIBase
	APIBase = srv.URL
	defer func() { APIBase = old }()

	dir := t.TempDir()
	profilePath := filepath.Join(dir, "wgcf-profile.conf")
	accountPath := filepath.Join(dir, "wgcf-account.toml")
	if err := os.WriteFile(profilePath, []byte(strings.Replace(sample, "# reserved = 1, 2, 3\n", "", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	// wgcf writes no trailing newline guarantee; make sure the append survives that
	if err := os.WriteFile(accountPath, []byte("access_token = 'tok'\ndevice_id = 'dev-1'\nprivate_key = 'k'"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWithAccount(profilePath, accountPath); !errors.Is(err, ErrNoClientID) {
		t.Fatalf("want ErrNoClientID, got %v", err)
	}
	if err := FetchClientID(context.Background(), accountPath); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok" || gotPath != "/v0a1922/reg/dev-1" {
		t.Fatalf("bad request: auth=%q path=%q", gotAuth, gotPath)
	}
	p, err := LoadWithAccount(profilePath, accountPath)
	if err != nil {
		t.Fatal(err)
	}
	if p.Reserved[0] != 168 || p.Reserved[1] != 26 || p.Reserved[2] != 21 {
		t.Fatalf("reserved=%v", p.Reserved)
	}
	// a second call must not hit the network or duplicate the line
	srv.Close()
	if err := FetchClientID(context.Background(), accountPath); err != nil {
		t.Fatalf("second call: %v", err)
	}
	raw, _ := os.ReadFile(accountPath)
	if strings.Count(string(raw), "client_id") != 1 {
		t.Fatalf("client_id duplicated:\n%s", raw)
	}
}

func TestFetchClientIDErrors(t *testing.T) {
	status := 401
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"errors":[{"message":"no"}]}`))
	}))
	defer srv.Close()
	old := APIBase
	APIBase = srv.URL
	defer func() { APIBase = old }()
	dir := t.TempDir()
	acc := filepath.Join(dir, "a.toml")
	_ = os.WriteFile(acc, []byte("access_token = 't'\ndevice_id = 'd'\n"), 0600)
	if err := FetchClientID(context.Background(), acc); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("want 401 error, got %v", err)
	}
	status = 200 // 200 but no client_id in the body
	if err := FetchClientID(context.Background(), acc); err == nil {
		t.Fatal("an answer without client_id must fail")
	}
	raw, _ := os.ReadFile(acc)
	if strings.Contains(string(raw), "client_id") {
		t.Fatalf("nothing may be written on failure:\n%s", raw)
	}
	_ = os.WriteFile(acc, []byte("private_key = 'k'\n"), 0600)
	if err := FetchClientID(context.Background(), acc); err == nil {
		t.Fatal("missing device_id/access_token must fail")
	}
}

func TestPinIPv4(t *testing.T) {
	old := Lookup4
	defer func() { Lookup4 = old }()
	p := Profile{Endpoint: "engage.cloudflareclient.com:2408"}
	// the reported server: the name has an AAAA record too, and IPv6 is unreachable there
	Lookup4 = func(context.Context, string) ([]string, error) {
		return []string{"2606:4700:d0::a29f:c001", "162.159.192.1"}, nil
	}
	got, err := p.PinIPv4(context.Background())
	if err != nil || got.Endpoint != "162.159.192.1:2408" {
		t.Fatalf("%+v %v", got, err)
	}
	if p.Endpoint != "engage.cloudflareclient.com:2408" {
		t.Fatal("the original profile must not change")
	}
	// an address stays as it is, without any lookup
	Lookup4 = func(context.Context, string) ([]string, error) { t.Fatal("no lookup for an address"); return nil, nil }
	if got, err := (Profile{Endpoint: "[2606:4700:d0::1]:2408"}).PinIPv4(context.Background()); err != nil || got.Endpoint != "[2606:4700:d0::1]:2408" {
		t.Fatalf("%+v %v", got, err)
	}
	Lookup4 = func(context.Context, string) ([]string, error) { return []string{"2606:4700:d0::1"}, nil }
	if got, err := p.PinIPv4(context.Background()); err == nil || got.Endpoint != p.Endpoint {
		t.Fatalf("only IPv6: want an error and the original endpoint, got %+v %v", got, err)
	}
	Lookup4 = func(context.Context, string) ([]string, error) { return nil, errors.New("dns down") }
	if _, err := p.PinIPv4(context.Background()); err == nil {
		t.Fatal("a failed lookup must be reported")
	}
}

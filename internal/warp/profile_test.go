package warp

import (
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

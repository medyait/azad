package node

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"azad/internal/store"
	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

const testProfile = `[Interface]
PrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=
Address = 172.16.0.2/32
MTU = 1280
[Peer]
PublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=
AllowedIPs = 0.0.0.0/0
Endpoint = 127.0.0.1:2408
# reserved = 1, 2, 3
`

// WARP on a node is used only after real traffic got through from that node, and stops when the panel says so.
func TestNodeTurnsWarpOnOnlyAfterItsOwnTest(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	a, err := NewAgent("http://127.0.0.1:1", tok, t.TempDir(), bin, true)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer a.St.Close()
	defer a.X.Stop()

	works := false
	during := func() {}
	a.WarpProbe = func(context.Context, warpconfig.Profile) xray.WarpReport {
		during()
		if works {
			return xray.WarpReport{OK: true}
		}
		return xray.WarpReport{Error: "nothing came back", Tried: []string{"UDP 2408", "UDP 500"}}
	}
	config := func() string {
		b, _ := os.ReadFile(filepath.Join(a.Dir, "xray-config.json"))
		return string(b)
	}
	in := store.Inbound{ID: 7, Remark: "r", Port: 20561, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}
	st := State{Inbounds: []store.Inbound{in}, Clients: []NodeClient{{ID: 1, InboundID: 7, Email: "a@x", UUID: "aaaaaaaa-2222-4333-8444-555555555555"}},
		Warp: &Warp{Profile: testProfile, Inbounds: []int64{7}}}
	apply := func() {
		t.Helper()
		if err := a.apply(st); err != nil {
			t.Fatal(err)
		}
	}
	apply()
	if strings.Contains(config(), "wireguard") || !a.X.Running() {
		t.Fatal("WARP is in use before it was tested")
	}
	a.TryWarp(context.Background())
	if strings.Contains(config(), "wireguard") || !strings.HasPrefix(a.health().Warp, "failed: nothing came back") || !strings.Contains(a.health().Warp, "UDP 500") {
		t.Fatalf("a failed test: %q", a.health().Warp)
	}
	works = true
	a.TryWarp(context.Background())
	if !strings.Contains(config(), "wireguard") || a.health().Warp != "on" || !a.X.Running() || !a.health().Caps.Warp {
		t.Fatalf("after a good test: %q", a.health().Warp)
	}
	apply() // the same wish again must not turn it off or ask for another test
	if !strings.Contains(config(), "wireguard") || a.health().Warp != "on" {
		t.Fatalf("a second sync: %q", a.health().Warp)
	}
	st.Warp = nil
	apply()
	if strings.Contains(config(), "wireguard") || a.health().Warp != "" {
		t.Fatalf("switched off at the panel: %q", a.health().Warp)
	}
	if _, err := os.Stat(a.warpFile()); !os.IsNotExist(err) {
		t.Fatal("the key stayed on the node")
	}
	// the panel changes its mind while the node is still testing
	st.Warp = &Warp{Profile: testProfile, Inbounds: []int64{7}}
	apply()
	during = func() {
		st.Warp = nil
		apply()
	}
	a.TryWarp(context.Background())
	if strings.Contains(config(), "wireguard") || a.St.Setting("warp_xray_enabled") == "1" {
		t.Fatal("an old test result switched WARP on again")
	}
	during = func() {}
	// a profile that cannot be used is reported, and the users keep being served
	st.Warp = &Warp{Profile: "[Interface]\nPrivateKey = x\n", Inbounds: []int64{7}}
	apply()
	if !a.X.Running() || !strings.HasPrefix(a.health().Warp, "failed: the panel") {
		t.Fatalf("%q", a.health().Warp)
	}
}

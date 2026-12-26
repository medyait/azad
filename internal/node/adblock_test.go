// Azad — MedyaIT · designed by Saeed

package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"azad/internal/store"
)

// The panel's ad blocker has to travel to the nodes, or a customer on a node sees every ad.
func TestAdBlockTravelsToTheNode(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/t.db")
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	off, err := Build(st, store.Node{ID: 1, Enable: true}, 1)
	if err != nil || off.AdBlock || off.AdCustom != "" {
		t.Fatalf("off: %v %+v", err, off)
	}
	_ = st.SetSetting("adblock_custom", "ads.example.com")
	if s, _ := Build(st, store.Node{ID: 1, Enable: true}, 1); s.Hash() != off.Hash() {
		t.Fatal("a list that is not in use must not restart the node's core")
	}
	_ = st.SetSetting("adblock", "1")
	on, _ := Build(st, store.Node{ID: 1, Enable: true}, 1)
	if !on.AdBlock || on.AdCustom != "ads.example.com" || on.Hash() == off.Hash() {
		t.Fatalf("on: %+v", on)
	}

	a := &Agent{St: st}
	_ = st.SetSetting("adblock", "0")
	_ = st.SetSetting("adblock_custom", "")
	for _, step := range []struct {
		on      bool
		custom  string
		changed bool
	}{{true, "ads.example.com", true}, {true, "ads.example.com", false}, {true, "more.example.com", true}, {false, "", true}, {false, "", false}} {
		changed, err := a.applyAdBlock(step.on, step.custom)
		if err != nil || changed != step.changed {
			t.Fatalf("%+v: changed=%v %v", step, changed, err)
		}
		if (st.Setting("adblock") == "1") != step.on || st.Setting("adblock_custom") != step.custom {
			t.Fatalf("%+v: stored %q %q", step, st.Setting("adblock"), st.Setting("adblock_custom"))
		}
	}
}

// The stored switch alone changes nothing on a running node: the core has to be restarted with the new rules.
func TestAgentRestartsForTheAdBlocker(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	dir := t.TempDir()
	a, err := NewAgent("https://panel.test/x", tok, dir, bin, false)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer a.St.Close()
	defer a.X.Stop()
	in := store.Inbound{ID: 1, Remark: "r", Port: 20562, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}
	st := State{Inbounds: []store.Inbound{in}, Clients: []NodeClient{{ID: 1, InboundID: 1, Email: "a@x", UUID: "aaaaaaaa-2222-4333-8444-555555555555"}}}
	cfg := func() string {
		b, err := os.ReadFile(filepath.Join(dir, "xray-config.json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	restarts := func() int { a.mu.Lock(); defer a.mu.Unlock(); return a.restarts }
	for _, step := range []struct {
		on       bool
		custom   string
		restarts int
		has      []string
		lacks    []string
	}{
		{false, "", 0, nil, []string{"category-ads-all"}},
		{true, "", 1, []string{"category-ads-all"}, []string{"ads.example.com"}},
		{true, "ads.example.com", 1, []string{"category-ads-all", "ads.example.com"}, nil},
		{true, "ads.example.com", 0, []string{"ads.example.com"}, nil},
		{false, "", 1, nil, []string{"category-ads-all", "ads.example.com"}},
	} {
		st.AdBlock, st.AdCustom = step.on, step.custom
		before := restarts()
		if err := a.apply(st); err != nil {
			t.Fatal(err)
		}
		if step.restarts >= 0 && before > 0 && restarts()-before != step.restarts {
			t.Errorf("%v %q: restarted %d times, want %d", step.on, step.custom, restarts()-before, step.restarts)
		}
		c := cfg()
		for _, w := range step.has {
			if !strings.Contains(c, w) {
				t.Errorf("%v %q: the running config lacks %q", step.on, step.custom, w)
			}
		}
		for _, w := range step.lacks {
			if strings.Contains(c, w) {
				t.Errorf("%v %q: the running config still has %q", step.on, step.custom, w)
			}
		}
	}
}

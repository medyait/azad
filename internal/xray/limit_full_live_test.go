// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"azad/internal/store"
)

// The block rules are written together with every rule the core already has, so the whole table has to be
// accepted again with the ad blocker and the Iran block in it, and nothing may fall out of it or move ahead of
// the api rule.
func TestLiveBanKeepsEveryOtherRule(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("needs XRAY_TEST_BIN")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(bin), "geosite.dat")); err != nil {
		t.Skip("needs geosite.dat next to the core")
	}
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("adblock", "1")
	_ = st.SetSetting("block_ir", "1")
	inb := store.Inbound{Port: 20455, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}
	if err := st.SaveInbound(&inb); err != nil {
		t.Fatal(err)
	}
	m := &Manager{St: st, Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	list := func() []string {
		out, err := m.runCmd(10*time.Second, true, "api", "lsrules", "--server="+m.APIAddr)
		if err != nil {
			t.Fatalf("lsrules: %v: %s", err, out)
		}
		var r struct {
			Rules []struct {
				Tag     string `json:"tag"`
				RuleTag string `json:"ruleTag"`
			} `json:"rules"`
		}
		if err := json.Unmarshal(out, &r); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		var tags []string
		for _, x := range r.Rules {
			tags = append(tags, x.Tag+"/"+x.RuleTag)
		}
		return tags
	}
	before := list()
	ban := SrcBan{Email: "a@x", Source: "198.51.100.7"}
	start := time.Now()
	if err := m.SetBans([]SrcBan{ban, {Email: "a@x", Source: "2001:db8::/64"}}); err != nil {
		t.Fatal(err)
	}
	t.Logf("SetBans with the ad blocker and the Iran block took %v", time.Since(start))
	after := list()
	if len(after) != len(before)+2 || after[0] != before[0] || after[1] != "block/"+BanTag(ban) {
		t.Fatalf("before %v\nafter %v", before, after)
	}
	for k := 1; k < len(before); k++ {
		if after[k+2] != before[k] {
			t.Fatalf("a rule moved: before %v after %v", before, after)
		}
	}
	// an address the core cannot parse is left out; it must not cost everyone else their block
	if err := m.SetBans([]SrcBan{{Email: "a@x", Source: "[::2]"}, ban}); err != nil || len(list()) != len(before)+1 {
		t.Fatalf("one bad address: %v %v", err, list())
	}
	if err := m.SetBans(nil); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != len(before) {
		t.Fatalf("bans left behind: %v", got)
	}
}

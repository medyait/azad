package xray

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
	warpconfig "azad/internal/warp"
)

func TestWarpTriesTheOtherPortsAndKeepsWhatWorked(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	defer st.Close()
	m := &Manager{St: st}
	list := func() string { return fmt.Sprint(m.warpCandidates("2408")) }
	if got := list(); got != "[{2408 true} {2408 false} {500 true} {1701 true} {4500 true}]" {
		t.Fatal(got)
	}
	p := warpconfig.Profile{Endpoint: "162.159.192.1:2408", Reserved: []int{1, 2, 3}}
	if q := m.tuneWarp(p); q.Endpoint != p.Endpoint || len(q.Reserved) != 3 {
		t.Fatalf("%+v", q)
	}
	if m.KeepWarpChoice(WarpReport{OK: false, Port: 500}) || st.Setting("warp_port") != "" {
		t.Fatal("kept the choice of a failed test")
	}
	if !m.KeepWarpChoice(WarpReport{OK: true, Port: 500, NoReserved: true}) || m.KeepWarpChoice(WarpReport{OK: true, Port: 500, NoReserved: true}) {
		t.Fatal("a change is reported once")
	}
	if q := m.tuneWarp(p); q.Endpoint != "162.159.192.1:500" || q.Reserved != nil {
		t.Fatalf("%+v", q)
	}
	if got := list(); !strings.HasPrefix(got, "[{500 false} {2408 true}") {
		t.Fatal(got)
	}
	_ = st.SetSetting("warp_port", "70000")
	if q := m.tuneWarp(p); q.Endpoint != p.Endpoint {
		t.Fatalf("a bad stored port was used: %+v", q)
	}
}

func TestWarpReportsEveryPortItTried(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	old := warpAttempt
	warpAttempt = time.Second
	defer func() { warpAttempt = old }()
	m := &Manager{Bin: bin, Dir: t.TempDir()}
	p := warpconfig.Profile{PrivateKey: "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=", PublicKey: "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
		Endpoint: "127.0.0.1:9", Addresses: []string{"172.16.0.2/32"}, Reserved: []int{1, 2, 3}, MTU: 1280}
	rep := m.tryWarp(context.Background(), p, []string{"https://1.1.1.1/cdn-cgi/trace"}, WarpReport{Endpoint: p.Endpoint})
	if rep.OK || rep.Step != "tunnel" || len(rep.Tried) < 5 || !strings.Contains(strings.Join(rep.Tried, ","), "4500") {
		t.Fatalf("%+v", rep)
	}
}

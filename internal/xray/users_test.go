package xray

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

const okUUID = "0b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"

func TestCheckUser(t *testing.T) {
	for _, e := range []string{"bob", "tg12-abc_X.1", "a@b.c", "علی", "name+1"} {
		if err := CheckUser("vless", e, okUUID); err != nil {
			t.Errorf("%q refused: %v", e, err)
		}
	}
	for _, e := range []string{"", "a>>>b", "a b", "a\nb", "<b>", strings.Repeat("x", 65), "\xff"} {
		if CheckUser("vless", e, okUUID) == nil {
			t.Errorf("%q accepted", e)
		}
	}
	for _, id := range []string{"", "short", strings.Repeat("z", 60)} {
		if CheckUser("vmess", "bob", id) == nil {
			t.Errorf("id %q accepted", id)
		}
	}
	if CheckUser("trojan", "bob", "pass word") == nil || CheckUser("trojan", "bob", "a-password") != nil {
		t.Error("trojan passwords")
	}
}

// Rows the core refuses are left out; everybody else, including names an older version allowed, stays.
func TestOneBadClientDoesNotStopTheCore(t *testing.T) {
	inb := []store.Inbound{{ID: 1, Port: 20461, Protocol: "vmess", Network: "ws", Security: "none", Path: "/x", Enable: true}}
	mk := func(id int64, email, uuid string) store.Client {
		return store.Client{ID: id, InboundID: 1, Email: email, UUID: uuid, Enable: true}
	}
	cs := []store.Client{mk(1, "bob", okUUID), mk(2, "BOB", "1b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"), mk(3, "x", strings.Repeat("z", 60)),
		mk(4, "a>>>b", "2b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"), mk(5, "Ali Reza", "3b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"), mk(6, "old", "my-old-id")}
	cfg, err := Build(inb, cs, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"bob"`, `"Ali Reza"`, `"old"`, `"access": "none"`} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("%s is missing", want)
		}
	}
	var doc struct {
		Inbounds []struct {
			Settings struct{ Clients []any }
		}
	}
	_ = json.Unmarshal(cfg, &doc)
	if n := len(doc.Inbounds[1].Settings.Clients); n != 3 {
		t.Errorf("%d clients in the config", n)
	}
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set: not checked against the real core")
	}
	m := New(nil, bin, t.TempDir())
	if _, err := m.installConfig(cfg); err != nil {
		t.Fatalf("the real core refuses it: %v", err)
	}
}

func TestTrimLogDropsWhatOlderVersionsWrote(t *testing.T) {
	m := New(nil, "", t.TempDir())
	p := filepath.Join(m.Dir, "xray.log")
	_ = os.WriteFile(p, []byte("2026/12/01 from 198.51.100.7:1 accepted tcp:example.com:443 [in-1 -> direct] email: bob\n"), 0o600)
	m.TrimLog()
	if b, _ := os.ReadFile(p); len(b) != 0 {
		t.Error("old access lines were kept")
	}
	_ = os.WriteFile(p, []byte("a warning\n"), 0o600)
	m.TrimLog()
	if b, _ := os.ReadFile(p); len(b) == 0 {
		t.Error("an ordinary log was emptied")
	}
	_ = os.WriteFile(p, make([]byte, maxLog+1), 0o600)
	m.TrimLog()
	if st, _ := os.Stat(p); st.Size() != 0 {
		t.Error("an oversized log was kept")
	}
}

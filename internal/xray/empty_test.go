package xray

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

func TestEmptyConfigStaysUp(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip()
	}
	dir := t.TempDir()
	cfg, err := Build(nil, nil, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	// Same code path as Restart(): regression test for "Failed to get format of xray-config.json.new".
	p, err := m.installConfig(cfg)
	if err != nil {
		t.Fatalf("installConfig: %v", err)
	}
	if err := m.startLocked(p); err != nil {
		t.Fatal(err)
	}
	defer m.Stop()
	time.Sleep(2 * time.Second)
	if !m.Running() {
		b, _ := os.ReadFile(filepath.Join(dir, "xray.log"))
		t.Fatalf("xray exited with empty inbound list: %s", b)
	}
	t.Log("empty config: running OK")
}

// A core that dies right after start (here: its port is taken) must make the restart fail, with a reason,
// instead of leaving the panel believing everything is fine.
func TestStartReportsACoreThatDiesAtOnce(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip()
	}
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	cfg, err := Build([]store.Inbound{{ID: 1, Port: port, Protocol: "vmess", Network: "tcp", Security: "none", Enable: true}}, nil, "", "", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Bin: bin, Dir: dir, APIAddr: "127.0.0.1:10085"}
	p, err := m.installConfig(cfg)
	if err != nil {
		t.Skipf("xray -test already rejects a busy port: %v", err)
	}
	err = m.startLocked(p)
	defer m.Stop()
	if err == nil || !strings.Contains(err.Error(), "exited right after start") {
		t.Fatalf("want an 'exited right after start' error, got %v (running=%v)", err, m.Running())
	}
	if m.Running() {
		t.Fatal("a dead core must not count as running")
	}
}

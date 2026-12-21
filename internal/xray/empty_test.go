package xray

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

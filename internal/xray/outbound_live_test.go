// Azad — MedyaIT · designed by Saeed

package xray

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"azad/internal/store"
	warpconfig "azad/internal/warp"
)

// The panel learns that WARP stopped answering from the core's own counters: bytes go out and none come back. This
// runs a real WireGuard peer in Cloudflare's place, sends a customer's traffic through it, and then takes it away.
func TestOutboundCountersShowADeadTunnel(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	key := func() (string, string) {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(k.Bytes()), base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	}
	cPriv, cPub := key()
	sPriv, sPub := key()
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	dir := t.TempDir()
	run := func(name string, cfg any) *exec.Cmd {
		b, _ := json.Marshal(cfg)
		f := filepath.Join(dir, name+".json")
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		c := exec.Command(bin, "run", "-c", f)
		c.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+filepath.Dir(bin))
		if os.Getenv("LIVE_LOG") != "" {
			c.Stdout, c.Stderr = os.Stderr, os.Stderr
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Process.Kill(); _, _ = c.Process.Wait() })
		return c
	}
	// the stand-in peer hands everything to a listener on this machine; cores refuse that by default, and 26.11 and
	// 26.12 have different names for the permission
	peer := run("peer", map[string]any{
		"inbounds": []any{map[string]any{"listen": "127.0.0.1", "port": 20481, "protocol": "wireguard", "settings": map[string]any{
			"secretKey": sPriv, "mtu": 1280, "peers": []any{map[string]any{"publicKey": cPub, "allowedIPs": []string{"172.16.0.2/32"}}}}}},
		"outbounds": []any{map[string]any{"protocol": "freedom", "settings": map[string]any{"redirect": echo.Addr().String(), "firewall": []any{map[string]any{"action": "allow"}}, "finalRules": []any{map[string]any{"action": "allow"}}}}},
	})
	const id = "4b8f2c1e-4a5d-4c3b-9f6e-1a2b3c4d5e6f"
	cfg, err := BuildWithWarpRoutes([]store.Inbound{{ID: 1, Port: 20482, Protocol: "vmess", Network: "tcp", Security: "none", Enable: true}},
		[]store.Client{{ID: 1, InboundID: 1, Email: "c", UUID: id, Enable: true}}, "", "", time.Now().Unix(),
		&warpconfig.Profile{PrivateKey: cPriv, Addresses: []string{"172.16.0.2/32"}, PublicKey: sPub, Endpoint: "127.0.0.1:20481", AllowedIPs: []string{"0.0.0.0/0"}, MTU: 1280}, map[int64]bool{1: true})
	if err != nil {
		t.Fatal(err)
	}
	m := New(nil, bin, dir)
	path, err := m.installConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.startLocked(path); err != nil {
		t.Fatal(err)
	}
	defer m.stopLocked()
	run("client", map[string]any{
		"inbounds":  []any{map[string]any{"listen": "127.0.0.1", "port": 20483, "protocol": "dokodemo-door", "settings": map[string]any{"address": "93.184.216.34", "port": 7, "network": "tcp"}}},
		"outbounds": []any{map[string]any{"protocol": "vmess", "settings": map[string]any{"address": "127.0.0.1", "port": 20482, "id": id, "security": "auto"}}},
	})
	time.Sleep(2 * time.Second)
	say := func() error {
		c, err := net.DialTimeout("tcp", "127.0.0.1:20483", 2*time.Second)
		if err != nil {
			return err
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(6 * time.Second))
		if _, err := c.Write(make([]byte, 4000)); err != nil {
			return err
		}
		n, err := io.ReadFull(c, make([]byte, 4000))
		if err != nil {
			return fmt.Errorf("%d bytes back: %w", n, err)
		}
		return nil
	}
	if err := say(); err != nil {
		t.Fatalf("the tunnel does not work, so this proves nothing: %v", err)
	}
	up, down, err := m.OutboundBytes("warp")
	if err != nil || up < 4000 || down < 4000 {
		t.Fatalf("a working tunnel: up %d down %d %v", up, down, err)
	}
	if used, err := m.readAbs(5 * time.Second); err != nil || len(used) != 1 {
		t.Errorf("a customer's traffic must not be mixed with the outbound's: %v %v", used, err)
	}
	_ = peer.Process.Kill()
	_, _ = peer.Process.Wait()
	time.Sleep(500 * time.Millisecond)
	_, d0, _ := m.OutboundBytes("warp")
	u0, _, _ := m.OutboundBytes("warp")
	for end := time.Now().Add(12 * time.Second); time.Now().Before(end); {
		_ = say()
	}
	up, down, err = m.OutboundBytes("warp")
	t.Logf("12 seconds without the peer: up +%d down +%d", up-u0, down-d0)
	if err != nil || up-u0 < 400 || down != d0 {
		t.Errorf("a dead tunnel: up +%d down +%d %v", up-u0, down-d0, err)
	}
}

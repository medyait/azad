// Azad — MedyaIT · designed by Saeed
package node

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

// A new UUID sent by the panel has to end what the old one opened, on a node too, where the user is swapped
// without restarting the core. Needs root and a public test address on loopback, which the Go suite must not
// have (see the security routine), so it skips unless both are there.
func TestNewUUIDCutsTheOpenConnectionOnANode(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" || os.Geteuid() != 0 {
		t.Skip("needs XRAY_TEST_BIN and root")
	}
	echo, err := net.Listen("tcp", "93.184.216.34:0")
	if err != nil {
		t.Skip("no public test address on loopback")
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
	var self string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil && n.IP.String() != "93.184.216.34" {
			self = n.IP.String()
			break
		}
	}
	if self == "" {
		t.Skip("no non-loopback address")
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
	in := store.Inbound{ID: 1, Remark: "r", Port: 20571, Protocol: "vmess", Network: "tcp", Security: "none", Enable: true}
	state := func(uuid string) State {
		return State{Inbounds: []store.Inbound{in}, Clients: []NodeClient{{ID: 1, InboundID: 1, Email: "a@x", UUID: uuid}}}
	}
	const oldID, newID = "aaaaaaaa-2222-4333-8444-555555555555", "bbbbbbbb-2222-4333-8444-555555555555"
	if err := a.apply(state(oldID)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)

	client := func(uuid string, socks int) {
		b, _ := json.Marshal(map[string]any{
			"log":      map[string]any{"loglevel": "warning"},
			"inbounds": []any{map[string]any{"listen": "127.0.0.1", "port": socks, "protocol": "socks"}},
			"outbounds": []any{map[string]any{"protocol": "vmess",
				"settings": map[string]any{"address": self, "port": in.Port, "id": uuid, "security": "auto"}}},
		})
		f := filepath.Join(dir, "client-"+strconv.Itoa(socks)+".json")
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		c := exec.Command(bin, "run", "-c", f)
		c.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+filepath.Dir(bin))
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Process.Kill(); _, _ = c.Process.Wait() })
		time.Sleep(time.Second)
	}
	port := echo.Addr().(*net.TCPAddr).Port
	dial := func(socks int) (net.Conn, error) {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(socks), 3*time.Second)
		if err != nil {
			return nil, err
		}
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		buf := make([]byte, 10)
		if _, err := c.Write([]byte{5, 1, 0}); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(c, buf[:2]); err != nil {
			return nil, err
		}
		if _, err := c.Write([]byte{5, 1, 0, 1, 93, 184, 216, 34, byte(port >> 8), byte(port)}); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(c, buf); err != nil {
			return nil, err
		}
		return c, nil
	}
	works := func(c net.Conn) bool {
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := c.Write([]byte("ping\n")); err != nil {
			return false
		}
		b := make([]byte, 5)
		_, err := io.ReadFull(c, b)
		return err == nil && string(b) == "ping\n"
	}
	fresh := func(socks int) bool {
		c, err := dial(socks)
		if err != nil {
			return false
		}
		defer c.Close()
		return works(c)
	}

	client(oldID, 20572)
	held, err := dial(20572)
	if err != nil || !works(held) {
		t.Fatalf("before: the old id must work (%v)", err)
	}
	defer held.Close()
	restarts := func() int { a.mu.Lock(); defer a.mu.Unlock(); return a.restarts }
	r0 := restarts()
	if err := a.apply(state(newID)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	t.Logf("core restarts for the swap: %d", restarts()-r0)
	if works(held) {
		t.Error("the connection opened with the old id still carries data")
	}
	if fresh(20572) {
		t.Error("the old id still connects")
	}
	client(newID, 20573)
	if !fresh(20573) {
		t.Error("the new id does not connect")
	}
}

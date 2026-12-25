// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBlockOutboundFollowsTheCore(t *testing.T) {
	for line, protocol := range map[string]string{
		"Xray 26.12.22 (Xray, Penetrates Everything.) cb0b20e": "freedom",
		"Xray 27.1.1 (x)":   "freedom",
		"Xray 26.13.0 (x)":  "freedom",
		"Xray 26.12.23":     "freedom",
		"Xray 26.12.21 (x)": "blackhole",
		"Xray 26.11.9 (x)":  "blackhole",
		"Xray 25.12.30 (x)": "blackhole",
		"Xray 1.8.24 (x)":   "blackhole",
		"":                  "blackhole", // unreadable: never guess the form that leaks on an older core
		"something else":    "blackhole",
		"Xray 26.12":        "blackhole",
	} {
		if got := blockOutbound(line)["protocol"]; got != protocol {
			t.Errorf("%q: block outbound is %v, want %s", line, got, protocol)
		}
	}
	in := []byte(`{"outbounds":[{"protocol":"freedom","tag":"direct"},{"protocol":"blackhole","tag":"block"}]}`)
	out, err := withBlockOutbound(in, "Xray 26.12.22 (x)")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Outbounds []map[string]any }
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Outbounds[0]["settings"] != nil || doc.Outbounds[1]["protocol"] != "freedom" || doc.Outbounds[1]["tag"] != "block" {
		t.Fatalf("only the block outbound may change: %s", out)
	}
	if b, _ := json.Marshal(doc.Outbounds[1]); !strings.Contains(string(b), `"action":"block"`) {
		t.Fatalf("a freedom outbound tagged block without its firewall would let everything out: %s", b)
	}
}

// The installer and CI must download the release the code names as tested.
func TestPinnedXrayIsTheSameEverywhere(t *testing.T) {
	for file, want := range map[string]string{
		"../../install.sh":                 "XRAY_VERSION=v" + PinnedVersion,
		"../../.github/workflows/test.yml": "/releases/download/v" + PinnedVersion + "/",
	} {
		b, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue // .github is not in every copy of the source
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s does not pin Xray %s", file, PinnedVersion)
		}
	}
}

// The block outbound, as written for the installed core, must really stop traffic. The control run sends the
// same request through the direct outbound, so a test that cannot reach the site at all does not pass.
func TestBlockOutboundReallyBlocks(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("XRAY_TEST_BIN not set")
	}
	var hits atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		io.WriteString(w, "reached")
	}))
	defer site.Close()
	line, err := exec.Command(bin, "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(line), "\n")

	through := func(tag string) (string, int32) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		cfg, err := withBlockOutbound([]byte(fmt.Sprintf(`{"log":{"loglevel":"warning","access":"none"},
			"inbounds":[{"tag":"in","listen":"127.0.0.1","port":%d,"protocol":"http"}],
			"outbounds":[{"protocol":"freedom","tag":"direct"},{"tag":"block"}],
			"routing":{"rules":[{"type":"field","inboundTag":["in"],"outboundTag":%q}]}}`, port, tag)), first)
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(f, cfg, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "run", "-c", f)
		cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+filepath.Dir(bin))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { cmd.Process.Kill(); cmd.Wait() }()
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		for i := 0; ; i++ {
			c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if err == nil {
				c.Close()
				break
			}
			if i > 80 {
				t.Fatalf("xray did not start with %s", cfg)
			}
			time.Sleep(50 * time.Millisecond)
		}
		before := hits.Load()
		hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: addr}), DisableKeepAlives: true}}
		body := ""
		if res, err := hc.Get(site.URL); err == nil {
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			body = string(b)
		}
		time.Sleep(200 * time.Millisecond)
		return body, hits.Load() - before
	}

	if body, n := through("direct"); body != "reached" || n != 1 {
		t.Fatalf("control: the site is not reachable through the core at all (%q, %d)", body, n)
	}
	if body, n := through("block"); body == "reached" || n != 0 {
		t.Fatalf("%s: the block outbound let the request through (%q, %d hits)", first, body, n)
	}
}

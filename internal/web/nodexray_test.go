package web

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"azad/internal/node"
)

// The panel asks a real agent to move its Xray to this server's version: with a good download the node ends up
// on it and keeps serving; with a core that cannot start, the old binary comes back.
func TestNodeXrayUpdateFromThePanel(t *testing.T) {
	real := os.Getenv("XRAY_TEST_BIN")
	if real == "" || runtime.GOARCH != "amd64" {
		t.Skip("needs XRAY_TEST_BIN on amd64")
	}
	realBytes, err := os.ReadFile(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, broken := range []bool{false, true} {
		t.Run(fmt.Sprint("broken=", broken), func(t *testing.T) {
			e := newEnv(t)
			e.login()
			want := e.app.ownXray()
			if want == "" {
				t.Fatal("the panel cannot read its own Xray version")
			}
			n := e.makeNode("Berlin", "DE", "127.0.0.1")
			port := 22701
			if broken {
				port = 22702
			}
			e.makeInbound(map[string]any{"remark": "b", "port": port, "protocol": "vmess", "network": "ws", "security": "none", "path": "/x", "nodeId": n.Node.ID, "enable": true})

			// the node starts on an "old" Xray: the real core behind a script that reports another number
			dir := t.TempDir()
			old := filepath.Join(dir, "xray")
			for _, f := range []string{"geoip.dat", "geosite.dat"} { // an install keeps these next to the core
				_ = os.Symlink(filepath.Join(filepath.Dir(real), f), filepath.Join(dir, f))
			}
			script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = version ]; then echo 'Xray 1.0.0 (old)'; exit 0; fi\nexec %s \"$@\"\n", real)
			if err := os.WriteFile(old, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			payload := realBytes
			if broken { // says the right version but cannot run a core
				payload = []byte("#!/bin/sh\nif [ \"$1\" = version ]; then echo 'Xray " + want + " (broken)'; exit 0; fi\nexit 1\n")
			}
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			w, _ := z.Create("xray")
			_, _ = w.Write(payload)
			_ = z.Close()
			rel := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v" + want + "/Xray-linux-64.zip":
					_, _ = rw.Write(buf.Bytes())
				case "/v" + want + "/Xray-linux-64.zip.dgst":
					fmt.Fprintf(rw, "SHA2-256= %x\n", sha256.Sum256(buf.Bytes()))
				default:
					http.NotFound(rw, r)
				}
			}))
			defer rel.Close()

			a, err := node.NewAgent(e.srv.URL+"/secret", n.Token, dir, old, true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.St.Close()
			a.XrayBase, a.ReportEvery, a.Wait = rel.URL, 200*time.Millisecond, time.Second
			ctx, stop := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); _ = a.Run(ctx) }()
			defer func() { stop(); <-done }()

			view := func() nodeView {
				c, b, _ := e.do("GET", "/secret/api/nodes", nil)
				mustCode(t, 200, c, b)
				var d struct{ Nodes []nodeView }
				_ = json.Unmarshal(b, &d)
				return d.Nodes[0]
			}
			eventually(t, 20*time.Second, "the node to offer an Xray update", func() bool { v := view(); return v.Xray.CanAsk && v.Running })
			c, b, _ := e.do("POST", "/secret/api/nodes/"+itoa(n.Node.ID)+"/xray", nil)
			mustCode(t, 200, c, b)
			end := "done"
			if broken {
				end = "failed"
			}
			eventually(t, 60*time.Second, "the update to be "+end, func() bool { v := view(); return v.UpdateState == end })
			now := node.XrayNumber(a.X.Version())
			if broken {
				if now != "1.0.0" {
					t.Fatalf("after a broken release the node runs %q", now)
				}
			} else if now != want {
				t.Fatalf("the node runs %q, want %q", now, want)
			}
			eventually(t, 20*time.Second, "the core to serve again", func() bool { v := view(); return v.Running && a.X.Running() })
		})
	}
}

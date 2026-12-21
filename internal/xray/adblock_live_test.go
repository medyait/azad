// Azad — medyait · designed by Saeed

package xray

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"azad/internal/adblock"
)

type noRestart struct{ *Manager }

func (noRestart) Restart() error { return nil }

// The whole update path against a real Xray: download from a local server, verify, `xray run -test`, install.
// Needs XRAY_TEST_BIN (a real xray with geoip.dat next to it) and ADBLOCK_TEST_DAT (a real geosite.dat).
func TestAdblockUpdateLive(t *testing.T) {
	bin, dat := os.Getenv("XRAY_TEST_BIN"), os.Getenv("ADBLOCK_TEST_DAT")
	if bin == "" || dat == "" {
		t.Skip("XRAY_TEST_BIN or ADBLOCK_TEST_DAT not set")
	}
	data, err := os.ReadFile(dat)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"xray", "geoip.dat", "geosite.dat"} {
		if err := os.Symlink(filepath.Join(filepath.Dir(bin), f), filepath.Join(root, "bin", f)); err != nil {
			t.Fatal(err)
		}
	}
	m := &Manager{Bin: filepath.Join(root, "bin", "xray"), Dir: filepath.Join(root, "data")}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	before := adblock.Describe(m)
	if before.Updated || before.Ads == 0 {
		t.Fatalf("installer data not seen: %+v", before)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer ts.Close()
	u := &adblock.Updater{Host: noRestart{m}, Client: ts.Client(), Sources: map[string]adblock.Source{"t": {URL: ts.URL}}}
	res, err := u.Run(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	after := adblock.Describe(m)
	if !after.Updated || after.Ads != res.Ads || res.Ads < 100 {
		t.Fatalf("after update: %+v / %+v", after, res)
	}
	if m.AssetDir() != m.OverrideDir() {
		t.Fatal("xray would not use the updated data")
	}
	// the manager's own commands now see the new files
	if out, err := m.runCmd(20e9, false, "version"); err != nil {
		t.Fatalf("xray version: %v %s", err, out)
	}
	if err := u.Reset(); err != nil {
		t.Fatal(err)
	}
	if st := adblock.Describe(m); st.Updated || st.Ads != before.Ads {
		t.Fatalf("after reset: %+v", st)
	}

	// a corrupt download must be refused and leave nothing behind
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data[:len(data)/2]) }))
	defer bad.Close()
	u.Client, u.Sources = bad.Client(), map[string]adblock.Source{"t": {URL: bad.URL}}
	if _, err := u.Run(context.Background(), "t"); err == nil {
		t.Fatal("a half-downloaded file was accepted")
	}
	if _, err := os.Stat(m.OverrideDir()); err == nil {
		t.Fatal("override dir exists after a refused download")
	}
}

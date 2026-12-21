// Azad — medyait · designed by Saeed

package adblock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pbVarint(v uint64) []byte {
	var b []byte
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func pbField(num uint64, p []byte) []byte {
	return append(append(pbVarint(num<<3|2), pbVarint(uint64(len(p)))...), p...)
}

// fakeDat builds a geosite.dat with one list holding n domains.
func fakeDat(code string, n int) []byte {
	var site []byte
	site = append(site, pbField(1, []byte(code))...)
	for i := 0; i < n; i++ {
		dom := append([]byte{0x08, 0x02}, pbField(2, []byte("ads"+strings.Repeat("x", i%7)+".example"))...) // type=Domain, value
		site = append(site, pbField(2, dom)...)
	}
	return append(pbField(1, site), pbField(1, pbField(1, []byte("OTHER")))...)
}

func TestInspect(t *testing.T) {
	m, err := Inspect(fakeDat("category-ads-all", 250))
	if err != nil || m[Category] != 250 || m["OTHER"] != 0 {
		t.Fatalf("got %v, %v", m, err)
	}
	if _, err := Inspect([]byte("this is definitely not a protobuf file at all")); err == nil {
		t.Fatal("garbage was accepted")
	}
	if _, err := Inspect(fakeDat("x", 3)[:20]); err == nil {
		t.Fatal("truncated file was accepted")
	}
}

// Runs against a real dlc.dat when ADBLOCK_TEST_DAT points at one (CI does not need network access for the rest).
func TestInspectRealFile(t *testing.T) {
	p := os.Getenv("ADBLOCK_TEST_DAT")
	if p == "" {
		t.Skip("ADBLOCK_TEST_DAT not set")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Inspect(b)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d lists, %s has %d entries", len(m), Category, m[Category])
	if m[Category] < minAds {
		t.Fatalf("expected a real %s list, got %d", Category, m[Category])
	}
}

func TestParseCustom(t *testing.T) {
	good := "# my list\n\nExample.com\n https://ads.Foo.net/path?x=1 \n*.tracker.org\ndomain:dup.io\nfull:one.two.io\nkeyword:Telemetry\nexample.com\ndup.io\n"
	got, err := ParseCustom(good)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"domain:example.com", "domain:ads.foo.net", "domain:tracker.org", "domain:dup.io", "full:one.two.io", "telemetry"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	for _, bad := range []string{"com", "1.2.3.4", "exa mple.com", "a,b.com", "-x.com", "x..com", "keyword:ab", "bücher.de", "geosite:cn", "regexp:.*", strings.Repeat("a", 64) + ".com"} {
		if _, err := ParseCustom(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	var many strings.Builder
	for i := 0; i <= maxCustom; i++ {
		many.WriteString("site" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + strings.Repeat("b", i/26) + ".com\n")
	}
	if _, err := ParseCustom(many.String()); err == nil {
		t.Error("an oversize list was accepted")
	}
	if got, err := ParseCustom(""); err != nil || len(got) != 0 {
		t.Errorf("empty list: %v %v", got, err)
	}
	if _, err := ParseCustom("ok.com\nbad line here"); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("error should name the line, got %v", err)
	}
}

type fakeHost struct {
	root        string
	checkErr    error
	restartErrs []error // consumed one per Restart call
	restarts    int
	checkedDir  string
}

func (h *fakeHost) OverrideDir() string { return filepath.Join(h.root, "assets") }
func (h *fakeHost) BinAssetDir() string { return filepath.Join(h.root, "bin") }
func (h *fakeHost) AssetDir() string {
	if _, err := os.Stat(filepath.Join(h.OverrideDir(), "geosite.dat")); err == nil {
		return h.OverrideDir()
	}
	return h.BinAssetDir()
}
func (h *fakeHost) CheckAssets(dir string) error {
	h.checkedDir = dir
	if _, err := os.Stat(filepath.Join(dir, "geoip.dat")); err != nil {
		return errors.New("geoip.dat missing in staged dir")
	}
	return h.checkErr
}
func (h *fakeHost) Restart() error {
	h.restarts++
	if len(h.restartErrs) > 0 {
		e := h.restartErrs[0]
		h.restartErrs = h.restartErrs[1:]
		return e
	}
	return nil
}

func newHost(t *testing.T) *fakeHost {
	h := &fakeHost{root: t.TempDir()}
	if err := os.MkdirAll(h.BinAssetDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(h.BinAssetDir(), "geoip.dat"), []byte("geoip"), 0o644)
	os.WriteFile(filepath.Join(h.BinAssetDir(), "geosite.dat"), fakeDat(Category, 120), 0o644)
	return h
}

func serve(t *testing.T, data []byte, sum string) *Updater {
	mux := http.NewServeMux()
	mux.HandleFunc("/g.dat", func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	mux.HandleFunc("/g.sum", func(w http.ResponseWriter, r *http.Request) {
		if sum == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(sum + "  g.dat\n"))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &Updater{Client: ts.Client(), Sources: map[string]Source{"t": {Name: "t", URL: ts.URL + "/g.dat", SumURL: ts.URL + "/g.sum"}}}
}

func hexSum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestUpdateInstalls(t *testing.T) {
	h := newHost(t)
	data := fakeDat(Category, 300)
	u := serve(t, data, hexSum(data))
	u.Host = h
	res, err := u.Run(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	if res.Ads != 300 || !res.Verified || res.Size != len(data) {
		t.Fatalf("result %+v", res)
	}
	got, _ := os.ReadFile(filepath.Join(h.OverrideDir(), "geosite.dat"))
	if string(got) != string(data) {
		t.Fatal("new data was not installed")
	}
	if _, err := os.Stat(filepath.Join(h.OverrideDir(), "geoip.dat")); err != nil {
		t.Fatal("geoip.dat missing from the new asset dir")
	}
	if h.restarts != 1 {
		t.Fatalf("restarts = %d", h.restarts)
	}
	st := Describe(h)
	if !st.Updated || st.Ads != 300 {
		t.Fatalf("status %+v", st)
	}
	// reset goes back to the installer's files
	if err := u.Reset(); err != nil {
		t.Fatal(err)
	}
	if st := Describe(h); st.Updated || st.Ads != 120 {
		t.Fatalf("after reset %+v", st)
	}
}

func TestUpdateRejectsBadData(t *testing.T) {
	cases := map[string]struct {
		data []byte
		sum  string
		want string
	}{
		"checksum":  {fakeDat(Category, 300), hexSum([]byte("other")), "checksum mismatch"},
		"garbage":   {[]byte("<html>not found</html> padding padding"), "", "not a valid geosite"},
		"noads":     {fakeDat("cn", 500), "", "no usable"},
		"tooshort":  {fakeDat(Category, 5), "", "no usable"},
		"emptyfile": {nil, "", "not a valid geosite"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			u := serve(t, c.data, c.sum)
			u.Host = h
			if _, err := u.Run(context.Background(), "t"); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if _, err := os.Stat(h.OverrideDir()); err == nil {
				t.Fatal("override dir was created for rejected data")
			}
			if h.restarts != 0 {
				t.Fatal("xray was restarted for rejected data")
			}
		})
	}
}

func TestUpdateXrayRejectsAndRollsBack(t *testing.T) {
	// 1) xray -test fails: nothing changes
	h := newHost(t)
	data := fakeDat(Category, 300)
	u := serve(t, data, "")
	u.Host = h
	h.checkErr = errors.New("boom")
	if _, err := u.Run(context.Background(), "t"); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(h.OverrideDir()); err == nil || h.restarts != 0 {
		t.Fatal("state changed after a failed xray test")
	}
	if _, err := os.Stat(h.OverrideDir() + ".new"); err == nil {
		t.Fatal("staging dir left behind")
	}

	// 2) restart fails with the new data: the previous override is restored
	h = newHost(t)
	old := fakeDat(Category, 150)
	os.MkdirAll(h.OverrideDir(), 0o755)
	os.WriteFile(filepath.Join(h.OverrideDir(), "geosite.dat"), old, 0o644)
	os.WriteFile(filepath.Join(h.OverrideDir(), "geoip.dat"), []byte("geoip"), 0o644)
	u = serve(t, data, "")
	u.Host = h
	h.restartErrs = []error{errors.New("start failed")}
	if _, err := u.Run(context.Background(), "t"); err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("err = %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(h.OverrideDir(), "geosite.dat"))
	if string(got) != string(old) {
		t.Fatal("previous data was not restored")
	}
	if h.restarts != 2 {
		t.Fatalf("expected a second restart after rollback, got %d", h.restarts)
	}

	// 3) same failure with no previous override: back to the installer's files
	h = newHost(t)
	u = serve(t, data, "")
	u.Host = h
	h.restartErrs = []error{errors.New("start failed")}
	if _, err := u.Run(context.Background(), "t"); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(h.OverrideDir()); err == nil {
		t.Fatal("override dir should be gone after rollback")
	}
}

func TestRedirectPolicy(t *testing.T) {
	u := New(&fakeHost{})
	cr := u.Client.CheckRedirect
	mk := func(raw string) *http.Request { r, _ := http.NewRequest("GET", raw, nil); return r }
	if err := cr(mk("https://release-assets.githubusercontent.com/x"), nil); err != nil {
		t.Errorf("github asset host refused: %v", err)
	}
	for _, bad := range []string{"http://github.com/x", "https://evil.example/x", "https://githubusercontent.com.evil.io/x", "https://127.0.0.1/x"} {
		if cr(mk(bad), nil) == nil {
			t.Errorf("redirect to %s was allowed", bad)
		}
	}
}

package node

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// release builds a fake release server for version ver: checksums.txt and the archive for this machine. The
// "binary" is a shell script that prints `reports` when run as `azad version`.
func release(t *testing.T, ver, reports string, corrupt bool) (base string, hits *[]string) {
	t.Helper()
	asset, err := assetName()
	if err != nil {
		t.Skip(err)
	}
	script := "#!/bin/sh\necho " + reports + "\n"
	var buf strings.Builder
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ n, c string }{{"azad.sh", "x"}, {"azad", script}} {
		_ = tw.WriteHeader(&tar.Header{Name: f.n, Mode: 0o755, Size: int64(len(f.c)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(f.c))
	}
	_ = tw.Close()
	_ = gz.Close()
	data := buf.String()
	sum := sha256.Sum256([]byte(data))
	hexsum := hex.EncodeToString(sum[:])
	if corrupt {
		hexsum = strings.Repeat("0", 64)
	}
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("/v"+ver+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path)
		fmt.Fprintf(w, "%s  other_file\n%s  %s\n", strings.Repeat("b", 64), hexsum, asset)
	})
	mux.HandleFunc("/v"+ver+"/"+asset, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path)
		_, _ = w.Write([]byte(data))
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL + "/v" + ver, &got
}

func installed(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "azad")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho 2.4.1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func content(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallReleaseReplacesTheBinaryAndKeepsTheOldOne(t *testing.T) {
	base, _ := release(t, "2.5.0", "2.5.0", false)
	exe := installed(t)
	var states []string
	if err := InstallRelease(context.Background(), http.DefaultClient, base, "2.5.0", exe, func(s string) { states = append(states, s) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content(t, exe), "2.5.0") {
		t.Fatalf("the binary was not replaced: %q", content(t, exe))
	}
	if !strings.Contains(content(t, exe+".old"), "2.4.1") {
		t.Fatalf("the previous binary must stay at azad.old")
	}
	if fi, _ := os.Stat(exe); fi.Mode()&0o111 == 0 {
		t.Fatalf("the new binary is not executable")
	}
	if strings.Join(states, ",") != "downloading,installing" {
		t.Fatalf("progress states: %v", states)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".azad-*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left behind: %v", left)
	}
}

func TestInstallReleaseRefusesBadInputAndLeavesTheBinaryAlone(t *testing.T) {
	asset, err := assetName()
	if err != nil {
		t.Skip(err)
	}
	cases := []struct {
		name string
		ver  string // asked
		rel  func(t *testing.T) string
		want string
	}{
		{"checksum does not match", "2.5.0", func(t *testing.T) string { b, _ := release(t, "2.5.0", "2.5.0", true); return b }, "checksum mismatch"},
		{"binary reports another version", "2.5.0", func(t *testing.T) string { b, _ := release(t, "2.5.0", "2.4.9", false); return b }, "reports version"},
		{"not a release number", "latest", func(t *testing.T) string { return "http://127.0.0.1:1" }, "not a release number"},
		{"release does not exist", "2.5.0", func(t *testing.T) string {
			ts := httptest.NewServer(http.NotFoundHandler())
			t.Cleanup(ts.Close)
			return ts.URL + "/v2.5.0"
		}, "answered 404"},
		{"checksums.txt lacks this machine", "2.5.0", func(t *testing.T) string {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, "%s  azad_other.tar.gz\n", strings.Repeat("a", 64))
			}))
			t.Cleanup(ts.Close)
			return ts.URL + "/v2.5.0"
		}, "no entry for " + asset},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			exe := installed(t)
			err := InstallRelease(context.Background(), http.DefaultClient, c.rel(t), c.ver, exe, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want one containing %q", err, c.want)
			}
			if !strings.Contains(content(t, exe), "2.4.1") {
				t.Fatalf("the binary must not change when a check fails")
			}
			if _, e := os.Stat(exe + ".old"); e == nil {
				t.Fatalf("no .old file may appear when nothing was replaced")
			}
		})
	}
}

func TestInstallReleaseSaysWhyAReadOnlyDirectoryCannotBeUpdated(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	base, hits := release(t, "2.5.0", "2.5.0", false)
	exe := installed(t)
	dir := filepath.Dir(exe)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	err := InstallRelease(context.Background(), http.DefaultClient, base, "2.5.0", exe, nil)
	if err == nil || !strings.Contains(err.Error(), "run the install command") {
		t.Fatalf("a read-only directory must give the instruction, got %v", err)
	}
	if len(*hits) != 0 {
		t.Fatalf("nothing may be downloaded when the result cannot be installed: %v", *hits)
	}
}

func TestVersionCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
		ok   bool
	}{{"2.4.1", "2.5.0", -1, true}, {"2.5.0", "2.5.0", 0, true}, {"2.10.0", "2.9.9", 1, true}, {"dev", "2.5.0", 0, false}, {"2.5", "2.5.0", 0, false}, {"v2.5.0", "2.5.0", 0, false}, {"2.5.0; rm", "2.5.0", 0, false}} {
		got, ok := CompareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("CompareVersions(%q,%q) = %d,%v want %d,%v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func TestAgentRefusesOrdersThatAreNotAReleaseOrWouldGoBack(t *testing.T) {
	for _, c := range []struct{ have, to, want string }{
		{"2.5.0", "2.4.0", "older version"},
		{"2.5.0", "latest", "not a release number"},
		{"2.5.0", "2.5.0; reboot", "not a release number"},
	} {
		a := &Agent{Version: c.have}
		a.takeOrder(UpdateOrder{To: c.to, ID: 7})
		if a.updState != "failed" || !strings.Contains(a.updErr, c.want) || a.updating {
			t.Errorf("order %s -> %s: state=%q err=%q updating=%v, want a failure mentioning %q", c.have, c.to, a.updState, a.updErr, a.updating, c.want)
		}
		if a.updID != 7 {
			t.Errorf("the request id must be remembered so the answer reaches the right request, got %d", a.updID)
		}
	}
	// the same request is not taken twice
	a := &Agent{Version: "2.5.0", updID: 7, updState: "failed", updErr: "x"}
	a.takeOrder(UpdateOrder{To: "2.6.0", ID: 7})
	if a.updating || a.updErr != "x" {
		t.Errorf("a request already handled must be ignored")
	}
}

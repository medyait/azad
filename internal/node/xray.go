// Azad — MedyaIT · designed by Saeed

package node

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	xrayReleases = "https://github.com/XTLS/Xray-core/releases/download"
	maxXrayZip   = 150 << 20
)

var xrayLineRe = regexp.MustCompile(`^Xray (\d{1,4}\.\d{1,4}\.\d{1,4})\b`)

// XrayNumber takes "26.11.9" out of the line `xray version` prints ("" when it is not such a line).
func XrayNumber(line string) string {
	if m := xrayLineRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
		return m[1]
	}
	return ""
}

func xrayAsset() (string, error) {
	switch runtime.GOARCH {
	case "amd64":
		return "Xray-linux-64.zip", nil
	case "arm64":
		return "Xray-linux-arm64-v8a.zip", nil
	}
	return "", fmt.Errorf("no Xray build for %s", runtime.GOARCH)
}

// fetchXray downloads Xray `ver`, checks it against the digest published with it and that it runs and is that
// version, and returns the path of the new binary in a temporary folder next to bin. The caller removes the folder.
// The digest comes from the same place as the file: this catches a damaged download, not a hostile Xray release.
func fetchXray(ctx context.Context, hc *http.Client, base, ver, bin string) (fresh, tmp string, err error) {
	if _, ok := ParseVersion(ver); !ok {
		return "", "", fmt.Errorf("%q is not a version number", ver)
	}
	asset, err := xrayAsset()
	if err != nil {
		return "", "", err
	}
	if err := CanReplace(bin); err != nil {
		return "", "", err
	}
	if tmp, err = os.MkdirTemp(filepath.Dir(bin), ".azad-xray-*"); err != nil {
		return "", "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(tmp)
			tmp = ""
		}
	}()
	url := base + "/v" + ver + "/" + asset
	var dgst strings.Builder
	if err = fetchLimited(ctx, hc, url+".dgst", maxChecksums, &dgst); err != nil {
		return "", tmp, fmt.Errorf("digest: %w", err)
	}
	want := ""
	for _, l := range strings.Split(dgst.String(), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == "SHA2-256" {
			want = strings.ToLower(strings.TrimSpace(v))
		}
	}
	if len(want) != 64 {
		return "", tmp, errors.New("the Xray release has no SHA-256")
	}
	arch := filepath.Join(tmp, asset)
	af, err := os.Create(arch)
	if err != nil {
		return "", tmp, err
	}
	h := sha256.New()
	err = fetchLimited(ctx, hc, url, maxXrayZip, io.MultiWriter(af, h))
	if cerr := af.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", tmp, fmt.Errorf("download: %w", err)
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return "", tmp, errors.New("checksum mismatch for Xray")
	}
	fresh = filepath.Join(tmp, "xray")
	if err = unzipOne(arch, "xray", fresh); err != nil {
		return "", tmp, err
	}
	vctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	out, err := exec.CommandContext(vctx, fresh, "version").Output()
	if err != nil {
		return "", tmp, fmt.Errorf("the new Xray does not run on this machine: %v", err)
	}
	line, _, _ := strings.Cut(string(out), "\n")
	if got := XrayNumber(line); got != ver {
		return "", tmp, fmt.Errorf("the download is Xray %q, not %q", got, ver)
	}
	return fresh, tmp, nil
}

func unzipOne(archive, name, dst string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name != name || !f.Mode().IsRegular() {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, maxXrayZip+1))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil && n > maxXrayZip {
			err = errors.New("the binary in the archive is too large")
		}
		return err
	}
	return fmt.Errorf("the archive has no %s", name)
}

// swapXray puts the new binary in place and starts the core with it. If the core does not come up, the old
// binary goes back, so a bad version never leaves the node without a core.
func (a *Agent) swapXray(fresh string) error {
	old := a.Bin + ".old"
	_ = os.Remove(old)
	// A second name for the old binary, then one rename over it: there is no moment without a core on disk for the
	// watchdog to trip over.
	if err := os.Link(a.Bin, old); err != nil {
		return err
	}
	back := func(cause error) error {
		if err := os.Rename(old, a.Bin); err != nil {
			return fmt.Errorf("%v; putting the old Xray back failed too: %v", cause, err)
		}
		if err := a.X.Restart(); err != nil {
			log.Printf("node: restarting the old Xray: %v", err)
		}
		return cause
	}
	if err := os.Rename(fresh, a.Bin); err != nil {
		return back(err)
	}
	if inbs, _ := a.St.Inbounds(); len(inbs) == 0 {
		return nil // nothing to serve, so nothing to start
	}
	if err := a.X.Restart(); err != nil {
		return back(fmt.Errorf("the new Xray did not start, the old one was put back: %w", err))
	}
	return nil
}

// takeXrayOrder starts the Xray update the panel asked for, once per request.
func (a *Agent) takeXrayOrder(o UpdateOrder) {
	a.mu.Lock()
	if a.updating || o.ID == a.updID || XrayNumber(a.xrayVer) == o.To {
		a.mu.Unlock()
		return
	}
	a.updID, a.updating, a.updState, a.updErr = o.ID, true, "downloading", ""
	a.mu.Unlock()
	go a.runXrayUpdate(o)
}

func (a *Agent) runXrayUpdate(o UpdateOrder) {
	hc := a.HC
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Minute}
	}
	ctx, stop := context.WithTimeout(context.Background(), 12*time.Minute)
	defer stop()
	base := xrayReleases
	if a.XrayBase != "" {
		base = strings.TrimRight(a.XrayBase, "/")
	}
	fresh, tmp, err := fetchXray(ctx, hc, base, o.To, a.Bin)
	if err == nil {
		a.mu.Lock()
		a.updState = "installing"
		a.mu.Unlock()
		err = a.swapXray(fresh)
		os.RemoveAll(tmp)
	}
	ver := a.X.Version()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.updating, a.xrayVer = false, ver
	if err != nil {
		a.updState, a.updErr = "failed", err.Error()
		log.Printf("node: Xray update to %s failed: %v", o.To, err)
		return
	}
	a.updState = ""
	log.Printf("node: now running %s", ver)
}

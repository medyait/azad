package node

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	signed "azad/internal/release"
)

// ErrRestartForUpdate is what Run returns after it put a new binary in place. The caller should exit; the
// service manager (Restart=always in the unit that install.sh writes) starts the new binary.
var ErrRestartForUpdate = errors.New("the agent was updated and must restart")

const (
	defaultRepo    = "medyait/azad"
	maxArchive     = 300 << 20
	maxChecksums   = 1 << 20
	versionTimeout = 15 * time.Second
)

var repoRe = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// ReleaseKeys is a variable only so that tests can set keys of their own.
var ReleaseKeys = signed.Embedded

// repoOf reads the GitHub repository the installer recorded next to the binary ("owner/name").
func repoOf(exe string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "repo"))
	if err != nil {
		return defaultRepo
	}
	if r := strings.TrimSpace(string(b)); repoRe.MatchString(r) {
		return r
	}
	return defaultRepo
}

// CanReplace tells whether the binary at exe can be replaced by this process, and why not. A node installed
// before 2.5.0 runs under a unit that makes /usr read-only, which this catches.
func CanReplace(exe string) error {
	dir := filepath.Dir(exe)
	f, err := os.CreateTemp(dir, ".azad-write-test-*")
	if err != nil {
		return fmt.Errorf("the service cannot write to %s (%v); run the install command from the Nodes page once on this server, it fixes the service file", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// assetName is the release archive for this machine.
func assetName() (string, error) {
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return "azad_linux_" + runtime.GOARCH + ".tar.gz", nil
	}
	return "", fmt.Errorf("no release build for %s", runtime.GOARCH)
}

func fetchLimited(ctx context.Context, hc *http.Client, url string, max int64, dst io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, max+1))
	if err != nil {
		return err
	}
	if n > max {
		return fmt.Errorf("%s is larger than %d bytes", url, max)
	}
	return nil
}

// checksumFor finds the SHA-256 of `file` in a checksums.txt ("<hex>  <name>" per line).
func checksumFor(sums, file string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			if len(f[0]) == 64 {
				if _, err := hex.DecodeString(f[0]); err == nil {
					return strings.ToLower(f[0]), nil
				}
			}
			return "", fmt.Errorf("checksums.txt has a malformed line for %s", file)
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", file)
}

// extractBinary copies the file named "azad" out of a .tar.gz into dst.
func extractBinary(archive, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return errors.New("the archive has no azad binary")
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || filepath.Base(h.Name) != "azad" {
			continue
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(tr, maxArchive+1))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if n > maxArchive {
			return errors.New("the binary in the archive is too large")
		}
		return os.Chmod(dst, 0o755)
	}
}

// InstallRelease downloads release `ver` from `base` (…/releases/download/v<ver>), checks the archive against
// the release's checksums.txt, checks that the new binary really reports `ver`, and puts it at exe. The old
// binary stays at exe+".old". Nothing is touched before every check has passed. progress may be nil.
func InstallRelease(ctx context.Context, hc *http.Client, base, ver, exe string, progress func(state string)) error {
	if _, ok := ParseVersion(ver); !ok {
		return fmt.Errorf("%q is not a release number", ver)
	}
	if progress == nil {
		progress = func(string) {}
	}
	asset, err := assetName()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if err := CanReplace(exe); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".azad-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	progress("downloading")
	var sums strings.Builder
	if err := fetchLimited(ctx, hc, base+"/checksums.txt", maxChecksums, &sums); err != nil {
		return fmt.Errorf("checksums: %w", err)
	}
	// With a key in this build the list itself must be signed for this very version, before anything in it is used.
	if keys := ReleaseKeys(); len(keys) > 0 {
		var sig strings.Builder
		if err := fetchLimited(ctx, hc, base+"/"+signed.SigName, 1<<10, &sig); err != nil {
			return fmt.Errorf("release %s has no signature: %w", ver, err)
		}
		if err := signed.Verify(keys, "v"+ver, []byte(sums.String()), []byte(sig.String())); err != nil {
			return err
		}
	}
	want, err := checksumFor(sums.String(), asset)
	if err != nil {
		return err
	}
	arch := filepath.Join(tmp, asset)
	af, err := os.Create(arch)
	if err != nil {
		return err
	}
	h := sha256.New()
	err = fetchLimited(ctx, hc, base+"/"+asset, maxArchive, io.MultiWriter(af, h))
	if cerr := af.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("checksum mismatch for %s: the download is corrupted or not the release", asset)
	}

	progress("installing")
	fresh := filepath.Join(tmp, "azad.new")
	if err := extractBinary(arch, fresh); err != nil {
		return err
	}
	vctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	out, err := exec.CommandContext(vctx, fresh, "version").Output()
	if err != nil {
		return fmt.Errorf("the new binary does not run on this machine: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != ver {
		return fmt.Errorf("the new binary reports version %q, not %q", got, ver)
	}
	// Same directory as exe, so the final rename is atomic.
	staged := exe + ".new"
	if err := copyFile(fresh, staged, 0o755); err != nil {
		return err
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		_ = os.Remove(staged)
		return err
	}
	if err := os.Rename(staged, exe); err != nil {
		_ = os.Rename(old, exe) // put the old one back
		_ = os.Remove(staged)
		return err
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

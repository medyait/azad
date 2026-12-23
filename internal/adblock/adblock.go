// Azad — MedyaIT · designed by Saeed

// Package adblock keeps the ad-blocking data fresh: it downloads a new geosite.dat, checks it, tests it with Xray,
// swaps it in with a rollback, and validates the admin's own list of blocked sites.
package adblock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Category is the geosite list used by the ad blocker.
const Category = "CATEGORY-ADS-ALL"

// minAds is a sanity floor: a file with fewer ad entries than this is not a real ad list.
const minAds = 100

const maxDownload = 64 << 20

type Source struct {
	Name   string
	URL    string
	SumURL string // optional "<sha256>  <file>" file next to the data
}

// Sources are fixed on purpose: the admin picks a name, never a URL.
var Sources = map[string]Source{
	"v2fly": {Name: "v2fly/domain-list-community",
		URL:    "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat",
		SumURL: "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat.sha256sum"},
	"loyalsoldier": {Name: "Loyalsoldier/v2ray-rules-dat",
		URL:    "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat",
		SumURL: "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat.sha256sum"},
}

// Host is what the updater needs from the Xray manager.
type Host interface {
	// AssetDir is the directory Xray reads geosite.dat/geoip.dat from right now.
	AssetDir() string
	// OverrideDir is where an updated geosite.dat is kept (must be writable).
	OverrideDir() string
	// BinAssetDir holds the geoip.dat/geosite.dat that shipped with the installer.
	BinAssetDir() string
	// CheckAssets runs Xray in test mode against a config that uses the ad list, with dir as its asset folder.
	CheckAssets(dir string) error
	Restart() error
}

type Result struct {
	Source   string `json:"source"`
	Size     int    `json:"size"`
	Ads      int    `json:"ads"`
	SHA256   string `json:"sha256"`
	Verified bool   `json:"verified"` // the published checksum was found and matched
}

type Updater struct {
	Host    Host
	Client  *http.Client
	Sources map[string]Source
	// SkipRestart leaves Xray running (the new data is read at its next start). Use it while the ad blocker is off.
	SkipRestart bool
}

var busy sync.Mutex

// New returns an updater whose HTTP client only follows https redirects inside GitHub.
func New(h Host) *Updater {
	return &Updater{Host: h, Sources: Sources, Client: &http.Client{
		Timeout: 3 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			if !githubHost(req.URL) {
				return fmt.Errorf("refusing redirect to %s", req.URL.Host)
			}
			return nil
		},
	}}
}

func githubHost(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com"))
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "azad-adblock-updater")
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("download is larger than the allowed size")
	}
	return b, nil
}

// Run downloads, verifies and installs the data for the named source, then restarts Xray.
// Only one update runs at a time. If anything fails the previous data stays in place.
func (u *Updater) Run(ctx context.Context, source string) (Result, error) {
	src, ok := u.Sources[source]
	if !ok {
		return Result{}, errors.New("unknown source")
	}
	if !busy.TryLock() {
		return Result{}, ErrBusy
	}
	defer busy.Unlock()

	data, err := u.get(ctx, src.URL, maxDownload)
	if err != nil {
		return Result{}, err
	}
	sum := sha256.Sum256(data)
	res := Result{Source: source, Size: len(data), SHA256: hex.EncodeToString(sum[:])}
	if src.SumURL != "" {
		if b, err := u.get(ctx, src.SumURL, 4096); err == nil {
			f := strings.Fields(string(b))
			if len(f) == 0 || !strings.EqualFold(f[0], res.SHA256) {
				return res, errors.New("checksum mismatch: the download is corrupted, nothing was changed")
			}
			res.Verified = true
		}
	}
	codes, err := Inspect(data)
	if err != nil {
		return res, fmt.Errorf("the downloaded file is not a valid geosite.dat: %w", err)
	}
	if res.Ads = codes[Category]; res.Ads < minAds {
		return res, fmt.Errorf("the downloaded file has no usable %s list (%d entries)", Category, res.Ads)
	}
	if err := u.install(data); err != nil {
		return res, err
	}
	return res, nil
}

func linkOrCopy(from, to string) error {
	_ = os.Remove(to)
	if err := os.Symlink(from, to); err == nil {
		return nil
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

func (u *Updater) install(data []byte) error {
	over := filepath.Clean(u.Host.OverrideDir())
	stage, old := over+".new", over+".old"
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "geosite.dat"), data, 0o644); err != nil {
		return err
	}
	// geoip.dat is not updated here; it is linked from the installer's folder so both files live together.
	if err := linkOrCopy(filepath.Join(u.Host.BinAssetDir(), "geoip.dat"), filepath.Join(stage, "geoip.dat")); err != nil {
		return fmt.Errorf("geoip.dat not found next to xray: %w", err)
	}
	if err := u.Host.CheckAssets(stage); err != nil {
		return fmt.Errorf("xray rejected the new data, nothing was changed: %w", err)
	}
	_ = os.RemoveAll(old)
	hadOld := false
	if _, err := os.Stat(over); err == nil {
		if err := os.Rename(over, old); err != nil {
			return err
		}
		hadOld = true
	}
	if err := os.Rename(stage, over); err != nil {
		if hadOld {
			_ = os.Rename(old, over)
		}
		return err
	}
	if u.SkipRestart {
		_ = os.RemoveAll(old)
		return nil
	}
	if err := u.Host.Restart(); err != nil {
		_ = os.RemoveAll(over)
		if hadOld {
			_ = os.Rename(old, over)
		}
		_ = u.Host.Restart()
		return fmt.Errorf("xray did not start with the new data; the previous data was restored: %w", err)
	}
	_ = os.RemoveAll(old)
	return nil
}

// Reset removes the updated data so Xray goes back to the files shipped with the installer.
func (u *Updater) Reset() error {
	if !busy.TryLock() {
		return ErrBusy
	}
	defer busy.Unlock()
	if err := os.RemoveAll(u.Host.OverrideDir()); err != nil {
		return err
	}
	if u.SkipRestart {
		return nil
	}
	return u.Host.Restart()
}

type Status struct {
	Updated bool   `json:"updated"` // true when the downloaded copy is the one in use
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	MTime   int64  `json:"mtime"`
	Ads     int    `json:"ads"`
	Error   string `json:"error,omitempty"`
}

// Describe reports which geosite.dat Xray uses and how many ad entries it has.
func Describe(h Host) Status {
	dir := h.AssetDir()
	p := filepath.Join(dir, "geosite.dat")
	st := Status{Path: p, Updated: filepath.Clean(dir) == filepath.Clean(h.OverrideDir())}
	fi, err := os.Stat(p)
	if err != nil {
		st.Error = "geosite.dat not found"
		return st
	}
	st.Size, st.MTime = fi.Size(), fi.ModTime().Unix()
	b, err := os.ReadFile(p)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	codes, err := Inspect(b)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Ads = codes[Category]
	return st
}

// ---------- geosite.dat reader ----------

func varint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < len(b) && i < 10; i++ {
		v |= uint64(b[i]&0x7f) << (7 * uint(i))
		if b[i] < 0x80 {
			return v, i + 1
		}
	}
	return 0, 0
}

// fields walks one protobuf message and calls f(fieldNumber, payload) for every length-delimited field.
func fields(b []byte, f func(num uint64, p []byte)) error {
	for len(b) > 0 {
		tag, n := varint(b)
		if n == 0 {
			return errors.New("bad protobuf")
		}
		b = b[n:]
		switch tag & 7 {
		case 0:
			_, n = varint(b)
			if n == 0 {
				return errors.New("bad protobuf")
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return errors.New("bad protobuf")
			}
			b = b[8:]
		case 5:
			if len(b) < 4 {
				return errors.New("bad protobuf")
			}
			b = b[4:]
		case 2:
			l, n := varint(b)
			if n == 0 || uint64(len(b)-n) < l {
				return errors.New("bad protobuf")
			}
			f(tag>>3, b[n:n+int(l)])
			b = b[n+int(l):]
		default:
			return errors.New("bad protobuf")
		}
	}
	return nil
}

// Inspect reads a geosite.dat (GeoSiteList) and returns the number of domain entries per list code (upper-case).
func Inspect(data []byte) (map[string]int, error) {
	if len(data) < 16 {
		return nil, errors.New("file is too small")
	}
	out := map[string]int{}
	err := fields(data, func(num uint64, p []byte) {
		if num != 1 {
			return
		}
		var code string
		n := 0
		_ = fields(p, func(fn uint64, q []byte) {
			switch fn {
			case 1:
				code = strings.ToUpper(string(q))
			case 2:
				n++
			}
		})
		if code != "" {
			out[code] += n
		}
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no lists found")
	}
	return out, nil
}

// ---------- custom block list ----------

const maxCustom = 2000

func validLabels(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	ls := strings.Split(s, ".")
	for _, l := range ls {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	// the last label must contain a letter so a bare IP address is not accepted as a domain
	return strings.ContainsAny(ls[len(ls)-1], "abcdefghijklmnopqrstuvwxyz")
}

// ParseCustom checks the admin's block list (one entry per line) and returns Xray routing rules.
//
//	example.com          → domain:example.com (the domain and every subdomain)
//	domain:example.com   → same
//	full:ads.example.com → exactly that host
//	keyword:tracker      → any host containing the word
//
// Lines starting with # are comments. Pasted URLs are reduced to their host.
func ParseCustom(text string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(why string) error { return fmt.Errorf("line %d (%.40q): %s", n+1, line, why) }
		line = strings.ToLower(line)
		kind, val := "domain", line
		for _, p := range []string{"domain:", "full:", "keyword:"} {
			if strings.HasPrefix(line, p) {
				kind, val = strings.TrimSuffix(p, ":"), strings.TrimSpace(line[len(p):])
			}
		}
		if i := strings.Index(val, "://"); i >= 0 {
			val = val[i+3:]
		}
		if i := strings.IndexAny(val, "/?#"); i >= 0 {
			val = val[:i]
		}
		val = strings.TrimPrefix(strings.TrimPrefix(val, "*."), ".")
		if strings.ContainsAny(val, " \t,;|\"'`<>(){}[]\\") {
			return nil, bad("only one site per line, with letters, digits, dot, dash")
		}
		var rule string
		switch kind {
		case "keyword":
			if len(val) < 3 || len(val) > 64 || strings.Trim(val, "abcdefghijklmnopqrstuvwxyz0123456789._-") != "" {
				return nil, bad("a keyword needs 3 to 64 letters, digits, dot or dash")
			}
			rule = val // Xray treats a plain string as "contains"
		default:
			if !validLabels(val) {
				return nil, bad("not a valid domain (use ASCII/punycode, like example.com)")
			}
			rule = kind + ":" + val
		}
		if !seen[rule] {
			seen[rule] = true
			out = append(out, rule)
		}
		if len(out) > maxCustom {
			return nil, fmt.Errorf("too many entries (max %d)", maxCustom)
		}
	}
	return out, nil
}

// ---------- bookkeeping shared by the panel and the weekly job ----------

// DefaultSource has far more entries than the lists that ship with Xray (about 217k against about 900 when this was written).
const DefaultSource = "loyalsoldier"

var ErrBusy = errors.New("an update is already running")

// Settings is the part of the store the updater records its state in.
type Settings interface {
	Setting(key string) string
	SetSetting(key, val string) error
}

// SourceOf returns the configured source name, falling back to the default.
func SourceOf(st Settings) string {
	if s := st.Setting("adblock_source"); Sources[s].URL != "" {
		return s
	}
	return DefaultSource
}

// RunRecorded runs an update and stores when it ran and how it ended. The next automatic try is
// a week after a success and a day after a failure.
func (u *Updater) RunRecorded(ctx context.Context, st Settings, source string) (Result, error) {
	res, err := u.Run(ctx, source)
	if errors.Is(err, ErrBusy) {
		return res, err
	}
	now := time.Now()
	next := now.Add(7 * 24 * time.Hour)
	if err != nil {
		_ = st.SetSetting("adblock_error", err.Error())
		next = now.Add(24 * time.Hour)
	} else {
		_ = st.SetSetting("adblock_error", "")
		_ = st.SetSetting("adblock_updated", fmt.Sprint(now.Unix()))
		_ = st.SetSetting("adblock_used", source)
	}
	_ = st.SetSetting("adblock_next", fmt.Sprint(next.Unix()))
	return res, err
}

// AutoDue reports whether the weekly automatic update should run now.
func AutoDue(st Settings, now time.Time) bool {
	if st.Setting("adblock") != "1" || st.Setting("adblock_auto") != "1" {
		return false
	}
	var next int64
	fmt.Sscan(st.Setting("adblock_next"), &next)
	return now.Unix() >= next
}

// Azad — MedyaIT · designed by Saeed

// Package routing builds the client routing profile that the subscription offers to apps.
//
// What is known and what is not (checked against the vendors' own documentation, not against a running app):
//   - Happ and INCY read a response header `routing: happ://routing/onadd/<base64 JSON>` of the subscription
//     and apply the profile. The profile is JSON with the fields below; the geo files it names are downloaded
//     by the app itself.
//   - Other apps (Hiddify, v2rayNG, Streisand, ...) ignore that header. This package does nothing for them.
package routing

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Defaults. The geo files are the Iran rule sets published at github.com/Chocolate4U/Iran-v2ray-rules;
// the tags used below are the ones that repository lists for its geoip.dat and geosite.dat.
const (
	DefaultGeoIP   = "https://raw.githubusercontent.com/Chocolate4U/Iran-v2ray-rules/release/geoip.dat"
	DefaultGeoSite = "https://raw.githubusercontent.com/Chocolate4U/Iran-v2ray-rules/release/geosite.dat"
	DefaultHomeDNS = "178.22.122.100"
	ProfileName    = "Azad"

	MaxEntries = 100  // per custom list
	MaxLink    = 6000 // bytes of the finished header value; proxies and CDNs limit header size
)

// Options is what the owner chose.
type Options struct {
	IranDirect   bool     // Iranian sites and addresses go direct
	BlockAds     bool     // advertising domains are blocked
	BlockMalware bool     // malware, phishing and cryptominer domains and addresses are blocked
	Direct       []string // extra domains that go direct
	Proxy        []string // extra domains that always go through the proxy
	Block        []string // extra domains that are blocked
	GeoIPURL     string
	GeoSiteURL   string
	HomeDNS      string // resolver used for direct (Iranian) names
	Rev          int64  // changes whenever the owner changes the profile; apps use it to know the profile is newer
}

// profile mirrors the fields documented by Happ for a routing profile. All values are strings or lists of
// strings, as in the vendor's examples.
type profile struct {
	Name              string            `json:"Name"`
	GlobalProxy       string            `json:"GlobalProxy"`
	RemoteDNSType     string            `json:"RemoteDNSType"`
	RemoteDNSDomain   string            `json:"RemoteDNSDomain"`
	RemoteDNSIP       string            `json:"RemoteDNSIP"`
	DomesticDNSType   string            `json:"DomesticDNSType"`
	DomesticDNSDomain string            `json:"DomesticDNSDomain"`
	DomesticDNSIP     string            `json:"DomesticDNSIP"`
	Geoipurl          string            `json:"Geoipurl"`
	Geositeurl        string            `json:"Geositeurl"`
	LastUpdated       string            `json:"LastUpdated"`
	DnsHosts          map[string]string `json:"DnsHosts"`
	DirectSites       []string          `json:"DirectSites"`
	DirectIp          []string          `json:"DirectIp"`
	ProxySites        []string          `json:"ProxySites"`
	ProxyIp           []string          `json:"ProxyIp"`
	BlockSites        []string          `json:"BlockSites"`
	BlockIp           []string          `json:"BlockIp"`
	DomainStrategy    string            `json:"DomainStrategy"`
	FakeDNS           string            `json:"FakeDNS"`
}

// Empty reports whether the options would produce a profile that changes nothing.
func (o Options) Empty() bool {
	return !o.IranDirect && !o.BlockAds && !o.BlockMalware && len(o.Direct)+len(o.Proxy)+len(o.Block) == 0
}

func nz(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

func appendUnique(dst []string, add ...string) []string {
	seen := map[string]bool{}
	for _, d := range dst {
		seen[d] = true
	}
	for _, a := range add {
		if !seen[a] {
			seen[a] = true
			dst = append(dst, a)
		}
	}
	return dst
}

// Profile returns the JSON profile.
func (o Options) Profile() ([]byte, error) {
	p := profile{
		Name:            ProfileName,
		GlobalProxy:     "true",
		RemoteDNSType:   "DoH",
		RemoteDNSDomain: "https://cloudflare-dns.com/dns-query",
		RemoteDNSIP:     "1.1.1.1",
		DomesticDNSType: "DoU",
		DomesticDNSIP:   o.HomeDNS,
		Geoipurl:        o.GeoIPURL,
		Geositeurl:      o.GeoSiteURL,
		LastUpdated:     strconv.FormatInt(o.Rev, 10),
		DnsHosts:        map[string]string{},
		DomainStrategy:  "IPIfNonMatch",
		FakeDNS:         "false",
	}
	if p.DomesticDNSIP == "" {
		p.DomesticDNSIP = DefaultHomeDNS
	}
	if p.Geoipurl == "" {
		p.Geoipurl = DefaultGeoIP
	}
	if p.Geositeurl == "" {
		p.Geositeurl = DefaultGeoSite
	}
	var ds, di, ps, pi, bs, bi []string
	if o.IranDirect {
		ds = append(ds, "geosite:ir")
		di = append(di, "geoip:ir", "geoip:private")
	}
	ds = appendUnique(ds, o.Direct...)
	ps = appendUnique(ps, o.Proxy...)
	if o.BlockAds {
		bs = append(bs, "geosite:category-ads-all")
	}
	if o.BlockMalware {
		bs = append(bs, "geosite:malware", "geosite:phishing", "geosite:cryptominers")
		bi = append(bi, "geoip:malware", "geoip:phishing")
	}
	bs = appendUnique(bs, o.Block...)
	p.DirectSites, p.DirectIp, p.ProxySites, p.ProxyIp, p.BlockSites, p.BlockIp = nz(ds), nz(di), nz(ps), nz(pi), nz(bs), nz(bi)
	return json.Marshal(p)
}

// Link is the value of the `routing` response header and of the happ:// deep link.
func (o Options) Link() (string, error) {
	b, err := o.Profile()
	if err != nil {
		return "", err
	}
	l := "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(b)
	if len(l) > MaxLink {
		return "", fmt.Errorf("the routing profile is too large (%d bytes, limit %d): shorten the custom lists", len(l), MaxLink)
	}
	return l, nil
}

var (
	tagRe    = regexp.MustCompile(`^[a-z0-9@!_.\-]{1,64}$`)
	domainRe = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_\-.]{0,251}[a-z0-9_])?$`)
)

// ParseSites reads a list of domains, one per line or separated by commas or spaces. Accepted forms:
// `geosite:tag`, `domain:example.com`, `full:www.example.com`, `keyword:word`, or a bare `example.com`
// (taken as `domain:example.com`). Anything else is an error, because a bad entry would be sent to every client.
func ParseSites(text string) ([]string, error) {
	return parse(text, func(e string) (string, error) {
		l := strings.ToLower(e)
		switch {
		case strings.HasPrefix(l, "geosite:"):
			if !tagRe.MatchString(l[8:]) {
				return "", fmt.Errorf("invalid geosite tag: %q", e)
			}
			return l, nil
		case strings.HasPrefix(l, "domain:"), strings.HasPrefix(l, "full:"), strings.HasPrefix(l, "keyword:"):
			i := strings.IndexByte(l, ':')
			if !domainRe.MatchString(l[i+1:]) {
				return "", fmt.Errorf("invalid domain: %q", e)
			}
			return l, nil
		}
		if !domainRe.MatchString(l) || !strings.Contains(l, ".") {
			return "", fmt.Errorf("invalid domain: %q", e)
		}
		return "domain:" + l, nil
	})
}

func parse(text string, one func(string) (string, error)) ([]string, error) {
	f := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t' || r == ';' })
	var out []string
	seen := map[string]bool{}
	for _, e := range f {
		v, err := one(e)
		if err != nil {
			return nil, err
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) > MaxEntries {
			return nil, fmt.Errorf("at most %d entries per list", MaxEntries)
		}
	}
	return out, nil
}

// Normalize checks a list typed by the owner and returns it in the form that is stored: one entry per line.
func Normalize(text string) (string, error) {
	l, err := ParseSites(text)
	if err != nil {
		return "", err
	}
	return strings.Join(l, "\n"), nil
}

// Lines splits a stored list.
func Lines(stored string) []string {
	var out []string
	for _, l := range strings.Split(stored, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// CheckURL accepts only an https address without credentials, for the geo files.
func CheckURL(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(v) > 300 || strings.ContainsAny(v, " \t\r\n\"'<>") {
		return errors.New("geo file address must be a plain https:// URL")
	}
	return nil
}

// CheckDNS accepts an IP address (IPv4 or IPv6) or an empty value (default).
func CheckDNS(v string) error {
	if v == "" {
		return nil
	}
	if _, err := netip.ParseAddr(v); err != nil {
		return errors.New("resolver must be an IP address")
	}
	return nil
}

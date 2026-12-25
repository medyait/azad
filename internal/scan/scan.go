// Azad — MedyaIT · designed by Saeed

// Package scan checks whether a website is a good Reality "dest": it must answer TLS 1.3 with ALPN h2.
// The probe is made from this server, so the answer is about this server's network, not the client's.
package scan

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"azad/internal/geo"
)

type Result struct {
	Target     string   `json:"target"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	SNI        string   `json:"sni"`
	IP         string   `json:"ip,omitempty"`
	Feasible   bool     `json:"feasible"`
	TLS        string   `json:"tls,omitempty"`
	ALPN       string   `json:"alpn,omitempty"`
	Cipher     string   `json:"cipher,omitempty"`
	Subject    string   `json:"subject,omitempty"`
	Issuer     string   `json:"issuer,omitempty"`
	NotAfter   int64    `json:"notAfter,omitempty"`
	DaysLeft   int      `json:"daysLeft"`
	CertOK     bool     `json:"certOk"`
	ChainLen   int      `json:"chainLen"`
	ChainBytes int      `json:"chainBytes"`
	LatencyMs  int      `json:"latencyMs"`
	Reasons    []string `json:"reasons,omitempty"`  // why it can not be used
	Warnings   []string `json:"warnings,omitempty"` // usable, but look at this
	Error      string   `json:"error,omitempty"`
}

type Scanner struct {
	Timeout time.Duration
	// AllowIP decides which addresses may be dialed. Nil means PublicIP.
	AllowIP func(netip.Addr) bool
	// Resolve looks a name up. Nil means the system resolver.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// RootCAs is used to check the certificate. Nil means the system roots.
	RootCAs *x509.CertPool
}

var reserved = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "100::/64", "2001:db8::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// PublicIP is false for loopback, private, link-local (cloud metadata), multicast and other non-public ranges.
func PublicIP(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for _, r := range h {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_') {
			return false
		}
	}
	return !strings.HasPrefix(h, ".") && !strings.Contains(h, "..")
}

// ParseTarget splits "host", "host:port" or "[v6]:port" (default port 443).
func ParseTarget(t string) (host string, port int, err error) {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(strings.TrimPrefix(t, "https://"), "http://")
	if i := strings.IndexAny(t, "/?#"); i >= 0 {
		t = t[:i]
	}
	port = 443
	if h, p, e := net.SplitHostPort(t); e == nil {
		host = h
		if port, err = strconv.Atoi(p); err != nil || port < 1 || port > 65535 {
			return "", 0, errors.New("invalid port")
		}
	} else {
		host = strings.Trim(t, "[]")
	}
	if a, e := netip.ParseAddr(host); e == nil {
		return a.String(), port, nil
	}
	if !validHost(host) {
		return "", 0, errors.New("invalid host name")
	}
	return strings.ToLower(host), port, nil
}

func tlsName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS10:
		return "TLS 1.0"
	}
	return fmt.Sprintf("0x%04x", v)
}

func (s *Scanner) timeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return 6 * time.Second
}

func (s *Scanner) resolve(ctx context.Context, host string) (netip.Addr, error) {
	allow := s.AllowIP
	if allow == nil {
		allow = PublicIP
	}
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else if s.Resolve != nil {
		var err error
		if addrs, err = s.Resolve(ctx, host); err != nil {
			return netip.Addr{}, err
		}
	} else {
		var err error
		if addrs, err = net.DefaultResolver.LookupNetIP(ctx, "ip", host); err != nil {
			return netip.Addr{}, errors.New("name does not resolve")
		}
	}
	var v6 netip.Addr
	for _, a := range addrs {
		if !allow(a) {
			continue
		}
		if a.Unmap().Is4() {
			return a.Unmap(), nil
		}
		if !v6.IsValid() {
			v6 = a
		}
	}
	if v6.IsValid() {
		return v6, nil
	}
	return netip.Addr{}, errors.New("this address is not allowed (private, local or reserved range)")
}

func (s *Scanner) handshake(ctx context.Context, ip netip.Addr, port int, sni string, min uint16) (*tls.Conn, error) {
	d := net.Dialer{Timeout: s.timeout()}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	// The certificate is checked by hand below so the result can say what is wrong with it.
	tc := tls.Client(c, &tls.Config{ServerName: sni, MinVersion: min, NextProtos: []string{"h2", "http/1.1"}, InsecureSkipVerify: true})
	_ = c.SetDeadline(time.Now().Add(s.timeout()))
	if err := tc.HandshakeContext(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return tc, nil
}

func firstOr(a []string, def string) string {
	if len(a) > 0 && a[0] != "" {
		return a[0]
	}
	return def
}

// Probe checks one target. sni defaults to the host name when the target is not an IP address.
func (s *Scanner) Probe(ctx context.Context, target, sni string) Result {
	r := Result{Target: strings.TrimSpace(target)}
	host, port, err := ParseTarget(target)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	r.Host, r.Port = host, port
	if sni = strings.TrimSpace(sni); sni == "" {
		if _, e := netip.ParseAddr(host); e != nil {
			sni = host
		}
	}
	r.SNI = sni
	ctx, cancel := context.WithTimeout(ctx, 2*s.timeout())
	defer cancel()
	ip, err := s.resolve(ctx, host)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	r.IP = ip.String()
	if _, inIran := geo.Lookup(ip); inIran || Iranian(host) || Iranian(sni) {
		r.Warnings = append(r.Warnings, IranWarning)
	}
	if Risky(sni) || Risky(host) {
		r.Warnings = append(r.Warnings, RiskyWarning)
	}

	start := time.Now()
	conn, err := s.handshake(ctx, ip, port, sni, tls.VersionTLS13)
	if err != nil {
		r.Error = "TLS 1.3 handshake failed: " + shorten(err)
		r.Reasons = append(r.Reasons, "no TLS 1.3")
		// say what it does support, so the reason is useful
		if c12, e := s.handshake(ctx, ip, port, sni, tls.VersionTLS12); e == nil {
			r.TLS = tlsName(c12.ConnectionState().Version)
			r.ALPN = c12.ConnectionState().NegotiatedProtocol
			r.Error = ""
			c12.Close()
		}
		return r
	}
	r.LatencyMs = int(time.Since(start).Milliseconds())
	defer conn.Close()
	st := conn.ConnectionState()
	r.TLS, r.ALPN, r.Cipher = tlsName(st.Version), st.NegotiatedProtocol, tls.CipherSuiteName(st.CipherSuite)

	if len(st.PeerCertificates) > 0 {
		leaf := st.PeerCertificates[0]
		r.Subject = firstOr([]string{leaf.Subject.CommonName}, firstOr(leaf.DNSNames, ""))
		r.Issuer = firstOr(leaf.Issuer.Organization, leaf.Issuer.CommonName)
		r.NotAfter = leaf.NotAfter.Unix()
		r.DaysLeft = int(time.Until(leaf.NotAfter).Hours() / 24)
		r.ChainLen = len(st.PeerCertificates)
		pool := x509.NewCertPool()
		for _, c := range st.PeerCertificates {
			r.ChainBytes += len(c.Raw)
			pool.AddCert(c)
		}
		_, verr := leaf.Verify(x509.VerifyOptions{DNSName: sni, Intermediates: pool, Roots: s.RootCAs})
		r.CertOK = verr == nil
		if verr != nil {
			r.Warnings = append(r.Warnings, "certificate check: "+shorten(verr))
		}
	}
	if r.TLS == "TLS 1.3" && r.ALPN == "h2" {
		r.Feasible = true
	} else if r.ALPN != "h2" {
		r.Reasons = append(r.Reasons, "no h2 (ALPN: "+firstOr([]string{r.ALPN}, "none")+")")
	}
	return r
}

func shorten(err error) string {
	m := err.Error()
	if i := strings.LastIndex(m, ": "); i >= 0 && len(m) > 90 {
		m = m[i+2:]
	}
	return m
}

// Many probes targets concurrently (at most 8 at a time) and keeps the input order.
func (s *Scanner) Many(ctx context.Context, targets []string, sni string) []Result {
	out := make([]Result, len(targets))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, t string) {
			defer wg.Done()
			defer func() { <-sem }()
			out[i] = s.Probe(ctx, t, sni)
		}(i, t)
	}
	wg.Wait()
	return out
}

// Rank keeps the feasible results, fastest first, and returns at most n.
func Rank(rs []Result, n int) []Result {
	var ok []Result
	for _, r := range rs {
		if r.Feasible {
			ok = append(ok, r)
		}
	}
	sort.SliceStable(ok, func(i, j int) bool { return ok[i].LatencyMs < ok[j].LatencyMs })
	if n > 0 && len(ok) > n {
		ok = ok[:n]
	}
	return ok
}

// Candidates are large, well-known sites that usually answer TLS 1.3 with h2. They are only a starting list:
// the scan decides, and it can only tell what works from this server.
var Candidates = []string{
	"www.amazon.com", "aws.amazon.com", "www.nvidia.com", "www.amd.com",
	"www.intel.com", "www.oracle.com", "www.cisco.com", "www.samsung.com", "www.sony.com", "www.asus.com",
	"www.lenovo.com", "www.dell.com", "www.hp.com", "www.ibm.com", "www.adobe.com", "www.mozilla.org",
	"addons.mozilla.org", "www.speedtest.net", "www.bing.com", "www.yahoo.com", "www.ebay.com", "www.tesla.com",
	"github.com", "www.cloudflare.com", "www.qualcomm.com", "www.spotify.com", "www.zoom.us", "www.salesforce.com",
	"www.google.com", "apps.google.com", "dl.google.com", "drive.google.com", "www.gstatic.com",
	"fonts.gstatic.com", "fonts.googleapis.com", "www.googletagmanager.com",
}

// IranSites are well-known Iranian names. They are never suggested anywhere: the list only lets the panel
// recognise one a person typed, to tag it, to warn about it and to keep this server from contacting it on a team
// member's behalf. A server outside Iran cannot use such a name for Reality.
// Risky reports a name Xray itself warns against as a Reality target because it raises the chance of the server's
// address being blocked (its rule, from infra/conf: .ru, .ir, .cn, apple, icloud, microsoft).
func Risky(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	return strings.HasSuffix(h, ".ru") || strings.HasSuffix(h, ".ir") || strings.HasSuffix(h, ".cn") ||
		strings.Contains(h, "apple") || strings.Contains(h, "icloud") || strings.Contains(h, "microsoft")
}

// DefaultTarget fills a new Reality inbound until the owner picks one found from their own server.
const DefaultTarget = "www.nvidia.com"

var IranSites = []string{
	"tapsi.ir", "snapp.ir", "digikala.com", "divar.ir", "torob.com", "www.aparat.com", "www.filimo.com", "www.alibaba.ir",
}

// Iranian reports whether a name is one of IranSites (with or without www) or sits under .ir.
func Iranian(host string) bool {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(host, ".")), "www.")
	if strings.HasSuffix(h, ".ir") {
		return true
	}
	for _, s := range IranSites {
		if strings.TrimPrefix(s, "www.") == h {
			return true
		}
	}
	return false
}

// RiskyWarning is the warning a result carries for a name Xray itself advises against.
const RiskyWarning = "xray warns against this name as a reality target: it raises the chance of the server address being blocked"

// IranWarning is the warning a result carries when the site is Iranian or its address is in Iran.
const IranWarning = "iranian site: this name does not fit a server outside Iran"

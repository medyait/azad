package web

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// Client IP behind a reverse proxy or CDN.
//
// Headers such as X-Forwarded-For can be written by anyone, so they are read only when the TCP peer itself
// is a proxy the admin listed in the `trusted_proxies` setting. Without that setting the peer address is
// used, exactly as before. Behind Cloudflare, every visitor would otherwise look like one of its servers,
// and five wrong passwords from anywhere would lock everyone out of the login.

// ParseTrusted parses a list of IPs and CIDR ranges separated by commas, spaces or line breaks.
// It returns the valid prefixes and the entries it could not read.
func ParseTrusted(raw string) (ok []netip.Prefix, bad []string) {
	for _, tok := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	}) {
		if p, err := netip.ParsePrefix(tok); err == nil {
			ok = append(ok, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(tok); err == nil {
			a = a.Unmap()
			ok = append(ok, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		bad = append(bad, tok)
	}
	return ok, bad
}

// CheckTrustedSetting validates the setting value and returns it in a clean, comma separated form.
func CheckTrustedSetting(raw string) (string, error) {
	ok, bad := ParseTrusted(raw)
	if len(bad) > 0 {
		return "", fmt.Errorf("not an IP address or range: %s", strings.Join(bad, ", "))
	}
	parts := make([]string, len(ok))
	for i, p := range ok {
		parts[i] = p.String()
	}
	return strings.Join(parts, ", "), nil
}

func inPrefixes(a netip.Addr, ps []netip.Prefix) bool {
	a = a.Unmap()
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP returns the address a request really came from. trusted may be nil.
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || len(trusted) == 0 || !inPrefixes(peer, trusted) {
		return host
	}
	// Cloudflare sets one clean header with the visitor's address. It is believed only when the connection comes
	// from Cloudflare itself: any other proxy passes on whatever the visitor wrote there.
	if v := r.Header.Get("CF-Connecting-IP"); v != "" && inPrefixes(peer, cloudflare) {
		if a, ok := visitor(v); ok {
			return a
		}
	}
	// X-Forwarded-For: each proxy appends the address it received the request from, so the real client is
	// the first entry from the right that is not one of our own proxies. Entries further left are
	// whatever the client claimed.
	if xs := r.Header.Values("X-Forwarded-For"); len(xs) > 0 {
		var chain []string
		for _, h := range xs {
			for _, e := range strings.Split(h, ",") {
				if e = strings.TrimSpace(e); e != "" {
					chain = append(chain, e)
				}
			}
		}
		for i := len(chain) - 1; i >= 0; i-- {
			a, err := netip.ParseAddr(chain[i])
			if err != nil {
				return host // garbage: do not guess
			}
			if !inPrefixes(a, trusted) {
				if v, ok := visitor(chain[i]); ok {
					return v
				}
				return host
			}
		}
		return host
	}
	if a, ok := visitor(r.Header.Get("X-Real-IP")); ok {
		return a
	}
	return host
}

// visitor reads an address from a header. No visitor comes from the machine itself, so a loopback or empty address
// is a forgery and is dropped: 127.0.0.1 passes the panel's allowlist.
func visitor(v string) (string, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	a = a.Unmap().WithZone("")
	if a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() {
		return "", false
	}
	return a.String(), true
}

// cloudflare is the list published at https://www.cloudflare.com/ips/.
var cloudflare = func() []netip.Prefix {
	ps, bad := ParseTrusted("173.245.48.0/20 103.21.244.0/22 103.22.200.0/22 103.31.4.0/22 141.101.64.0/18 108.162.192.0/18 " +
		"190.93.240.0/20 188.114.96.0/20 197.234.240.0/22 198.41.128.0/17 162.158.0.0/15 104.16.0.0/13 104.24.0.0/14 172.64.0.0/13 131.0.72.0/22 " +
		"2400:cb00::/32 2606:4700::/32 2803:f800::/32 2405:b500::/32 2405:8100::/32 2a06:98c0::/29 2c0f:f248::/32")
	if len(bad) > 0 {
		panic("web: bad Cloudflare range")
	}
	return ps
}()

type trustCache struct {
	mu  sync.Mutex
	raw string
	ps  []netip.Prefix
}

func (c *trustCache) get(raw string) []netip.Prefix {
	c.mu.Lock()
	defer c.mu.Unlock()
	if raw != c.raw {
		c.raw = raw
		c.ps, _ = ParseTrusted(raw)
	}
	return c.ps
}

// clientIP is the client address for logging in and for the subscription listener.
func (s *Server) clientIP(r *http.Request) string {
	return ClientIP(r, s.trust.get(s.St.Setting("trusted_proxies")))
}

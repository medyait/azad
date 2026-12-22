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
	// Cloudflare sets one clean header with the visitor's address.
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		if a, err := netip.ParseAddr(v); err == nil {
			return a.Unmap().String()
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
				break // garbage: do not guess
			}
			if !inPrefixes(a, trusted) {
				return a.Unmap().String()
			}
		}
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		if a, err := netip.ParseAddr(v); err == nil {
			return a.Unmap().String()
		}
	}
	return host
}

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

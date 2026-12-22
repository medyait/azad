package web

import (
	"net/http"
	"net/netip"
	"testing"
)

func req(peer string, hdr ...string) *http.Request {
	r, _ := http.NewRequest("GET", "http://x/", nil)
	r.RemoteAddr = peer
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Add(hdr[i], hdr[i+1])
	}
	return r
}

func trusted(t *testing.T, raw string) []netip.Prefix {
	t.Helper()
	ps, bad := ParseTrusted(raw)
	if len(bad) > 0 {
		t.Fatalf("bad entries %v", bad)
	}
	return ps
}

func TestClientIPWithoutTrustedProxiesIgnoresHeaders(t *testing.T) {
	r := req("198.51.100.7:4000", "CF-Connecting-IP", "1.2.3.4", "X-Forwarded-For", "5.6.7.8")
	if got := ClientIP(r, nil); got != "198.51.100.7" {
		t.Fatalf("got %s", got)
	}
}

func TestClientIPHeadersOnlyFromTrustedPeers(t *testing.T) {
	tp := trusted(t, "173.245.48.0/20, 2400:cb00::/32, 10.0.0.1")
	// A stranger cannot lend itself an address with a header.
	if got := ClientIP(req("198.51.100.7:1", "CF-Connecting-IP", "1.2.3.4", "X-Forwarded-For", "1.2.3.4"), tp); got != "198.51.100.7" {
		t.Fatalf("untrusted peer was believed: %s", got)
	}
	// Cloudflare (IPv4 and IPv6 peers).
	if got := ClientIP(req("173.245.48.9:1", "CF-Connecting-IP", "203.0.113.9"), tp); got != "203.0.113.9" {
		t.Fatalf("cloudflare v4: %s", got)
	}
	if got := ClientIP(req("[2400:cb00::5]:443", "CF-Connecting-IP", "2001:db8::1"), tp); got != "2001:db8::1" {
		t.Fatalf("cloudflare v6: %s", got)
	}
	// A broken header from a trusted peer falls back to the peer, it does not make up an address.
	if got := ClientIP(req("10.0.0.1:1", "CF-Connecting-IP", "not-an-ip"), tp); got != "10.0.0.1" {
		t.Fatalf("garbage header: %s", got)
	}
}

func TestClientIPForwardedChainTakesFirstUntrustedFromTheRight(t *testing.T) {
	tp := trusted(t, "10.0.0.0/8")
	// The client wrote "9.9.9.9" itself; our proxy appended the address it really saw (203.0.113.9).
	r := req("10.0.0.2:1", "X-Forwarded-For", "9.9.9.9, 203.0.113.9, 10.0.0.7")
	if got := ClientIP(r, tp); got != "203.0.113.9" {
		t.Fatalf("spoofed left entry was believed: %s", got)
	}
	// Several header lines count as one chain.
	r = req("10.0.0.2:1", "X-Forwarded-For", "9.9.9.9", "X-Forwarded-For", "203.0.113.9")
	if got := ClientIP(r, tp); got != "203.0.113.9" {
		t.Fatalf("two header lines: %s", got)
	}
	// IPv4-mapped IPv6 peer.
	if got := ClientIP(req("[::ffff:10.0.0.2]:1", "X-Forwarded-For", "203.0.113.9"), tp); got != "203.0.113.9" {
		t.Fatalf("mapped peer: %s", got)
	}
	// X-Real-IP as the last resort.
	if got := ClientIP(req("10.0.0.2:1", "X-Real-IP", "203.0.113.10"), tp); got != "203.0.113.10" {
		t.Fatalf("x-real-ip: %s", got)
	}
}

func TestCheckTrustedSetting(t *testing.T) {
	got, err := CheckTrustedSetting("173.245.48.5/20\n 2400:cb00::/32;10.0.0.1  ::ffff:10.0.0.2")
	if err != nil || got != "173.245.48.0/20, 2400:cb00::/32, 10.0.0.1/32, 10.0.0.2/32" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := CheckTrustedSetting("10.0.0.1, cloudflare"); err == nil {
		t.Fatal("a name that is not an address must be rejected")
	}
	if got, err := CheckTrustedSetting("  "); err != nil || got != "" {
		t.Fatalf("empty: %q %v", got, err)
	}
}

package scan

import (
	"context"
	"net/netip"
	"slices"
	"testing"
	"time"
)

func TestSuggestionsHoldNoIranianSiteAndNoDuplicate(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range append(append([]string{}, Candidates...), IranSites...) {
		if seen[c] {
			t.Fatalf("%s twice", c)
		}
		seen[c] = true
		if h, _, err := ParseTarget(c); err != nil || h != c {
			t.Fatalf("%s: %v", c, err)
		}
	}
	for _, c := range Candidates {
		if Iranian(c) {
			t.Fatalf("%s is offered as a Reality target", c)
		}
	}
	for _, g := range []string{"www.google.com", "apps.google.com", "dl.google.com", "www.gstatic.com", "fonts.googleapis.com"} {
		if !slices.Contains(Candidates, g) {
			t.Fatalf("%s is missing", g)
		}
	}
	// a test takes 40 sites (web.maxSNIDomains): the suggested list alone must fit, with room for one of your own
	if len(Candidates) >= 40 {
		t.Fatalf("the suggested list no longer fits one test: %d", len(Candidates))
	}
}

func TestIranian(t *testing.T) {
	for h, want := range map[string]bool{
		"tapsi.ir": true, "WWW.Tapsi.IR": true, "x.y.ir": true, "digikala.com": true, "www.digikala.com": true, "aparat.com": true,
		"www.google.com": false, "ir.example.com": false, "example.com": false, "notdigikala.com": false, "": false,
	} {
		if Iranian(h) != want {
			t.Errorf("%q: %v", h, !want)
		}
	}
}

func TestAResultWarnsAboutAnIranianNameOrAddress(t *testing.T) {
	// the handshake fails here (nothing answers); the warning must be there anyway
	at := func(ip, target, sni string) []string {
		s := &Scanner{Timeout: 200 * time.Millisecond, AllowIP: local, Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(ip)}, nil
		}}
		return s.Probe(context.Background(), target, sni).Warnings
	}
	if w := at("127.0.0.1", "shop.ir:1", ""); !slices.Contains(w, IranWarning) {
		t.Fatalf("by name: %v", w)
	}
	if w := at("127.0.0.1", "example.com:1", "tapsi.ir"); !slices.Contains(w, IranWarning) {
		t.Fatalf("by SNI: %v", w)
	}
	if w := at("178.173.128.10", "example.com:1", ""); !slices.Contains(w, IranWarning) {
		t.Fatalf("by address: %v", w)
	}
	if w := at("127.0.0.1", "example.com:1", ""); slices.Contains(w, IranWarning) {
		t.Fatalf("a foreign site: %v", w)
	}
}

func TestAResultWarnsAboutANameXrayAdvisesAgainst(t *testing.T) {
	warn := func(target, sni string) []string {
		s := &Scanner{Timeout: 200 * time.Millisecond, AllowIP: local, Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}}
		return s.Probe(context.Background(), target, sni).Warnings
	}
	if w := warn("www.microsoft.com:1", ""); !slices.Contains(w, RiskyWarning) {
		t.Fatalf("by name: %v", w)
	}
	if w := warn("example.com:1", "www.apple.com"); !slices.Contains(w, RiskyWarning) {
		t.Fatalf("by SNI: %v", w)
	}
	if w := warn("example.com:1", ""); slices.Contains(w, RiskyWarning) {
		t.Fatalf("an ordinary site: %v", w)
	}
}

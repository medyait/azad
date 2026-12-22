package geo

import (
	"net/netip"
	"strconv"
	"strings"
	"testing"
)

// firstOf returns an address inside the first range of an AS number.
func firstOf(t *testing.T, asn int) netip.Addr {
	t.Helper()
	for _, ln := range strings.Split(prefixData, "\n") {
		f := strings.Fields(ln)
		if len(f) == 2 && f[0] == strconv.Itoa(asn) {
			p := netip.MustParsePrefix(f[1])
			if p.Addr().Is4() && p.Bits() <= 24 {
				return p.Addr().Next()
			}
		}
	}
	t.Fatalf("no IPv4 range for AS%d in the table", asn)
	return netip.Addr{}
}

func TestMainOperatorsAreFoundByTheirOwnRanges(t *testing.T) {
	want := map[int]string{197207: "همراه اول", 44244: "ایرانسل", 57218: "رایتل", 58224: "مخابرات", 31549: "شاتل", 43754: "آسیاتک"}
	for asn, label := range want {
		n, ok := Lookup(firstOf(t, asn))
		if !ok || n.ASN != asn || n.Operator != label || n.Name == "" {
			t.Errorf("AS%d: got %+v ok=%v, want operator %q", asn, n, ok, label)
		}
	}
}

func TestOtherAndForeignAndLocalAddresses(t *testing.T) {
	// an Iranian AS that is not one of the named ones falls into "other", with its registry name kept
	once.Do(load)
	found := false
	for _, ln := range strings.Split(prefixData, "\n") {
		f := strings.Fields(ln)
		if len(f) != 2 || !strings.Contains(f[1], ".") {
			continue
		}
		asn, _ := strconv.Atoi(f[0])
		if p := netip.MustParsePrefix(f[1]); tab.label[asn] == "" && p.Bits() <= 24 {
			n, ok := Lookup(p.Addr().Next())
			if !ok || n.ASN != asn || n.Operator != Other || n.Name == "" {
				t.Fatalf("unnamed AS%d: %+v ok=%v", asn, n, ok)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no unnamed Iranian AS found in the table")
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "2001:4860:4860::8888", "93.184.216.34"} {
		if n, ok := Lookup(netip.MustParseAddr(s)); ok {
			t.Errorf("%s must not be Iranian, got %+v", s, n)
		}
	}
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.5", "172.16.0.9", "::1", "fe80::1", "0.0.0.0"} {
		if !Local(netip.MustParseAddr(s)) {
			t.Errorf("%s should be local", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "5.208.1.1", "2001:4860::1"} {
		if Local(netip.MustParseAddr(s)) {
			t.Errorf("%s should not be local", s)
		}
	}
	// an IPv4 address that arrives in IPv6 form is the same address
	a := firstOf(t, 197207)
	if n, ok := Lookup(netip.AddrFrom16(a.As16())); !ok || n.ASN != 197207 {
		t.Errorf("v4-mapped form not recognised: %+v ok=%v", n, ok)
	}
}

func TestMostSpecificRangeWins(t *testing.T) {
	once.Do(load)
	tab.byPrefix[netip.MustParsePrefix("203.0.113.0/24")] = 197207
	tab.byPrefix[netip.MustParsePrefix("203.0.113.128/25")] = 44244
	defer delete(tab.byPrefix, netip.MustParsePrefix("203.0.113.0/24"))
	defer delete(tab.byPrefix, netip.MustParsePrefix("203.0.113.128/25"))
	if n, _ := Lookup(netip.MustParseAddr("203.0.113.200")); n.ASN != 44244 {
		t.Errorf("want the /25, got AS%d", n.ASN)
	}
	if n, _ := Lookup(netip.MustParseAddr("203.0.113.5")); n.ASN != 197207 {
		t.Errorf("want the /24, got AS%d", n.ASN)
	}
}

func TestTablesAreSane(t *testing.T) {
	p, a := Ranges()
	if p < 3000 || a < 400 {
		t.Fatalf("table looks truncated: %d ranges, %d AS numbers", p, a)
	}
	once.Do(load)
	for pr, asn := range tab.byPrefix {
		if tab.names[asn] == "" {
			t.Fatalf("%s: AS%d has no name", pr, asn)
		}
	}
	ops := Operators()
	if ops[len(ops)-1] != Other || !ValidOperator("ایرانسل") || ValidOperator("Hacker") {
		t.Fatalf("operator list: %v", ops)
	}
	seen := map[string]bool{}
	for _, o := range ops {
		if seen[o] {
			t.Fatalf("duplicate operator %q", o)
		}
		seen[o] = true
	}
}

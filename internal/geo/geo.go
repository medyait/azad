// Azad — medyait · designed by Saeed

// Package geo guesses which Iranian network an address belongs to.
//
// The tables are a snapshot of the address ranges that Iranian AS numbers announce (ir_prefixes.txt) and the
// registry names of those AS numbers (ir_names.txt). They are embedded, so no visitor address is ever sent
// to a third party. An address that is not in the snapshot is reported as "not Iranian"; that is a guess, not
// proof: a new range, a VPN exit or a proxy in front of the panel all look the same from here.
package geo

import (
	_ "embed"
	"net/netip"
	"strconv"
	"strings"
	"sync"
)

//go:embed ir_prefixes.txt
var prefixData string

//go:embed ir_names.txt
var nameData string

// Other is the label for an Iranian network that has no well-known name in the list below.
const Other = "سایر"

// main are the networks people know by name. Every other Iranian AS number is Other.
var main = []struct {
	label string
	asns  []int
}{
	{"همراه اول", []int{197207}},
	{"ایرانسل", []int{44244}},
	{"رایتل", []int{57218}},
	{"مخابرات", []int{58224, 12880, 48159}},
	{"شاتل", []int{31549}},
	{"های‌وب", []int{56402}},
	{"آسیاتک", []int{43754}},
	{"پارس‌آنلاین", []int{16322}},
	{"مبین‌نت", []int{50810}},
	{"رسپینا", []int{42337}},
	{"افرانت", []int{25184}},
}

// Net is what is known about one address.
type Net struct {
	ASN      int    // 0 when the address is not in an Iranian range
	Operator string // one of Operators(), or Other
	Name     string // registry description of the AS number, for display
}

type tables struct {
	byPrefix map[netip.Prefix]int
	names    map[int]string
	label    map[int]string
}

var (
	once sync.Once
	tab  tables
)

func load() {
	tab = tables{byPrefix: map[netip.Prefix]int{}, names: map[int]string{}, label: map[int]string{}}
	for _, m := range main {
		for _, a := range m.asns {
			tab.label[a] = m.label
		}
	}
	for _, ln := range strings.Split(prefixData, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || ln[0] == '#' {
			continue
		}
		f := strings.Fields(ln)
		if len(f) != 2 {
			continue
		}
		asn, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		p, err := netip.ParsePrefix(f[1])
		if err != nil {
			continue
		}
		tab.byPrefix[p.Masked()] = asn
	}
	for _, ln := range strings.Split(nameData, "\n") {
		if ln == "" || ln[0] == '#' {
			continue
		}
		f := strings.SplitN(ln, "\t", 3)
		if len(f) != 3 {
			continue
		}
		if asn, err := strconv.Atoi(f[0]); err == nil {
			tab.names[asn] = strings.TrimSpace(f[2])
		}
	}
}

// Operators are the names a person can pick from, followed by Other.
func Operators() []string {
	out := make([]string, 0, len(main)+1)
	for _, m := range main {
		out = append(out, m.label)
	}
	return append(out, Other)
}

// ValidOperator reports whether s is one of Operators().
func ValidOperator(s string) bool {
	for _, o := range Operators() {
		if o == s {
			return true
		}
	}
	return false
}

// Lookup finds the Iranian network of an address, using the most specific range that contains it.
func Lookup(a netip.Addr) (Net, bool) {
	once.Do(load)
	a = a.Unmap()
	if !a.IsValid() {
		return Net{}, false
	}
	for bits := a.BitLen(); bits >= 8; bits-- {
		p, err := a.Prefix(bits)
		if err != nil {
			continue
		}
		if asn, ok := tab.byPrefix[p]; ok {
			op := tab.label[asn]
			if op == "" {
				op = Other
			}
			return Net{ASN: asn, Operator: op, Name: tab.names[asn]}, true
		}
	}
	return Net{}, false
}

// Local is true for addresses that cannot belong to any visitor on the internet: loopback, private, link-local.
// Seeing one usually means the panel sits behind a proxy whose address was not listed as trusted.
func Local(a netip.Addr) bool {
	a = a.Unmap()
	return !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast()
}

// Ranges reports how many ranges and AS numbers the snapshot holds (for tests and diagnostics).
func Ranges() (prefixes, asns int) {
	once.Do(load)
	seen := map[int]bool{}
	for _, a := range tab.byPrefix {
		seen[a] = true
	}
	return len(tab.byPrefix), len(seen)
}

// Name returns the registry description of an AS number, or "".
func Name(asn int) string {
	once.Do(load)
	return tab.names[asn]
}

// Azad — MedyaIT · designed by Saeed

package xray

import "testing"

// The core writes an IPv6 customer as "[2001:db8::1]". Left like that it is no address to anything else: the
// device limit could not fold it to its /64, and one bracketed source made the core refuse the block rules.
func TestOnlineIPv6HasNoBrackets(t *testing.T) {
	got, err := parseOnline([]byte(`{"users":[{"email":"a","ips":[{"ip":"[2001:db8::1]","lastSeen":"5"},{"ip":"192.0.2.1","lastSeen":6}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got["a"][0].IP != "2001:db8::1" || got["a"][1].IP != "192.0.2.1" {
		t.Fatalf("%+v", got["a"])
	}
	for s, want := range map[string]bool{"2001:db8::/64": true, "192.0.2.1": true, "[2001:db8::1]": false, "regexp:.*": false} {
		if validSource(s) != want {
			t.Fatalf("validSource(%q) = %v", s, !want)
		}
	}
}

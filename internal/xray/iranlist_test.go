// Azad — MedyaIT · designed by Saeed

package xray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The list is only named when the geo file has it: a config naming a missing list is refused as a whole.
func TestIranListOnlyWhenThere(t *testing.T) {
	base := []byte(`{"routing":{"rules":[{"type":"field","protocol":["bittorrent"],"outboundTag":"block"}]}}`)
	for _, listed := range []bool{true, false} {
		b, err := withBlockIR(base, listed)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "geosite:category-ir") != listed || !strings.Contains(string(b), "domain:ir") {
			t.Fatalf("listed=%v: %s", listed, b)
		}
	}
}

// Whether the list is named depends on the geo file the core will really load.
func TestHasGeoList(t *testing.T) {
	field := func(n byte, p []byte) []byte { return append([]byte{n<<3 | 2, byte(len(p))}, p...) } // short values only
	dat := func(code string) []byte {
		domain := append([]byte{0x08, 0x02}, field(2, []byte("digikala.example"))...)
		return field(1, append(field(1, []byte(code)), field(2, domain)...))
	}
	dir := t.TempDir()
	m := New(nil, filepath.Join(dir, "xray"), dir)
	if m.hasGeoList(iranList) {
		t.Fatal("no geo file, no list")
	}
	for code, want := range map[string]bool{"CATEGORY-IR": true, "CATEGORY-XX": false} {
		if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), dat(code), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := m.hasGeoList(iranList); got != want {
			t.Errorf("a file with %s: listed=%v, want %v", code, got, want)
		}
	}
}

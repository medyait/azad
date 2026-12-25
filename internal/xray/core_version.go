// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/json"
	"regexp"
	"strconv"
)

// PinnedVersion is the Xray release the installer and CI download. A new release can drop a feature the panel
// writes into its config, and then no customer connects; raise this only after the whole suite has passed on it.
const PinnedVersion = "26.12.22"

var versionLine = regexp.MustCompile(`^Xray (\d{1,4})\.(\d{1,4})\.(\d{1,4})\b`)

// atLeast reports whether a version line ("Xray 26.12.22 (…)") is at least a.b.c. A line that cannot be read is not.
func atLeast(line string, a, b, c int) bool {
	m := versionLine.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	want := [3]int{a, b, c}
	for k := 0; k < 3; k++ {
		n, _ := strconv.Atoi(m[k+1])
		if n != want[k] {
			return n > want[k]
		}
	}
	return true
}

// blockOutbound is the outbound tagged "block" for the core with this version line.
//
// From 26.12.22 "blackhole" is deprecated and announced for removal; its replacement is a freedom outbound whose
// firewall refuses everything. An older core ignores "firewall" without a word and would send the traffic straight
// out, the cloud metadata address included, so an older core, or one whose version cannot be read, keeps
// "blackhole". Such a core either blocks with it or refuses to start: it never lets the traffic through.
func blockOutbound(versionLine string) map[string]any {
	if !atLeast(versionLine, 26, 12, 22) {
		return map[string]any{"protocol": "blackhole", "tag": "block"}
	}
	// delay 0 and no log: close at once and quietly, as blackhole did
	return map[string]any{"protocol": "freedom", "tag": "block", "settings": map[string]any{
		"firewall": []any{map[string]any{"action": "block", "delay": 0, "logLevel": "none"}}}}
}

// withBlockOutbound writes the block outbound that suits the core into a generated config.
func withBlockOutbound(cfg []byte, versionLine string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(cfg, &doc); err != nil {
		return nil, err
	}
	outs, _ := doc["outbounds"].([]any)
	for k, o := range outs {
		if m, ok := o.(map[string]any); ok && m["tag"] == "block" {
			outs[k] = blockOutbound(versionLine)
		}
	}
	return json.MarshalIndent(doc, "", "  ")
}

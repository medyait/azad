// Azad — MedyaIT · designed by Saeed

package web

import (
	"context"
	"encoding/json"
	"testing"

	"azad/internal/scan"
)

// "Find a good target" used to show the eight fastest only, so a site that answered well but slower (Google from
// an AWS server) was never offered. Every usable site is listed, fastest first; unusable ones are not.
func TestFindShowsEveryUsableTarget(t *testing.T) {
	e := newEnv(t)
	e.login()
	old := findTargets
	defer func() { findTargets = old }()
	findTargets = func(context.Context) []scan.Result {
		var rs []scan.Result
		for k, c := range scan.Candidates {
			rs = append(rs, scan.Result{Target: c, Host: c, Port: 443, Feasible: k != 0, LatencyMs: 1000 - k})
		}
		return rs
	}
	code, body, _ := e.do("POST", "/secret/api/reality/scan", map[string]any{"find": true})
	mustCode(t, 200, code, body)
	var v struct {
		Results []scan.Result `json:"results"`
		Scanned int           `json:"scanned"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	n := len(scan.Candidates)
	if v.Scanned != n || len(v.Results) != n-1 || v.Results[0].Host != scan.Candidates[n-1] {
		t.Fatalf("scanned %d, offered %d of %d: %s", v.Scanned, len(v.Results), n, body)
	}
}

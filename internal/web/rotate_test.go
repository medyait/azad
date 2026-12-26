// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"azad/internal/store"
)

func (e *env) xrayConfig() string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, "xray-config.json"))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b)
}

func (e *env) sudoNow() {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/sudo", map[string]string{"password": "correct-horse-1"})
	mustCode(e.t, 200, c, b)
}

// A leaked config is only dead when every row of the customer has a new id and the core runs with it.
func TestRotateUUIDReplacesEveryPlaceAndKeepsTheLink(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, a := e.makeInbound(map[string]any{"port": 20711, "protocol": "vless", "network": "tcp", "security": "none"})
	_, b := e.makeInbound(map[string]any{"port": 20712, "protocol": "vless", "network": "tcp", "security": "none"})
	cl := e.makeClient(a.ID, "leaked")
	id := strconv.FormatInt(cl.ID, 10)
	code, body, _ := e.do("POST", "/secret/api/clients/"+id+"/locations", map[string]any{"inboundIds": []int64{a.ID, b.ID}})
	mustCode(t, 200, code, body)
	other := e.makeClient(a.ID, "bystander")

	before, err := e.st.Group(cl.ID)
	if err != nil || len(before) != 2 {
		t.Fatalf("want two rows: %v %+v", err, before)
	}
	code, body, _ = e.do("POST", "/secret/api/clients/"+id+"/rotate-id", nil)
	mustCode(t, 200, code, body)
	after, _ := e.st.Group(cl.ID)
	cfg := e.xrayConfig()
	for k := range after {
		if after[k].UUID == before[k].UUID || after[k].SubID != before[k].SubID {
			t.Fatalf("row %d: the id must change and the link must not: %+v -> %+v", k, before[k], after[k])
		}
		if strings.Contains(cfg, before[k].UUID) || !strings.Contains(cfg, after[k].UUID) {
			t.Fatalf("the running config still has the old id or lacks the new one")
		}
	}
	if after[0].UUID == after[1].UUID {
		t.Fatal("two places must not share one id")
	}
	if got, _ := e.st.Client(other.ID); got.UUID != other.UUID {
		t.Fatal("another customer's id changed")
	}

	// an edit form opened before the rotation must not bring the old id back
	c, body, _ := e.do("PUT", "/secret/api/clients/"+id, cl)
	mustCode(t, 200, c, body)
	if got, _ := e.st.Client(cl.ID); got.UUID == cl.UUID {
		t.Fatal("a stale edit form restored the old id")
	}
	c, body, _ = e.do("POST", "/secret/api/clients/999999/rotate-id", nil)
	mustCode(t, 404, c, body)

	stranger := &http.Client{}
	stranger.Jar, _ = cookiejar.New(nil)
	mine := e.cl
	e.cl = stranger
	c, _, _ = e.do("POST", "/secret/api/clients/"+id+"/rotate-id", nil)
	e.cl = mine
	if c != 401 {
		t.Fatalf("without a login: %d, want 401", c)
	}
}

func TestRotateRealityKeys(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, in := e.makeInbound(map[string]any{"port": 20713, "protocol": "vless", "network": "tcp", "security": "reality", "realityDest": "www.example.com:443"})
	_, plain := e.makeInbound(map[string]any{"port": 20714, "protocol": "vless", "network": "tcp", "security": "none"})
	id := strconv.FormatInt(in.ID, 10)
	old, _ := e.st.Inbound(in.ID)

	// a session opened long ago: the password has not been typed recently
	if _, err := e.st.DB.Exec("UPDATE sessions SET sudo_until=0"); err != nil {
		t.Fatal(err)
	}
	code, body, _ := e.do("POST", "/secret/api/inbounds/"+id+"/rotate-keys", nil)
	if code != 403 || !strings.Contains(string(body), "needSudo") {
		t.Fatalf("new keys cut everyone off, so the password is asked again: %d %s", code, body)
	}
	if got, _ := e.st.Inbound(in.ID); got != old {
		t.Fatal("changed without the password")
	}
	e.sudoNow()
	code, body, _ = e.do("POST", "/secret/api/inbounds/"+id+"/rotate-keys", nil)
	mustCode(t, 200, code, body)
	got, _ := e.st.Inbound(in.ID)
	if got.RealityPriv == old.RealityPriv || got.RealityPub == old.RealityPub || got.RealitySID == old.RealitySID {
		t.Fatalf("all three must change: %+v", got)
	}
	cfg := e.xrayConfig()
	if strings.Contains(cfg, old.RealityPriv) || !strings.Contains(cfg, got.RealityPriv) || !strings.Contains(cfg, got.RealitySID) {
		t.Fatal("the running config does not use the new keys")
	}

	// the edit form still holds the leaked keys; saving it must keep the new ones
	stale := old
	stale.Remark = "renamed"
	code, body, _ = e.do("PUT", "/secret/api/inbounds/"+id, stale)
	mustCode(t, 200, code, body)
	var saved store.Inbound
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatal(err)
	}
	now, _ := e.st.Inbound(in.ID)
	if now.Remark != "renamed" || now.RealityPriv != got.RealityPriv || now.RealityPub != got.RealityPub || now.RealitySID != got.RealitySID {
		t.Fatalf("a stale form restored the old keys: %+v", now)
	}

	code, body, _ = e.do("POST", "/secret/api/inbounds/"+strconv.FormatInt(plain.ID, 10)+"/rotate-keys", nil)
	mustCode(t, 400, code, body)
	code, body, _ = e.do("POST", "/secret/api/inbounds/999999/rotate-keys", nil)
	mustCode(t, 404, code, body)
}

// What the owner saw on 2026-12-26: a switch that is on must be in the config the core runs.
func TestBlockSwitchesReachTheRunningConfig(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.makeInbound(map[string]any{"port": 20715, "protocol": "vless", "network": "tcp", "security": "none"})
	c, b, _ := e.do("POST", "/secret/api/adblock", map[string]any{"enabled": true})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"block_ir": "1"})
	if c == 403 {
		e.sudoNow()
		c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"block_ir": "1"})
	}
	mustCode(t, 200, c, b)
	cfg := e.xrayConfig()
	for _, want := range []string{"geosite:category-ads-all", "domain:ir", "geosite:category-ir", "geoip:ir"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("%s is missing from the running config", want)
		}
	}
}

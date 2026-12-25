// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"azad/internal/store"
)

func (e *env) userList() []clientRow {
	e.t.Helper()
	c, b, _ := e.do("GET", "/secret/api/clients", nil)
	mustCode(e.t, 200, c, b)
	var out []clientRow
	if err := json.Unmarshal(b, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// A list that was read before a renewal or a new link must not undo it when someone flips the switch.
func TestSwitchChangesOnlyOnAndOff(t *testing.T) {
	e := newEnv(t)
	e.login()
	code, inb := e.makeInbound(map[string]any{"port": 20611, "protocol": "vless", "network": "tcp", "security": "none", "enable": true})
	mustCode(t, 200, code, nil)
	cl := e.makeClient(inb.ID, "renewed")
	id := strconv.FormatInt(cl.ID, 10)

	// the customer renews and gets a new link after the list was read
	cur, err := e.st.Client(cl.ID)
	if err != nil {
		t.Fatal(err)
	}
	cur.TotalBytes, cur.Expiry, cur.SubID = 7<<30, time.Now().Add(720*time.Hour).Unix(), "rotated-sub-id-123"
	if err := e.st.SaveClient(cur); err != nil {
		t.Fatal(err)
	}

	c, b, _ := e.do("POST", "/secret/api/clients/"+id+"/enable", map[string]any{"enable": false})
	mustCode(t, 200, c, b)
	got, _ := e.st.Client(cl.ID)
	if got.Enable || got.TotalBytes != cur.TotalBytes || got.Expiry != cur.Expiry || got.SubID != cur.SubID {
		t.Fatalf("the switch changed more than on/off: %+v", got)
	}
	c, b, _ = e.do("POST", "/secret/api/clients/"+id+"/enable", map[string]any{})
	mustCode(t, 400, c, b)
	c, b, _ = e.do("POST", "/secret/api/clients/999999/enable", map[string]any{"enable": true})
	mustCode(t, 404, c, b)

	// an edit form that still holds the old link must not bring it back
	old := cl
	old.Note = "edited"
	c, b, _ = e.do("PUT", "/secret/api/clients/"+id, old)
	mustCode(t, 200, c, b)
	if got, _ = e.st.Client(cl.ID); got.SubID != cur.SubID || got.Note != "edited" {
		t.Fatalf("an old form brought the old link back: sub %q note %q", got.SubID, got.Note)
	}
}

// The switch of a user on two inbounds moves both rows, like the edit form does.
func TestSwitchFollowsEveryLocation(t *testing.T) {
	e := newEnv(t)
	e.login()
	a, b2 := e.inb("aa", 20621, 0), e.inb("bb", 20622, 0)
	c, b, _ := e.do("POST", "/secret/api/clients", map[string]any{"inboundId": a.ID, "inboundIds": []int64{a.ID, b2.ID}, "email": "two", "enable": true})
	mustCode(t, 200, c, b)
	var made store.Client
	_ = json.Unmarshal(b, &made)
	c, b, _ = e.do("POST", "/secret/api/clients/"+strconv.FormatInt(made.ID, 10)+"/enable", map[string]any{"enable": false})
	mustCode(t, 200, c, b)
	rows := e.rows(made.SubID)
	if len(rows) != 2 || rows[0].Enable || rows[1].Enable {
		t.Fatalf("both rows must be off: %+v", rows)
	}
}

// The list carries the subscription address for the copy button, and only for people who may manage users.
func TestListCarriesTheSubscriptionAddressOnlyForUserManagers(t *testing.T) {
	e := newEnv(t)
	e.login()
	_, inb := e.makeInbound(map[string]any{"port": 20631, "protocol": "vless", "network": "tcp", "security": "none", "enable": true})
	cl := e.makeClient(inb.ID, "copyme")
	rows := e.userList()
	if len(rows) != 1 || !strings.HasSuffix(rows[0].SubURL, "/"+cl.SubID) || !strings.HasPrefix(rows[0].SubURL, "http") {
		t.Fatalf("subscription address: %+v", rows)
	}
	c, b, _ := e.do("GET", "/secret/api/clients/"+strconv.FormatInt(cl.ID, 10)+"/links", nil)
	mustCode(t, 200, c, b)
	var links map[string]string
	_ = json.Unmarshal(b, &links)
	if links["sub"] != rows[0].SubURL {
		t.Errorf("the list and the details disagree: %q %q", rows[0].SubURL, links["sub"])
	}

	e.newStaff("viewer", []string{"view"}, 0)
	v := e.asUser("viewer", "staff-pass-1")
	c, b, _ = v.do("GET", "/secret/api/clients", nil)
	mustCode(t, 200, c, b)
	if s := string(b); strings.Contains(s, cl.SubID) || strings.Contains(s, cl.UUID) || strings.Contains(s, "subUrl") {
		t.Errorf("a view-only account can read credentials: %s", s)
	}
	if c, _, _ := v.do("POST", "/secret/api/clients/"+strconv.FormatInt(cl.ID, 10)+"/enable", map[string]any{"enable": false}); c != 403 {
		t.Errorf("a view-only account can switch users off: %d", c)
	}
	if got, _ := e.st.Client(cl.ID); !got.Enable {
		t.Error("the user was switched off")
	}
}

// The panel reads these as arrays. A test sent without a network name once arrived as null and froze the panel.
func TestSNIListsAreNeverNull(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/sni/report", map[string]any{"isp": "", "results": []map[string]any{{"domain": "www.google.com", "ok": 3, "fail": 0, "rtts": []int{50, 60, 70}}}})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("GET", "/secret/api/sni", nil)
	mustCode(t, 200, c, b)
	var st struct{ Mine, Team []map[string]any }
	if err := json.Unmarshal(b, &st); err != nil || len(st.Team) != 1 || len(st.Mine) != 1 {
		t.Fatalf("%v %s", err, b)
	}
	for _, row := range append(st.Mine, st.Team...) {
		for _, k := range []string{"testers", "networks"} {
			if _, ok := row[k].([]any); !ok {
				t.Errorf("%s must be a list, got %v", k, row[k])
			}
		}
	}
}

package web

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"sync"
	"testing"

	"azad/internal/store"
)

// asUser returns a second view of the same server with its own cookie jar, logged in as the given account.
func (e *env) asUser(user, pass string) *env {
	e.t.Helper()
	jar, _ := cookiejar.New(nil)
	o := *e
	o.cl = &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if pass != "" {
		if c, b, _ := o.do("POST", "/secret/api/login", map[string]string{"username": user, "password": pass}); c != 200 {
			e.t.Fatalf("login as %s: %d %s", user, c, b)
		}
	}
	return &o
}

func (e *env) newStaff(name string, perms []string, tg int64) store.Staff {
	e.t.Helper()
	c, b, _ := e.do("POST", "/secret/api/staff", map[string]any{"username": name, "password": "staff-pass-1", "perms": perms, "tgUserId": tg})
	mustCode(e.t, 200, c, b)
	var st store.Staff
	_ = json.Unmarshal(b, &st)
	return st
}

func code(e *env, method, path string, body any) int {
	c, _, _ := e.do(method, "/secret/api/"+path, body)
	return c
}

func TestStaffRightsMatrix(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.newStaff("ann", []string{"orders"}, 0)
	e.newStaff("vic", []string{"view"}, 0)
	e.newStaff("cal", []string{"clients"}, 0)
	e.newStaff("sam", []string{"sni"}, 0)
	ann, vic, cal, sam := e.asUser("ann", "staff-pass-1"), e.asUser("vic", "staff-pass-1"), e.asUser("cal", "staff-pass-1"), e.asUser("sam", "staff-pass-1")

	type row struct {
		method, path string
		body         any
		want         map[*env]bool // who gets through (anyone not listed must get 403)
	}
	rows := []row{
		{"GET", "status", nil, map[*env]bool{vic: true, cal: true}},
		{"GET", "live", nil, map[*env]bool{vic: true, cal: true}},
		{"GET", "online", nil, map[*env]bool{vic: true, cal: true}},
		{"GET", "inbounds", nil, map[*env]bool{vic: true, cal: true}},
		{"GET", "clients", nil, map[*env]bool{vic: true, cal: true}},
		{"GET", "clients/1/links", nil, map[*env]bool{cal: true}},
		{"POST", "clients/1/reset", nil, map[*env]bool{cal: true}},
		{"POST", "clients", map[string]any{}, map[*env]bool{cal: true}},
		{"GET", "orders", nil, map[*env]bool{ann: true}},
		{"POST", "orders/999/approve", nil, map[*env]bool{ann: true}},
		{"GET", "sni", nil, map[*env]bool{sam: true}},
		{"GET", "me", nil, map[*env]bool{ann: true, vic: true, cal: true, sam: true}},
		// owner only
		{"GET", "settings", nil, nil}, {"POST", "settings", map[string]string{"support_text": "x"}, nil},
		{"GET", "staff", nil, nil}, {"POST", "staff", map[string]any{}, nil}, {"GET", "audit", nil, nil},
		{"GET", "plans", nil, nil}, {"POST", "plans", map[string]any{"name": "x"}, nil},
		{"POST", "inbounds", map[string]any{"port": 20999}, nil}, {"GET", "inbounds/hints", nil, nil},
		{"GET", "warp", nil, nil}, {"GET", "backup", nil, nil}, {"POST", "xray/restart", nil, nil},
		{"GET", "adblock", nil, nil}, {"POST", "reality/scan", map[string]any{"find": true}, nil},
		{"POST", "sni/use", map[string]any{}, nil}, {"POST", "sni/dismiss", map[string]any{}, nil},
		{"POST", "panel/restart", nil, nil}, {"POST", "bot/test", nil, nil},
	}
	names := map[*env]string{ann: "ann(orders)", vic: "vic(view)", cal: "cal(clients)", sam: "sam(sni)"}
	for _, r := range rows {
		for who, name := range names {
			got := code(who, r.method, r.path, r.body)
			if r.want[who] {
				if got == 403 || got == 401 {
					t.Errorf("%s %s: %s was refused (%d)", r.method, r.path, name, got)
				}
			} else if got != 403 {
				t.Errorf("%s %s: %s got %d, want 403", r.method, r.path, name, got)
			}
		}
	}
	// no session at all
	anon := e.asUser("", "")
	if c := code(anon, "GET", "status", nil); c != 401 {
		t.Errorf("anonymous status = %d", c)
	}

	// the "me" answer matches the rights ("clients" includes "view")
	_, b, _ := cal.do("GET", "/secret/api/me", nil)
	var me struct {
		Name  string   `json:"name"`
		Owner bool     `json:"owner"`
		Perms []string `json:"perms"`
	}
	_ = json.Unmarshal(b, &me)
	if me.Owner || me.Name != "cal" || strings.Join(me.Perms, ",") != "clients,view" {
		t.Errorf("me for a clients member: %+v", me)
	}
	_, b, _ = e.do("GET", "/secret/api/me", nil)
	_ = json.Unmarshal(b, &me)
	if !me.Owner || len(me.Perms) != 4 {
		t.Errorf("me for the owner: %+v", me)
	}
}

func TestStaffNeverSeeSecrets(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20651, "protocol": "vless", "network": "tcp", "security": "reality",
		"realityDest": "www.microsoft.com:443", "realitySni": "www.microsoft.com"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	if inb.RealityPriv == "" {
		t.Fatal("the owner must get the private key back")
	}
	cl := &store.Client{InboundID: inb.ID, Email: "cust", UUID: "00000000-0000-4000-8000-0000000000c1", SubID: "subsecret0000001", Enable: true}
	if err := e.st.InsertClient(cl); err != nil {
		t.Fatal(err)
	}
	e.newStaff("vic", []string{"view"}, 0)
	e.newStaff("cal", []string{"clients"}, 0)
	vic, cal := e.asUser("vic", "staff-pass-1"), e.asUser("cal", "staff-pass-1")

	for name, who := range map[string]*env{"view": vic, "clients": cal} {
		_, b, _ = who.do("GET", "/secret/api/inbounds", nil)
		if strings.Contains(string(b), inb.RealityPriv) {
			t.Errorf("%s: the Reality private key was sent to staff", name)
		}
		if !strings.Contains(string(b), inb.RealityPub) {
			t.Errorf("%s: the public key is not secret and is needed by the form", name)
		}
	}
	_, b, _ = vic.do("GET", "/secret/api/clients", nil)
	if strings.Contains(string(b), cl.UUID) || strings.Contains(string(b), cl.SubID) || !strings.Contains(string(b), "cust") {
		t.Errorf("a read-only member must see usage but not credentials: %s", b)
	}
	_, b, _ = cal.do("GET", "/secret/api/clients", nil)
	if !strings.Contains(string(b), cl.UUID) {
		t.Errorf("a member who manages clients needs the credentials: %s", b)
	}
	// the owner is unaffected
	_, b, _ = e.do("GET", "/secret/api/inbounds", nil)
	if !strings.Contains(string(b), inb.RealityPriv) {
		t.Error("owner lost the private key")
	}
}

func TestStaffAccountLifecycle(t *testing.T) {
	e := newEnv(t)
	e.login()
	post := func(body map[string]any) int {
		c, _, _ := e.do("POST", "/secret/api/staff", body)
		return c
	}
	for name, body := range map[string]map[string]any{
		"short password": {"username": "bob1", "password": "short", "perms": []string{"view"}},
		"bad name":       {"username": "a b", "password": "staff-pass-1"},
		"owner's name":   {"username": "ADMIN", "password": "staff-pass-1"},
		"unknown right":  {"username": "bob2", "password": "staff-pass-1", "perms": []string{"root"}},
	} {
		if c := post(body); c != 400 {
			t.Errorf("%s accepted: %d", name, c)
		}
	}
	st := e.newStaff("Bob", []string{"view", "view", "orders"}, 0)
	if strings.Join(st.Perms, ",") != "orders,view" {
		t.Errorf("rights should be sorted and unique: %v", st.Perms)
	}
	if c := post(map[string]any{"username": "bob", "password": "staff-pass-1"}); c != 400 {
		t.Errorf("a second account with the same name (other case) was accepted: %d", c)
	}
	_, b, _ := e.do("GET", "/secret/api/staff", nil)
	if strings.Contains(string(b), "pbkdf2") || strings.Contains(strings.ToLower(string(b)), "password") {
		t.Errorf("the staff list leaks hashes: %s", b)
	}

	bob := e.asUser("BOB", "staff-pass-1") // names are not case sensitive
	if c := code(bob, "GET", "orders", nil); c != 200 {
		t.Fatalf("orders: %d", c)
	}
	id := strconv.FormatInt(st.ID, 10)

	// removing a right works on the very next request, with the same session
	if c, b, _ := e.do("PUT", "/secret/api/staff/"+id, map[string]any{"perms": []string{"view"}}); c != 200 {
		t.Fatalf("update: %d %s", c, b)
	}
	if c := code(bob, "GET", "orders", nil); c != 403 {
		t.Errorf("a removed right still works: %d", c)
	}
	// disabling ends the session for good, even after enabling again
	e.do("PUT", "/secret/api/staff/"+id, map[string]any{"enable": false})
	if c := code(bob, "GET", "status", nil); c != 401 {
		t.Errorf("disabled account still has a session: %d", c)
	}
	e.do("PUT", "/secret/api/staff/"+id, map[string]any{"enable": true})
	if c := code(bob, "GET", "status", nil); c != 401 {
		t.Errorf("an old session came back to life when the account was enabled again: %d", c)
	}
	// a disabled account cannot log in
	e.do("PUT", "/secret/api/staff/"+id, map[string]any{"enable": false})
	if c, _, _ := e.asUser("", "").do("POST", "/secret/api/login", map[string]string{"username": "bob", "password": "staff-pass-1"}); c != 401 {
		t.Errorf("a disabled account could log in: %d", c)
	}
	e.do("PUT", "/secret/api/staff/"+id, map[string]any{"enable": true})

	// the owner sets a new password: old sessions end, the old password stops working
	bob = e.asUser("bob", "staff-pass-1")
	e.do("PUT", "/secret/api/staff/"+id, map[string]any{"password": "another-pass-2"})
	if c := code(bob, "GET", "status", nil); c != 401 {
		t.Errorf("session survived a password change: %d", c)
	}
	if c, _, _ := e.asUser("", "").do("POST", "/secret/api/login", map[string]string{"username": "bob", "password": "staff-pass-1"}); c != 401 {
		t.Errorf("old password still works: %d", c)
	}
	bob = e.asUser("bob", "another-pass-2")

	// a member changes their own password: wrong old one is refused, the session stays valid after the change
	if c := code(bob, "POST", "me/password", map[string]string{"old": "nope-nope-1", "new": "third-pass-3"}); c != 403 {
		t.Errorf("wrong old password accepted: %d", c)
	}
	if c := code(bob, "POST", "me/password", map[string]string{"old": "another-pass-2", "new": "third-pass-3"}); c != 200 {
		t.Fatalf("own password change: %d", c)
	}
	if c := code(bob, "GET", "status", nil); c != 200 {
		t.Errorf("the session that changed the password should carry on: %d", c)
	}
	// the owner cannot use that route
	if c := code(e, "POST", "me/password", map[string]string{"old": "x", "new": "yyyyyyyy"}); c != 400 {
		t.Errorf("owner on the staff password route: %d", c)
	}
	// deleting
	if c := code(e, "DELETE", "staff/"+id, nil); c != 200 {
		t.Fatalf("delete: %d", c)
	}
	if c := code(bob, "GET", "status", nil); c != 401 {
		t.Errorf("a deleted account still has a session: %d", c)
	}
	// failed logins of staff accounts count towards the same limit as the owner's
	anon := e.asUser("", "")
	for i := 0; i < 5; i++ {
		anon.do("POST", "/secret/api/login", map[string]string{"username": "ghost", "password": "wrong-wrong"})
	}
	if c, _, _ := anon.do("POST", "/secret/api/login", map[string]string{"username": "ghost", "password": "wrong-wrong"}); c != 429 {
		t.Errorf("rate limit: %d", c)
	}
}

func TestStaffOrderApprovalIsAuditedAndTheOwnerIsTold(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20661, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	_ = e.st.SetSetting("default_inbound_id", strconv.FormatInt(inb.ID, 10))
	c, b, _ = e.do("POST", "/secret/api/plans", map[string]any{"name": "30GB", "totalGb": 30, "days": 30, "price": 150000, "active": true})
	mustCode(t, 200, c, b)
	var told []string
	var mu sync.Mutex
	e.svc.Notify = func(chat int64, text string) {
		mu.Lock()
		told = append(told, strconv.FormatInt(chat, 10)+": "+text)
		mu.Unlock()
	}
	e.newStaff("ann", []string{"orders"}, 0)
	ann := e.asUser("ann", "staff-pass-1")

	o := store.Order{TgUserID: 777, TgUsername: "bob", PlanID: 1, PlanName: "30GB", Amount: 150000, Status: "review"}
	_ = e.st.InsertOrder(&o)
	if c := code(ann, "POST", "orders/"+strconv.FormatInt(o.ID, 10)+"/approve", nil); c != 200 {
		t.Fatalf("approve by staff: %d", c)
	}
	if c := code(ann, "POST", "orders/"+strconv.FormatInt(o.ID, 10)+"/approve", nil); c != 409 {
		t.Errorf("second approval: %d", c)
	}
	o2 := store.Order{TgUserID: 778, PlanID: 1, PlanName: "30GB", Amount: 150000, Status: "review"}
	_ = e.st.InsertOrder(&o2)
	if c := code(ann, "POST", "orders/"+strconv.FormatInt(o2.ID, 10)+"/reject", nil); c != 200 {
		t.Fatalf("reject: %d", c)
	}
	_, b, _ = e.do("GET", "/secret/api/audit?actor=staff:ann", nil)
	var log []store.AuditEntry
	_ = json.Unmarshal(b, &log)
	var approve, reject int
	for _, a := range log {
		switch a.Action {
		case "order.approve":
			approve++
			if !strings.Contains(a.Detail, "#"+strconv.FormatInt(o.ID, 10)) || !strings.Contains(a.Detail, "150000") {
				t.Errorf("audit detail: %q", a.Detail)
			}
		case "order.reject":
			reject++
		}
	}
	if approve != 1 || reject != 1 {
		t.Errorf("want exactly one approve and one reject in the log (the 409 must not count), got %d/%d: %+v", approve, reject, log)
	}
	mu.Lock()
	n := 0
	for _, m := range told {
		if strings.HasPrefix(m, "900: ") && strings.Contains(m, "ann") && strings.Contains(m, "order.") {
			n++
		}
	}
	mu.Unlock()
	if n != 2 {
		t.Errorf("the owner (id 900) should hear about both decisions, got %d: %q", n, told)
	}
	// the owner's own approval is logged but does not message the owner
	o3 := store.Order{TgUserID: 779, PlanID: 1, PlanName: "30GB", Amount: 1, Status: "review"}
	_ = e.st.InsertOrder(&o3)
	before := len(told)
	e.do("POST", "/secret/api/orders/"+strconv.FormatInt(o3.ID, 10)+"/approve", nil)
	mu.Lock()
	for _, m := range told[before:] {
		if strings.HasPrefix(m, "900: ") {
			t.Errorf("the owner was messaged about their own action: %q", m)
		}
	}
	mu.Unlock()
}

func TestStaffChangesLandInTheAuditLog(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20671, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	cl := &store.Client{InboundID: inb.ID, Email: "cust", UUID: "00000000-0000-4000-8000-0000000000d1", SubID: "subaudit00000001", Enable: true}
	_ = e.st.InsertClient(cl)
	e.newStaff("cal", []string{"clients"}, 0)
	cal := e.asUser("cal", "staff-pass-1")
	id := strconv.FormatInt(cl.ID, 10)
	cal.do("GET", "/secret/api/clients", nil) // reads are not logged
	if c := code(cal, "POST", "clients/"+id+"/reset", nil); c != 200 {
		t.Fatalf("reset: %d", c)
	}
	code(cal, "POST", "clients/99999/reset", nil) // a failed attempt is not a change
	e.do("POST", "/secret/api/clients/"+id+"/reset", nil)
	_, b, _ = e.do("GET", "/secret/api/audit", nil)
	var log []store.AuditEntry
	_ = json.Unmarshal(b, &log)
	var mine, owner, login int
	for _, a := range log {
		switch {
		case a.Actor == "staff:cal" && a.Action == "POST /api/clients/"+id+"/reset":
			mine++
		case a.Actor == "staff:cal" && a.Action == "login":
			login++
		case a.Actor == "owner" && strings.Contains(a.Action, "reset"):
			owner++
		}
	}
	if mine != 1 || login != 1 || owner != 0 {
		t.Errorf("audit log: staff reset=%d login=%d owner reset=%d: %+v", mine, login, owner, log)
	}
}

func TestNotifyStaffSwitchSilencesTheOwnerButNotTheLog(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/inbounds", map[string]any{"port": 20691, "protocol": "vless", "network": "tcp", "security": "none"})
	mustCode(t, 200, c, b)
	var inb store.Inbound
	_ = json.Unmarshal(b, &inb)
	_ = e.st.SetSetting("default_inbound_id", strconv.FormatInt(inb.ID, 10))
	c, b, _ = e.do("POST", "/secret/api/plans", map[string]any{"name": "30GB", "totalGb": 30, "days": 30, "price": 1, "active": true})
	mustCode(t, 200, c, b)
	var toOwner int
	var mu sync.Mutex
	e.svc.Notify = func(chat int64, text string) {
		if chat == 900 {
			mu.Lock()
			toOwner++
			mu.Unlock()
		}
	}
	if c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"notify_staff": "0"}); c != 200 {
		t.Fatalf("settings: %d %s", c, b)
	}
	if v := e.st.Setting("notify_staff"); v != "0" {
		t.Fatalf("stored %q", v)
	}
	e.newStaff("ann", []string{"orders"}, 0)
	ann := e.asUser("ann", "staff-pass-1")
	o := store.Order{TgUserID: 777, PlanID: 1, PlanName: "30GB", Amount: 1, Status: "review"}
	_ = e.st.InsertOrder(&o)
	if c := code(ann, "POST", "orders/"+strconv.FormatInt(o.ID, 10)+"/approve", nil); c != 200 {
		t.Fatalf("approve: %d", c)
	}
	mu.Lock()
	defer mu.Unlock()
	if toOwner != 0 {
		t.Errorf("the owner was messaged %d times with the switch off", toOwner)
	}
	found := false
	l, _ := e.st.AuditList(10, "staff:ann")
	for _, a := range l {
		found = found || a.Action == "order.approve"
	}
	if !found {
		t.Errorf("the log must still have the approval: %+v", l)
	}
	// anything but "0" turns it back on
	e.do("POST", "/secret/api/settings", map[string]string{"notify_staff": "1"})
	if e.st.Setting("notify_staff") != "1" {
		t.Error("switch back on")
	}
}

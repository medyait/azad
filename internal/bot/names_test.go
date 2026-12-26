// Azad — MedyaIT · designed by Saeed

package bot

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

var errAway = errors.New("telegram is away")

// buyAs is a purchase by a Telegram user with (or without) a username, approved by the owner.
func (r *rig) buyAs(who int64, username string) {
	r.t.Helper()
	as := func(u map[string]any) map[string]any {
		for _, k := range []string{"message", "callback_query"} {
			if m, ok := u[k].(map[string]any); ok {
				from := map[string]any{"id": who}
				if username != "" {
					from["username"] = username
				}
				m["from"] = from
			}
		}
		return u
	}
	r.tg.push(as(cbq(who, "plan:1")))
	r.tg.push(as(msg(who, map[string]any{"photo": []any{map[string]any{"file_id": "x"}}})))
	r.sync()
	o, err := r.st.OrdersFor(who, 1)
	if err != nil || len(o) != 1 || o[0].Status != "review" {
		r.t.Fatalf("no order in review for %d: %+v %v", who, o, err)
	}
	r.tap(999, "ap:"+strconv.FormatInt(o[0].ID, 10), 1)
}

// A buyer's account is named after their Telegram username and the shop. What the customer carries around says
// neither: not the username, and never the number Telegram gave them.
func TestBuyerNameInThePanelOnly(t *testing.T) {
	r := newRig(t, 27641)
	r.svc.BotName = func() (string, error) { return "ZagrosNet_bot", nil }
	r.buyAs(555000111, "reza")
	r.buyAs(555000111, "reza")
	r.buyAs(555000222, "") // no username
	_ = r.st.SetSetting("tg_name_suffix", "Shop")
	r.buyAs(555000333, "Sara_90")
	_ = r.st.SetSetting("tg_name_on", "0")
	r.buyAs(555000444, "ali_t")

	var names []string
	for _, tg := range []int64{555000111, 555000222, 555000333, 555000444} {
		cs, _ := r.st.Clients("tg_user_id=?", tg)
		for _, c := range cs {
			names = append(names, c.Email)
			if strings.Contains(c.Email, strconv.FormatInt(tg, 10)) {
				t.Errorf("the account name %q holds the customer's Telegram number", c.Email)
			}
			links, err := r.svc.DirectLinks(c.SubID)
			if err != nil || len(links) != 1 {
				t.Fatalf("links of %s: %v %v", c.Email, links, err)
			}
			u, _ := url.Parse(links[0])
			if low := strings.ToLower(u.Fragment); strings.Contains(low, "reza") || strings.Contains(low, "sara") || strings.Contains(low, "5550") || strings.Contains(low, "user-") {
				t.Errorf("the config name %q says who %s is", u.Fragment, c.Email)
			}
		}
	}
	if len(names) != 5 || names[0] != "reza+ZagrosNet_bot" || names[1] != "reza+ZagrosNet_bot-2" || names[3] != "Sara_90+Shop" {
		t.Errorf("names: %v", names)
	}
	for _, i := range []int{2, 4} {
		if i < len(names) && !strings.HasPrefix(names[i], "user-") {
			t.Errorf("without a username, or with the option off, the name is random: %q", names[i])
		}
	}
	// only the owner's own choice puts it into configs
	_ = r.st.SetSetting("sub_show_id", "1")
	cs, _ := r.st.Clients("tg_user_id=?", int64(555000111))
	links, _ := r.svc.DirectLinks(cs[0].SubID)
	if u, _ := url.Parse(links[0]); u.Fragment != "in-reza+ZagrosNet_bot" {
		t.Errorf("with the switch on: %q", u.Fragment)
	}
}

// Approving must not depend on Telegram answering.
func TestBuyerNameWhenTelegramIsAway(t *testing.T) {
	r := newRig(t, 27642)
	r.svc.BotName = func() (string, error) { return "", errAway }
	r.buyAs(556000111, "reza")
	_ = r.st.SetSetting("bot_name", "ZagrosNet_bot") // what it answered some other day
	r.buyAs(556000222, "mina")
	for tg, want := range map[int64]string{556000111: "reza+bot", 556000222: "mina+ZagrosNet_bot"} {
		if cs, _ := r.st.Clients("tg_user_id=?", tg); len(cs) != 1 || cs[0].Email != want {
			t.Errorf("%d: %+v, want %s", tg, cs, want)
		}
	}
}

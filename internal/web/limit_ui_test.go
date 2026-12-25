// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/json"
	"strings"
	"testing"
)

// The Hiddify guides are the owner's words to every customer, download addresses included: they are kept like
// the other guides and changing one needs a fresh confirmation. The default inbound is an id or nothing.
func TestHiddifyGuidesAndDefaultInbound(t *testing.T) {
	e := newEnv(t)
	e.login()
	// signing in counts as a confirmation for a while; let that run out
	if _, err := e.st.DB.Exec("UPDATE sessions SET sudo_until=0"); err != nil {
		t.Fatal(err)
	}
	c, b, _ := e.do("POST", "/secret/api/settings", map[string]string{"tut_hiddify_ios": "mine"})
	if c == 200 || e.st.Setting("tut_hiddify_ios") != "" {
		t.Fatalf("a guide was changed without confirming the password: %d %s", c, b)
	}
	c, b, _ = e.do("POST", "/secret/api/sudo", map[string]string{"password": "correct-horse-1"})
	mustCode(t, 200, c, b)
	for k, v := range map[string]string{"tut_hiddify_android": strings.Repeat("ا", 3501), "default_inbound_id": "first"} {
		c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{k: v, "support_text": "half saved"})
		mustCode(t, 400, c, b)
	}
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"default_inbound_id": "-3"})
	mustCode(t, 400, c, b)
	c, b, _ = e.do("POST", "/secret/api/settings", map[string]string{"tut_hiddify_ios": "mine", "default_inbound_id": ""})
	mustCode(t, 200, c, b)
	var set map[string]string
	c, b, _ = e.do("GET", "/secret/api/settings", nil)
	mustCode(t, 200, c, b)
	_ = json.Unmarshal(b, &set)
	if set["tut_hiddify_ios"] != "mine" || !strings.Contains(set["tut_hiddify_windows_default"], "Hiddify") || set["support_text"] != "" {
		t.Fatalf("%v", set)
	}
	if text, ok := e.svc.TutorialText("hiddify_ios"); !ok || text != "mine" {
		t.Fatalf("customers get %q", text)
	}
}

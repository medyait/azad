package web

import (
	"encoding/json"
	"testing"
)

func TestSellerAPI(t *testing.T) {
	e := newEnv(t)
	e.login()
	c, b, _ := e.do("POST", "/secret/api/sudo", map[string]string{"password": "correct-horse-1"})
	mustCode(t, 200, c, b)

	for _, bad := range []map[string]any{{"name": ""}, {"name": "a", "percent": 101}, {"name": "a", "percent": -1},
		{"name": "a", "tgUserId": 900}, {"name": "a", "tgUserId": -5}} {
		c, b, _ = e.do("POST", "/secret/api/sellers", bad)
		mustCode(t, 400, c, b)
	}
	c, b, _ = e.do("POST", "/secret/api/sellers", map[string]any{"name": "Ali", "percent": 10, "tgUserId": 700})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("POST", "/secret/api/sellers", map[string]any{"name": "Twin", "tgUserId": 700})
	mustCode(t, 400, c, b)

	// a gift, then a deduction that cannot go below zero
	for _, x := range []struct {
		gb, want int
	}{{20, 200}, {-5, 200}, {-100, 400}, {0, 400}, {200000, 400}} {
		c, b, _ = e.do("POST", "/secret/api/sellers/1/wallet", map[string]any{"gb": x.gb, "note": "n"})
		mustCode(t, x.want, c, b)
	}
	c, b, _ = e.do("POST", "/secret/api/sellers/9/wallet", map[string]any{"gb": 1})
	mustCode(t, 404, c, b)
	c, b, _ = e.do("POST", "/secret/api/sellers/1/customers", map[string]any{"tgUserId": 4242})
	mustCode(t, 200, c, b)
	c, b, _ = e.do("POST", "/secret/api/seller-alert", map[string]any{"gb": 500})
	mustCode(t, 200, c, b)

	c, b, _ = e.do("GET", "/secret/api/sellers", nil)
	mustCode(t, 200, c, b)
	var list struct {
		Sellers []struct {
			Name      string
			Code      string
			Balance   int64
			Adjusted  int64
			Customers int
		}
		AlertGb int `json:"alertGb"`
	}
	if err := json.Unmarshal(b, &list); err != nil || len(list.Sellers) != 1 {
		t.Fatalf("%v %s", err, b)
	}
	if v := list.Sellers[0]; v.Balance != 15<<30 || v.Customers != 1 || len(v.Code) != 10 || list.AlertGb != 500 {
		t.Fatalf("%+v", v)
	}
	c, b, _ = e.do("GET", "/secret/api/sellers/1", nil)
	mustCode(t, 200, c, b)
	var d struct {
		Ledger    []struct{ Kind, Note string }
		Customers []struct{ TgUserID int64 }
	}
	_ = json.Unmarshal(b, &d)
	if len(d.Ledger) != 2 || len(d.Customers) != 1 {
		t.Fatalf("%s", b)
	}
	c, b, _ = e.do("DELETE", "/secret/api/sellers/1/customers/4242", nil)
	mustCode(t, 200, c, b)
	if cs, _ := e.st.SellerCustomers(1); len(cs) != 0 {
		t.Fatal("still bound")
	}
}

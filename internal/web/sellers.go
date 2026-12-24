package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"azad/internal/service"
	"azad/internal/store"
)

// Sellers and their wallets are the manager's alone; changing who earns what, or adding free traffic, needs the
// password again (see sudo).

type sellerView struct {
	store.Seller
	store.SellerTotals
	Link string `json:"link"`
}

type sellerIn struct {
	Name     *string `json:"name"`
	TgUserID *int64  `json:"tgUserId"`
	Percent  *int    `json:"percent"`
	Enable   *bool   `json:"enable"`
}

func (s *Server) sellerView(v store.Seller, bot string) (sellerView, error) {
	t, err := s.St.Totals(v.ID, service.MonthStart(time.Now()))
	out := sellerView{Seller: v, SellerTotals: t}
	if bot != "" {
		out.Link = "https://t.me/" + bot + "?start=s_" + v.Code
	}
	return out, err
}

func (s *Server) botUsername() string {
	if s.St.Setting("bot_token") == "" || s.Svc.BotName == nil {
		return ""
	}
	name, err := s.Svc.BotName()
	if err != nil {
		return ""
	}
	return name
}

func (s *Server) listSellers(w http.ResponseWriter, r *http.Request) {
	all, err := s.St.Sellers()
	if err != nil {
		fail(w, 500, err)
		return
	}
	bot := s.botUsername()
	out := []sellerView{}
	for _, v := range all {
		x, err := s.sellerView(v, bot)
		if err != nil {
			fail(w, 500, err)
			return
		}
		out = append(out, x)
	}
	writeJSON(w, 200, map[string]any{"sellers": out, "alertGb": s.St.SettingInt("seller_alert_gb", 0),
		"receiptChannel": s.St.Setting("receipt_chat_id") != ""})
}

func (s *Server) saveSeller(w http.ResponseWriter, r *http.Request) {
	var in sellerIn
	if !readJSON(w, r, &in) {
		return
	}
	v := store.Seller{Enable: true}
	if r.Method == http.MethodPut {
		var err error
		if v, err = s.St.Seller(pathID(r)); err != nil {
			fail(w, 404, service.ErrNoSeller)
			return
		}
	}
	if in.Name != nil {
		v.Name = service.CleanLabel(*in.Name, 41)
	}
	if in.TgUserID != nil {
		v.TgUserID = *in.TgUserID
	}
	if in.Percent != nil {
		v.Percent = *in.Percent
	}
	if in.Enable != nil {
		v.Enable = *in.Enable
	}
	if err := s.Svc.CheckSeller(v); err != nil {
		fail(w, 400, err)
		return
	}
	var err error
	action := "seller.update"
	if v.ID == 0 {
		action, v.Code = "seller.create", service.NewSellerCode()
		err = s.St.InsertSeller(&v)
	} else {
		err = s.St.SaveSeller(v)
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), action, v.Name+" "+strconv.Itoa(v.Percent)+"% tg "+strconv.FormatInt(v.TgUserID, 10)+" on="+strconv.FormatBool(v.Enable))
	writeJSON(w, 200, v)
}

func (s *Server) sellerDetail(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Seller(pathID(r))
	if err != nil {
		fail(w, 404, service.ErrNoSeller)
		return
	}
	ledger, err := s.St.Ledger(v.ID, 200)
	if err != nil {
		fail(w, 500, err)
		return
	}
	customers, err := s.St.SellerCustomers(v.ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	cs, err := s.St.SellerClients(v.ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	services := []map[string]any{}
	for _, c := range cs {
		services = append(services, map[string]any{"id": c.ID, "email": c.Email, "note": c.Note, "used": c.Used(),
			"totalBytes": c.TotalBytes, "expiry": c.Expiry, "enable": c.Enable})
	}
	writeJSON(w, 200, map[string]any{"ledger": ledger, "customers": customers, "services": services})
}

func (s *Server) sellerWallet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GB   int    `json:"gb"`
		Note string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch err := s.Svc.AdjustWallet(pathID(r), in.GB, in.Note, actorOf(r)); {
	case errors.Is(err, service.ErrNoSeller):
		fail(w, 404, err)
	case errors.Is(err, service.ErrBadVolume), errors.Is(err, store.ErrNotEnough):
		fail(w, 400, err)
	case err != nil:
		fail(w, 500, err)
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}

// sellerCustomer moves a Telegram user to a seller (someone who came without the link), or takes them away again.
// Orders already made keep the seller they were made with.
func (s *Server) sellerCustomer(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Seller(pathID(r))
	if err != nil {
		fail(w, 404, service.ErrNoSeller)
		return
	}
	var tg int64
	if r.Method == http.MethodDelete {
		tg, _ = strconv.ParseInt(r.PathValue("tg"), 10, 64)
	} else {
		var in struct {
			TgUserID int64 `json:"tgUserId"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		tg = in.TgUserID
	}
	if tg <= 0 {
		fail(w, 400, errors.New("invalid Telegram id"))
		return
	}
	action := "seller.customer.add"
	if r.Method == http.MethodDelete {
		action, err = "seller.customer.remove", s.St.UnbindCustomer(v.ID, tg)
	} else {
		_, err = s.St.BindCustomer(v.ID, tg, "", true)
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), action, v.Name+" "+strconv.FormatInt(tg, 10))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) sellerAlert(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GB int `json:"gb"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.GB < 0 || in.GB > service.MaxWalletGB {
		fail(w, 400, service.ErrBadVolume)
		return
	}
	if err := s.St.SetSetting("seller_alert_gb", strconv.Itoa(in.GB)); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) dropReceiptChannel(w http.ResponseWriter, r *http.Request) {
	if err := s.St.SetSetting("receipt_chat_id", ""); err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), "settings.receipt_chat_id", "off")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

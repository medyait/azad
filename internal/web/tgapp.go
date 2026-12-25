// Azad — MedyaIT · designed by Saeed

package web

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"azad/internal/brand"
	"azad/internal/service"
	"azad/internal/tgapp"
	"azad/internal/xray"
)

// The Telegram mini app. It is served from the public (subscription) listener under a random path,
// because Telegram's servers and every customer must reach it, while the admin panel stays on its own
// secret path. Nothing here uses cookies: each request carries the signed launch data Telegram gave the
// page, and the server verifies it again. Admins are the Telegram ids in bot_admin_ids.

//go:embed tgui
var tgFS embed.FS

const (
	tgHeader     = "X-Tg-Init"
	tgUserMaxAge = 24 * time.Hour
	// admin actions need fresher launch data, so a leaked string stops working sooner
	tgAdminMaxAge = 2 * time.Hour
	// Telegram shows mini apps inside an iframe on its web clients
	tgCSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data: blob:; connect-src 'self'; " +
		"frame-ancestors https://web.telegram.org https://*.telegram.org"
)

type tgKey struct{}

func (s *Server) tgBase() string { return normBase(s.St.Setting("tg_app_path")) }

func (s *Server) isTgAdmin(id int64) bool {
	for _, a := range s.Svc.AdminIDs() {
		if a == id {
			return true
		}
	}
	return false
}

func tgUserOf(r *http.Request) tgapp.User {
	u, _ := r.Context().Value(tgKey{}).(tgapp.User)
	return u
}

// tgGuard verifies the launch data. admin=true also requires the user to be a bot admin.
func (s *Server) tgGuard(admin bool, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.St.Setting("tg_app_enabled") == "0" {
			fail(w, 404, errors.New("not found"))
			return
		}
		age := tgUserMaxAge
		if admin {
			age = tgAdminMaxAge
		}
		if admin && s.St.Setting("tg_app_admin") == "0" {
			fail(w, 403, errors.New("the admin section of the mini app is switched off"))
			return
		}
		token := strings.TrimSpace(s.St.Setting("bot_token"))
		u, err := tgapp.Verify(r.Header.Get(tgHeader), token, age, time.Now())
		if err == nil && admin {
			// The usual check is made with the bot token, so whoever holds the token can sign as anyone. An admin
			// also needs the signature only Telegram can make.
			err = tgapp.VerifyTelegram(r.Header.Get(tgHeader), token)
		}
		if err != nil {
			fail(w, 401, err)
			return
		}
		if admin {
			s.Svc.BindAdmin(u.ID, u.Username) // a @username in the admin list becomes the numeric id on first contact
		}
		if admin && !s.isTgAdmin(u.ID) {
			fail(w, 403, errors.New("admins only"))
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), tgKey{}, u)))
	}
}

// tgHandler returns the mini app routes (relative to the app's base path), or nil when no path is set.
func (s *Server) tgHandler() http.Handler {
	if s.tgBase() == "" {
		return nil
	}
	mux := http.NewServeMux()
	page := func(h http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.St.Setting("tg_app_enabled") == "0" {
				http.NotFound(w, r)
				return
			}
			w.Header().Del("X-Frame-Options")
			w.Header().Set("Content-Security-Policy", tgCSP)
			h.ServeHTTP(w, r)
		}
	}
	ui, _ := fs.Sub(tgFS, "tgui")
	mux.HandleFunc("GET /{$}", page(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := fs.ReadFile(ui, "index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})))
	mux.Handle("GET /static/", page(http.StripPrefix("/static/", http.FileServer(http.FS(ui)))))
	if vend, err := fs.Sub(uiFS, "ui/vendor"); err == nil {
		mux.Handle("GET /vendor/", page(http.StripPrefix("/vendor/", http.FileServer(http.FS(vend)))))
	}

	user := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.tgGuard(false, h)) }
	admin := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.tgGuard(true, h)) }
	user("GET /api/me", s.tgMe)
	user("GET /api/plans", s.tgPlans)
	user("GET /api/my", s.tgMy)
	user("GET /api/my/{id}/qr", s.tgMyQR)
	user("GET /api/my/orders", s.tgMyOrders)
	user("POST /api/order", s.tgOrder)
	// Admin: the same handlers the panel uses, so both always behave alike. Settings, inbound
	// editing, WARP, backups and restarts are deliberately not reachable from here.
	admin("GET /api/admin/status", s.status)
	admin("GET /api/admin/online", s.onlineList)
	admin("GET /api/admin/inbounds", s.listInbounds)
	admin("GET /api/admin/plans", s.listPlans)
	admin("GET /api/admin/clients", s.listClients)
	admin("POST /api/admin/clients", s.createClient)
	admin("PUT /api/admin/clients/{id}", s.updateClient)
	admin("POST /api/admin/clients/{id}/reset", s.resetClient)
	admin("GET /api/admin/sub/{id}", s.tgAdminSub)
	admin("GET /api/admin/orders", s.listOrders)
	admin("POST /api/admin/orders/{id}/approve", s.approveOrder)
	admin("POST /api/admin/orders/{id}/reject", s.rejectOrder)
	return mux
}

func (s *Server) tgMe(w http.ResponseWriter, r *http.Request) {
	u := tgUserOf(r)
	writeJSON(w, 200, map[string]any{
		"id": u.ID, "username": u.Username, "admin": s.isTgAdmin(u.ID) && s.St.Setting("tg_app_admin") != "0", "brand": brand.Name,
		"support": s.St.Setting("support_text"), "defaultLang": "fa",
	})
}

func (s *Server) tgPlans(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Plans(true)
	if id, _ := strconv.ParseInt(r.URL.Query().Get("renew"), 10, 64); id > 0 && err == nil {
		c, cerr := s.St.Client(id)
		if cerr != nil || c.TgUserID != tgUserOf(r).ID {
			fail(w, 404, errors.New("service not found"))
			return
		}
		v = s.Svc.PlansFor(v, c)
	} else if err == nil {
		v = s.Svc.ForSale(v)
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

type tgService struct {
	ID         int64  `json:"id"`
	Active     bool   `json:"active"`
	TotalBytes int64  `json:"totalBytes"`
	Used       int64  `json:"used"`
	Expiry     int64  `json:"expiry"`
	IPLimit    int    `json:"ipLimit"`
	SubURL     string `json:"subUrl"`
	Trial      bool   `json:"trial"`
}

func (s *Server) tgMy(w http.ResponseWriter, r *http.Request) {
	cs, err := s.St.Clients("tg_user_id=?", tgUserOf(r).ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	now := time.Now().Unix()
	out := make([]tgService, 0, len(cs))
	for _, c := range cs {
		if c.Shared && !c.Lead {
			continue // one service per customer: the other locations are in the same subscription
		}
		out = append(out, tgService{ID: c.ID, Active: xray.Eligible(c, now) && c.InboundID != 0, TotalBytes: c.TotalBytes, Used: c.Used(),
			Expiry: c.Expiry, IPLimit: c.IPLimit, SubURL: s.Svc.SubURL(c.SubID), Trial: c.Trial})
	}
	writeJSON(w, 200, out)
}

func (s *Server) tgMyQR(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil || c.TgUserID != tgUserOf(r).ID { // users only see their own services
		fail(w, 404, errors.New("service not found"))
		return
	}
	png, err := s.Svc.SubQR(c.SubID)
	if err != nil {
		fail(w, 503, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

func (s *Server) tgMyOrders(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.OrdersFor(tgUserOf(r).ID, 10)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) tgOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PlanID   int64 `json:"planId"`
		ClientID int64 `json:"clientId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u := tgUserOf(r)
	o, p, err := s.Svc.CreateOrder(u.ID, u.Username, in.PlanID, in.ClientID)
	if err != nil {
		code := 400
		if errors.Is(err, service.ErrTooManyOrders) {
			fail(w, 429, err)
			return
		}
		if errors.Is(err, service.ErrPlanTooSmall) || errors.Is(err, service.ErrTrialRenew) {
			fail(w, 400, err)
			return
		}
		if !strings.Contains(err.Error(), "no longer") && !strings.Contains(err.Error(), "not found") {
			code = 500
		}
		fail(w, code, err)
		return
	}
	pay := strings.TrimSpace(s.St.Setting("bot_card_info"))
	writeJSON(w, 200, map[string]any{"order": o, "plan": p, "pay": pay})
}

// tgAdminSub returns the subscription link of any client, for the admin who just created or is helping them.
func (s *Server) tgAdminSub(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	writeJSON(w, 200, map[string]string{"url": s.Svc.SubURL(c.SubID)})
}

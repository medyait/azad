// Azad — MedyaIT · designed by Saeed

// Package web: admin panel (JSON API + embedded single-page UI) and the public /sub/{id} endpoint.
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"azad/internal/auth"
	"azad/internal/brand"
	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/node"
	"azad/internal/qr"
	"azad/internal/scan"
	"azad/internal/service"
	"azad/internal/store"
	warpconfig "azad/internal/warp"
	"azad/internal/xray"
)

//go:embed index.html
var indexHTML []byte

//go:embed ui
var uiFS embed.FS

const cookieName = "az_session"

type Server struct {
	St      *store.Store
	Svc     *service.Service
	X       *xray.Manager
	Live    *live.Tracker
	Limits  *limit.Limiter // may be nil (tests)
	Version string
	// Exit is called to restart the whole panel (systemd brings it back). May be nil.
	Exit func()

	warpMake  sync.Mutex // one wgcf run at a time
	nodesOnce sync.Once
	nodes     *node.Server
	xrayMu    sync.Mutex
	xrayNum   string // this server's Xray version, the one nodes are offered
	xrayAt    time.Time

	lim    limiter
	subLim limiter // subscription downloads per address

	OnLogin func(ok, codeWrong bool, who, ip string) // told about every login and failed try (set by main; may be nil)
	Report  func() int                               // sends the periodic report now, returns to how many (set by main; may be nil)
	lim2fa  limiter                                  // wrong two-factor codes from anyone: a 6-digit code must not be guessable by spreading tries over many addresses
	trust   trustCache
	allow   trustCache // the panel_allow list, parsed once per change
	pub     hitWindow  // limits on the public test-link pages
	exp     exposure   // who has touched the panel port
	nodeIPs nodeAddrCache
	totpMu  sync.Mutex            // one two-factor check at a time, so a code cannot be used twice by two requests
	held    atomic.Pointer[[]int] // ports Run listens on
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	msg := err.Error()
	if code >= 500 {
		cause := err
		var ce store.ClientError
		if errors.As(err, &ce) { // the page gets the customer's name, the journal does not
			cause = ce.Err
		}
		log.Printf("api error: %v", cause)
	}
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, 400, errors.New("invalid JSON body"))
		return false
	}
	return true
}

func pathID(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func normBase(b string) string {
	b = strings.Trim(strings.TrimSpace(b), "/")
	if b == "" {
		return ""
	}
	return "/" + b
}

// ---------- auth middleware ----------

// csrfOK: state-changing requests must carry a custom header (cannot be sent cross-site without CORS).
func csrfOK(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Header.Get("X-Requested-With") == "azad"
}

// guard is for routes only the owner may use.
func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return s.guardFor(func(p principal) bool { return p.Owner }, h)
}

// guardPerm is for routes a staff member may use with the given right (the owner always may).
func (s *Server) guardPerm(perm string, h http.HandlerFunc) http.HandlerFunc {
	return s.guardFor(func(p principal) bool { return p.Can(perm) }, h)
}

func secure(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// ---------- routing & run ----------

func (s *Server) panelMux() http.Handler {
	mux := http.NewServeMux()
	// Every URL in the pages below is relative on purpose: the panel lives under a random base path.
	// connect-src https: is for the SNI test, which opens other sites from the tester's browser; scripts still come only from this origin.
	const uiCSP = "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data: blob:; connect-src 'self' https:; frame-ancestors 'none'"
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", uiCSP)
		_, _ = w.Write(indexHTML)
	})
	if sub, err := fs.Sub(uiFS, "ui"); err == nil {
		ui := http.StripPrefix("/ui/", http.FileServer(http.FS(sub)))
		mux.HandleFunc("GET /ui/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", uiCSP)
			ui.ServeHTTP(w, r)
		})
	}
	mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(brand.LogoSVG)
	})
	mux.HandleFunc("POST /api/login", s.login)
	g := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.guard(h)) } // owner only
	gp := func(perm, p string, h http.HandlerFunc) { mux.HandleFunc(p, s.guardPerm(perm, h)) }
	ga := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.guardFor(nil, h)) } // any account
	gs := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.sudo(h)) }          // owner, password confirmed recently
	ga("POST /api/logout", s.logout)
	g("POST /api/sudo", s.postSudo)
	g("POST /api/sessions/end-others", s.endOtherSessions)
	ga("GET /api/me", s.me)
	ga("POST /api/me/password", s.myPassword)
	gp(service.PermView, "GET /api/status", s.status)
	gp(service.PermView, "GET /api/live", s.liveSnap)
	gp(service.PermView, "GET /api/online", s.onlineList)
	gp(service.PermView, "GET /api/inbounds", s.listInbounds)
	gp(service.PermView, "GET /api/clients", s.listClients)
	g("GET /api/inbounds/hints", s.inboundHints)
	g("POST /api/reality/scan", s.realityScan)
	g("GET /api/adblock", s.getAdblock)
	g("POST /api/adblock", s.postAdblock)
	g("POST /api/adblock/update", s.updateAdblock)
	g("POST /api/adblock/reset", s.resetAdblock)
	g("POST /api/inbounds", s.saveInbound)
	g("PUT /api/inbounds/{id}", s.saveInbound)
	g("DELETE /api/inbounds/{id}", s.deleteInbound)
	g("GET /api/inbounds/{id}/impact", s.inboundImpact)
	gp(service.PermClients, "POST /api/inbounds/{id}/users", s.editInboundUsers)
	gp(service.PermView, "GET /api/nodes/brief", s.nodeBrief)
	g("GET /api/nodes", s.listNodes)
	gs("POST /api/nodes", s.createNode)
	g("PUT /api/nodes/{id}", s.updateNode)
	gs("POST /api/nodes/{id}/token", s.rotateNodeToken)
	gs("POST /api/inbounds/{id}/rotate-keys", s.rotateKeys)
	g("POST /api/nodes/{id}/update", s.updateNodeAgent)
	g("POST /api/nodes/{id}/xray", s.updateNodeXray)
	g("DELETE /api/nodes/{id}", s.deleteNode)
	g("GET /api/nodes/{id}/impact", s.nodeImpact)
	s.nodeServer().Mount(mux) // the agents' own API: bearer token, no session
	gp(service.PermClients, "POST /api/clients", s.createClient)
	gp(service.PermClients, "PUT /api/clients/{id}", s.updateClient)
	gp(service.PermClients, "POST /api/clients/{id}/enable", s.enableClient)
	gp(service.PermClients, "DELETE /api/clients/{id}", s.deleteClient)
	gp(service.PermClients, "POST /api/clients/{id}/locations", s.setClientPlaces)
	gp(service.PermClients, "POST /api/clients/{id}/reset", s.resetClient)
	gp(service.PermClients, "POST /api/clients/{id}/rotate-sub", s.rotateSub)
	gp(service.PermClients, "POST /api/clients/{id}/rotate-id", s.rotateID)
	gp(service.PermClients, "GET /api/clients/{id}/links", s.clientLinks)
	gp(service.PermClients, "GET /api/clients/{id}/qr", s.clientQR)
	g("GET /api/plans", s.listPlans)
	g("POST /api/plans", s.savePlan)
	g("PUT /api/plans/{id}", s.savePlan)
	g("DELETE /api/plans/{id}", s.deletePlan)
	g("GET /api/orders", s.listOrders)
	g("POST /api/orders/{id}/approve", s.approveOrder)
	g("POST /api/orders/{id}/reject", s.rejectOrder)
	gp(service.PermSNI, "GET /api/sni", s.sniState)
	gp(service.PermSNI, "POST /api/sni/report", s.sniReport)
	g("POST /api/sni/use", s.sniUse)
	g("POST /api/sni/dismiss", s.sniDismiss)
	g("GET /api/sni/links", s.sniLinks)
	g("POST /api/sni/links", s.sniLinkCreate)
	g("POST /api/sni/links/{id}/revoke", s.sniLinkRevoke)
	g("DELETE /api/sni/links/{id}", s.sniLinkDelete)
	g("GET /api/sni/runs", s.sniRuns)
	g("GET /api/sellers", s.listSellers)
	gs("POST /api/sellers", s.saveSeller)
	gs("PUT /api/sellers/{id}", s.saveSeller)
	g("GET /api/sellers/{id}", s.sellerDetail)
	gs("POST /api/sellers/{id}/wallet", s.sellerWallet)
	gs("POST /api/sellers/{id}/customers", s.sellerCustomer)
	gs("DELETE /api/sellers/{id}/customers/{tg}", s.sellerCustomer)
	g("POST /api/seller-alert", s.sellerAlert)
	gs("DELETE /api/receipt-channel", s.dropReceiptChannel)
	g("GET /api/staff", s.listStaff)
	gs("POST /api/staff", s.createStaff)
	gs("PUT /api/staff/{id}", s.updateStaff)
	g("DELETE /api/staff/{id}", s.deleteStaff)
	g("GET /api/audit", s.auditList)
	g("GET /api/security", s.securityState)
	gs("POST /api/security/access", s.securityAccess)
	gs("POST /api/security/2fa/setup", s.twoFASetup)
	gs("POST /api/security/2fa/enable", s.twoFAEnable)
	g("POST /api/security/2fa/disable", s.twoFADisable)
	g("GET /api/settings", s.getSettings)
	g("POST /api/settings", s.postSettings)
	g("POST /api/report/send", s.sendReport)
	g("POST /api/bot/test", s.testBot)
	gs("POST /api/backup", s.backup)
	g("POST /api/xray/restart", s.restartXray)
	g("GET /api/warp", s.getWarp)
	g("POST /api/warp/provision", s.provisionWarp)
	g("DELETE /api/warp", s.resetWarp)
	g("POST /api/warp/test", s.testWarp)
	g("POST /api/warp/xray", s.setWarpXray)
	g("POST /api/warp/routes", s.setWarpRoutes)
	g("POST /api/warp/system", s.setWarpSystem)
	g("POST /api/panel/restart", s.restartPanel)
	return mux
}

func (s *Server) panelHandler() http.Handler {
	base := s.panelBase()
	root := http.NewServeMux()
	if base == "" {
		root.Handle("/", s.panelMux())
	} else {
		root.Handle(base+"/", http.StripPrefix(base, s.panelMux()))
	}
	return s.allowGate(secure(root))
}

func (s *Server) SubscriptionHandler() http.Handler {
	root := http.NewServeMux()
	p := s.subPath()
	root.Handle("GET "+p+"/{id}", secure(http.HandlerFunc(s.sub)))
	root.Handle("GET "+p+"/{id}/qr.png", secure(http.HandlerFunc(s.subQR)))
	s.mountTester(root) // SNI test links: public, so they live here and not under the panel's secret path
	if h := s.tgHandler(); h != nil {
		base := s.tgBase()
		root.Handle(base+"/", http.StripPrefix(base, secure(h)))
	}
	return quiet404(root)
}

// Handler keeps a combined handler for tests and compatibility; production uses separate listeners.
func (s *Server) Handler() http.Handler {
	root := http.NewServeMux()
	root.Handle("/", s.panelHandler())
	root.Handle(s.subPath()+"/", s.SubscriptionHandler())
	root.Handle("/t/", s.SubscriptionHandler())
	if b := s.tgBase(); b != "" { // the mini app lives on the public listener
		root.Handle(b+"/", s.SubscriptionHandler())
	}
	return root
}

func (s *Server) Run(ctx context.Context) error {
	panelPort := s.St.SettingInt("web_port", 2053)
	subPort := s.St.SettingInt("sub_port", 2083)
	if subPort == panelPort {
		return fmt.Errorf("panel port and subscription port must be different")
	}
	// panel_bind keeps the panel on one address (127.0.0.1 behind a tunnel or reverse proxy, a VPN address).
	// The subscription listener always serves everyone: customers must reach it.
	bind := strings.TrimSpace(s.St.Setting("panel_bind"))
	makeServer := func(addr string, h http.Handler) *http.Server {
		return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	}
	panelSrv := makeServer(net.JoinHostPort(bind, strconv.Itoa(panelPort)), s.panelHandler())
	// One handler for both subscription ports, so their rate limits are counted together.
	subHandler := s.SubscriptionHandler()
	subSrv := makeServer(fmt.Sprintf(":%d", subPort), subHandler)
	var alsoSrv *http.Server
	if p := AlsoPort(s.St); p > 0 && p != panelPort && p != subPort {
		alsoSrv = makeServer(fmt.Sprintf(":%d", p), subHandler)
	}
	shutdown := func() {
		sc, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = panelSrv.Shutdown(sc)
		_ = subSrv.Shutdown(sc)
		if alsoSrv != nil {
			_ = alsoSrv.Shutdown(sc)
		}
	}
	go func() { <-ctx.Done(); shutdown() }()
	go func() { // node hosts may be domains: look them up again now and then
		s.refreshNodeAddrs()
		for t := time.NewTicker(time.Minute); ; {
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
				s.refreshNodeAddrs()
			}
		}
	}()
	// serve listens and serves. With retry, a listen that fails (an address that is not up yet at boot) is
	// tried again every few seconds instead of ending the process, so the subscription listener keeps working.
	serve := func(name string, srv *http.Server, guard bool, cert, key string, retry bool) chan error {
		ch := make(chan error, 1)
		go func() {
			var ln net.Listener
			for {
				l, err := net.Listen("tcp", srv.Addr)
				if err == nil {
					ln = l
					break
				}
				if !retry {
					ch <- fmt.Errorf("%s: %w", name, err)
					return
				}
				log.Printf("%s: cannot listen on %s yet (%v); trying again", name, srv.Addr, err)
				select {
				case <-ctx.Done():
					ch <- nil
					return
				case <-time.After(10 * time.Second):
				}
			}
			if guard {
				ln = &guardedListener{Listener: ln, allow: s.peerAllowed, note: s.exp.hit}
			}
			var err error
			if cert != "" && key != "" {
				err = srv.ServeTLS(ln, cert, key)
			} else {
				err = srv.Serve(ln)
			}
			if errors.Is(err, http.ErrServerClosed) {
				err = nil
			}
			if err != nil {
				ch <- fmt.Errorf("%s: %w", name, err)
			} else {
				ch <- nil
			}
		}()
		return ch
	}
	var pcert, pkey string
	if s.Svc.TLSEnabled() {
		pcert, pkey = s.St.Setting("cert_file"), s.St.Setting("key_file")
	}
	scert, skey := s.Svc.SubCerts()
	shown := bind
	if shown == "" {
		shown = "0.0.0.0"
	}
	// The secret path stays out of the journal; `azad` in the shell shows the full address.
	log.Printf("panel listening on %s://%s:%d", map[bool]string{true: "https", false: "http"}[pcert != ""], shown, panelPort)
	log.Printf("subscriptions listening on %s://0.0.0.0:%d%s/{id}", map[bool]string{true: "https", false: "http"}[scert != ""], subPort, s.subPath())
	held := []int{panelPort, subPort}
	if alsoSrv != nil {
		held = append(held, AlsoPort(s.St))
	}
	s.held.Store(&held)
	pch, sch := serve("panel", panelSrv, true, pcert, pkey, bind != ""), serve("subscriptions", subSrv, false, scert, skey, false)
	if alsoSrv != nil {
		// Never a reason to stop: if this port cannot be opened, the panel and the main subscription port go on.
		log.Printf("subscriptions also listening on port %d", AlsoPort(s.St))
		ch := serve("second subscription port", alsoSrv, false, scert, skey, true)
		go func() {
			if err := <-ch; err != nil {
				log.Printf("%v (the panel and the main subscription port keep running)", err)
			}
		}()
	}
	select {
	case err := <-pch:
		shutdown()
		return err
	case err := <-sch:
		shutdown()
		return err
	case <-ctx.Done():
		shutdown()
		return nil
	}
}

// listening are the ports Run holds, which stay the old ones until a restart.
func (s *Server) listening() []int {
	if p := s.held.Load(); p != nil {
		return *p
	}
	return nil
}

// ---------- auth handlers ----------

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		fail(w, 403, errors.New("bad request"))
		return
	}
	var req struct{ Username, Password, Code string }
	if !readJSON(w, r, &req) {
		return
	}
	ip := s.clientIP(r)
	key := ipKey(ip)
	if !s.lim.take(key, loginWindow, loginMax) {
		fail(w, 429, errors.New("too many failed attempts, try again in a few minutes"))
		return
	}
	// Two password checks every time, whoever is asked about, so the time taken does not tell which
	// usernames exist.
	ownerHash := s.St.Setting("password_hash")
	okOwner := req.Username == s.St.Setting("username")
	st, serr := s.St.StaffByName(req.Username)
	staffHash := ownerHash
	if serr == nil {
		staffHash = st.PasswordHash
	}
	pass := checkPassword(r.Context(), req.Password, ownerHash, staffHash)
	var who string
	switch {
	case okOwner && pass[0]:
		s.lim.forgive(key)
		// With two-factor login on, the right password is only the first step. The answer to a missing or wrong
		// code says so ("need2fa") and counts against the limiter, so the code cannot be guessed.
		if s.twoFAOn() && !s.twoFAGate(w, req.Code, ip, true) {
			if req.Code != "" { // the password was right: somebody has it
				s.tellLogin(false, true, req.Username, ip)
			}
			return
		}
		if auth.NeedsRehash(ownerHash) { // made with an older, cheaper setting
			_ = s.St.SetSetting("password_hash", auth.HashPassword(req.Password))
		}
		who = ownerToken(req.Username)
	case !okOwner && serr == nil && st.Enable && pass[1]:
		s.lim.forgive(key)
		if auth.NeedsRehash(st.PasswordHash) {
			st.PasswordHash = auth.HashPassword(req.Password)
			_ = s.St.SaveStaff(st, false)
		}
		who = staffToken(st)
		s.St.NoteStaffLogin(st.ID)
		s.St.Audit("staff:"+st.Username, "login", ip)
	default:
		name := ""
		if okOwner || serr == nil {
			name = req.Username
		}
		s.tellLogin(false, false, name, ip)
		time.Sleep(500 * time.Millisecond)
		fail(w, 401, errors.New("wrong username or password"))
		return
	}
	if err := s.setSession(w, r, who); err != nil {
		fail(w, 500, err)
		return
	}
	s.tellLogin(true, false, req.Username, ip)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// tellLogin reports a login without waiting for Telegram: a slow answer must not hold the page up, nor say by its
// time whether a name exists.
func (s *Server) tellLogin(ok, codeWrong bool, who, ip string) {
	if s.OnLogin != nil {
		go s.OnLogin(ok, codeWrong, who, ip)
	}
}

// sendReport sends the periodic report now, so the owner can see what it looks like.
func (s *Server) sendReport(w http.ResponseWriter, r *http.Request) {
	n := 0
	if s.Report != nil && s.St.Setting("bot_token") != "" {
		n = s.Report()
	}
	if n == 0 {
		fail(w, 400, errors.New("no bot token or no admin is set, so there is nobody to send it to"))
		return
	}
	writeJSON(w, 200, map[string]int{"sent": n})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	var nIn, nCl, nActive, nOrd int
	_ = s.St.DB.QueryRow("SELECT count(*) FROM inbounds").Scan(&nIn)
	_ = s.St.DB.QueryRow("SELECT count(*) FROM clients").Scan(&nCl)
	_ = s.St.DB.QueryRow("SELECT count(*) FROM clients WHERE enable=1").Scan(&nActive)
	_ = s.St.DB.QueryRow("SELECT count(*) FROM orders WHERE status='review'").Scan(&nOrd)
	var up, down int64
	_ = s.St.DB.QueryRow("SELECT CAST(min(total(up),9e18) AS INTEGER), CAST(min(total(down),9e18) AS INTEGER) FROM clients").Scan(&up, &down)
	writeJSON(w, 200, map[string]any{
		"xrayRunning": s.X.Running(), "xrayError": s.X.LastError(), "inbounds": nIn, "clients": nCl, "activeClients": nActive,
		"ordersInReview": nOrd, "up": up, "down": down, "version": s.Version, "tls": s.Svc.TLSEnabled(),
	})
}

// ---------- inbounds ----------

func (s *Server) normalizeInbound(i *store.Inbound) error {
	i.Protocol = strings.ToLower(i.Protocol)
	i.Network = strings.ToLower(i.Network)
	i.Security = strings.ToLower(i.Security)
	if i.Network == "" {
		i.Network = "tcp"
	}
	if i.Security == "" {
		i.Security = "none"
	}
	switch i.Protocol {
	case "vless", "vmess", "trojan":
	default:
		return errors.New("protocol must be vless, vmess or trojan")
	}
	switch i.Network {
	case "tcp", "ws", "grpc":
	default:
		return errors.New("network must be tcp, ws or grpc")
	}
	switch i.Security {
	case "none", "tls", "reality":
	default:
		return errors.New("security must be none, tls or reality")
	}
	if i.Port < 1 || i.Port > 65535 || i.Port == 10085 || i.Port == s.St.SettingInt("web_port", 2053) || i.Port == s.St.SettingInt("sub_port", 2083) || i.Port == AlsoPort(s.St) {
		return errors.New("invalid or reserved port")
	}
	if i.Country = strings.ToUpper(strings.TrimSpace(i.Country)); !validCountry(i.Country) {
		return errors.New("the country is a two-letter code such as DE, NL or TR")
	}
	if i.Remark == "" {
		i.Remark = fmt.Sprintf("%s-%d", i.Protocol, i.Port)
	}
	if i.Network == "ws" && i.Path == "" {
		i.Path = "/" + auth.RandString(8)
	}
	if i.Network == "grpc" && i.Path == "" {
		i.Path = auth.RandString(8)
	}
	if i.Network == "ws" && !strings.HasPrefix(i.Path, "/") {
		i.Path = "/" + i.Path
	}
	if i.Fingerprint == "" {
		i.Fingerprint = "chrome"
	}
	switch i.Fingerprint {
	case "chrome", "firefox", "safari", "edge", "random", "ios", "android", "360", "qq":
	default:
		return errors.New("unsupported TLS fingerprint")
	}
	if i.NodeID != 0 {
		if i.Security == "tls" {
			return errors.New("TLS inbounds run on this server only: a node has no certificate (use Reality or none there)")
		}
		if i.Port == 10085 {
			return errors.New("port 10085 is used by the node's own Xray control socket")
		}
	}
	switch i.Security {
	case "reality":
		if i.Protocol != "vless" || (i.Network != "tcp" && i.Network != "grpc") {
			return errors.New("reality requires vless over tcp or grpc")
		}
		i.RealityDest = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(i.RealityDest), "https://"), "http://"))
		if k := strings.IndexAny(i.RealityDest, "/?#"); k >= 0 {
			i.RealityDest = i.RealityDest[:k]
		}
		if i.RealityDest == "" {
			i.RealityDest = scan.DefaultTarget + ":443"
		}
		if !strings.Contains(i.RealityDest, ":") {
			i.RealityDest += ":443" // Xray needs host:port
		}
		if i.RealitySNI == "" {
			i.RealitySNI = strings.Split(i.RealityDest, ":")[0]
		}
		if i.RealityPriv == "" || i.RealityPub == "" {
			priv, pub, err := xray.GenRealityKeys()
			if err != nil {
				return err
			}
			i.RealityPriv, i.RealityPub = priv, pub
		}
		if i.RealitySID == "" {
			i.RealitySID = xray.GenShortID()
		}
	case "tls":
		if !s.Svc.SubTLSEnabled() {
			return errors.New("TLS needs a certificate: set a domain with SSL first (installer or settings)")
		}
	}
	return nil
}

func (s *Server) listInbounds(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Inbounds()
	if err != nil {
		fail(w, 500, err)
		return
	}
	if p, ok := principalOf(r); !ok || !p.Owner {
		for i := range v {
			v[i].RealityPriv = "" // the private key never leaves the owner's panel session: not to staff, not to the mini app
		}
	}
	writeJSON(w, 200, v)
}

func (s *Server) saveInbound(w http.ResponseWriter, r *http.Request) {
	var i store.Inbound
	var has struct {
		Enable  *bool   `json:"enable"`
		Country *string `json:"country"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(raw, &i) != nil || json.Unmarshal(raw, &has) != nil {
		fail(w, 400, errors.New("invalid JSON body"))
		return
	}
	i.ID = pathID(r) // 0 on POST
	if i.ID != 0 {
		if old, err := s.St.Inbound(i.ID); err == nil {
			i.NodeID = old.NodeID // an inbound never moves to another machine; make a new one there
		}
	} else if i.NodeID != 0 {
		if _, err := s.St.Node(i.NodeID); err != nil {
			fail(w, 400, errors.New("this node does not exist"))
			return
		}
	}
	if has.Enable == nil {
		// A body without "enable" must not switch anything off: new inbounds start enabled, edits keep their state.
		i.Enable = true
		if i.ID != 0 {
			if old, err := s.St.Inbound(i.ID); err == nil {
				i.Enable = old.Enable
			}
		}
	}
	// Keys are only ever changed by their own request: a form opened before a rotation still holds the old ones,
	// and saving it would bring a leaked key back.
	if i.ID != 0 {
		if old, err := s.St.Inbound(i.ID); err == nil && old.RealityPriv != "" && old.RealityPub != "" {
			i.RealityPriv, i.RealityPub, i.RealitySID = old.RealityPriv, old.RealityPub, old.RealitySID
		}
	}
	if has.Country == nil && i.ID != 0 { // a body from before the flag existed must not remove it
		if old, err := s.St.Inbound(i.ID); err == nil {
			i.Country = old.Country
		}
	}
	if err := s.normalizeInbound(&i); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.portConflict(&i); err != nil {
		fail(w, 409, err)
		return
	}
	if err := s.St.SaveInbound(&i); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			fail(w, 409, errors.New("this port is already used by another inbound"))
			return
		}
		fail(w, 500, err)
		return
	}
	if i.NodeID == 0 { // a node picks the change up by itself at its next sync
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed: %w", err))
			return
		}
	}
	writeJSON(w, 200, i)
}

// ---------- clients ----------

func (s *Server) listClients(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Clients("")
	if err != nil {
		fail(w, 500, err)
		return
	}
	if p, ok := principalOf(r); ok && !p.Can(service.PermClients) {
		for i := range v { // read-only staff see usage, not the credentials that would let them use a service
			v[i].UUID, v[i].SubID = "", ""
		}
	}
	// the subscription address travels with the row, so "copy link" needs no second request
	mark := "azadsubmark"
	base := s.absSub(r, mark)
	out := make([]clientRow, len(v))
	for i, c := range v {
		out[i] = clientRow{Client: c}
		if c.SubID != "" {
			out[i].SubURL = strings.Replace(base, mark, c.SubID, 1)
		}
	}
	writeJSON(w, 200, out)
}

type clientRow struct {
	store.Client
	SubURL string `json:"subUrl,omitempty"`
}

// maxIPLimit is the largest per-client device limit the panel accepts (0 means unlimited).
const maxIPLimit = 100

// readClient decodes a client body and reports whether it carried an ipLimit at all, so a
// missing field can mean "use the default" on create and "keep" on edit.
func readClient(w http.ResponseWriter, r *http.Request) (c store.Client, hasLimit bool, places []int64, ok bool) {
	var has struct {
		IPLimit    *int    `json:"ipLimit"`
		InboundIDs []int64 `json:"inboundIds"` // only read when a client is created
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(raw, &c) != nil || json.Unmarshal(raw, &has) != nil {
		fail(w, 400, errors.New("invalid JSON body"))
		return c, false, nil, false
	}
	if c.IPLimit < 0 || c.IPLimit > maxIPLimit {
		fail(w, 400, fmt.Errorf("device limit must be a number from 0 to %d", maxIPLimit))
		return c, false, nil, false
	}
	return c, has.IPLimit != nil, has.InboundIDs, true
}

func (s *Server) createClient(w http.ResponseWriter, r *http.Request) {
	c, hasLimit, places, ok := readClient(w, r)
	if !ok {
		return
	}
	if len(places) > 0 {
		if len(places) > store.MaxPlaces {
			fail(w, 400, store.ErrTooManyPlaces)
			return
		}
		for _, id := range places { // checked before anything is made
			if _, err := s.St.Inbound(id); err != nil {
				fail(w, 400, store.ErrNoPlace)
				return
			}
		}
		c.InboundID = places[0]
	}
	if !hasLimit {
		c.IPLimit = s.St.SettingInt("default_ip_limit", 0)
	}
	c.ID, c.Up, c.Down, c.Shared = 0, 0, 0, false // a shared quota only comes from a plan with locations
	c.Trial = false                               // test accounts are only made by the bot
	if err := s.Svc.CreateClient(&c); err != nil {
		if errors.Is(err, service.ErrEmailTaken) || strings.Contains(err.Error(), "UNIQUE") {
			fail(w, 409, errors.New("email already exists"))
			return
		}
		fail(w, 400, err)
		return
	}
	if len(places) > 1 {
		ch, err := s.Svc.SetPlaces(c.ID, places)
		if err != nil {
			_ = s.Svc.DeleteClient(c.ID) // all the ticked locations or nothing
			placeError(w, err)
			return
		}
		c = ch.After[0]
	}
	writeJSON(w, 200, c)
}

func (s *Server) updateClient(w http.ResponseWriter, r *http.Request) {
	cur, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	in, hasLimit, _, ok := readClient(w, r)
	if !ok {
		return
	}
	old := cur
	cur.TotalBytes, cur.Expiry, cur.Enable, cur.Note, cur.TgUserID = in.TotalBytes, in.Expiry, in.Enable, in.Note, in.TgUserID
	if hasLimit {
		cur.IPLimit = in.IPLimit
	}
	// the subscription id is not changed here either: a form opened before a rotation would bring the old link
	// back to life. Rotating is its own request.
	// the inbound is not changed here: a form opened before a move would move the user back (see setClientPlaces)
	s.saveClientEdit(w, old, cur)
}

// enableClient switches one user on or off and changes nothing else. The list the switch sits in may be old,
// so it must not send the quota or the expiry back: that would undo a renewal bought in the meantime.
func (s *Server) enableClient(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enable *bool `json:"enable"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Enable == nil {
		fail(w, 400, errors.New("enable is required"))
		return
	}
	cur, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	old := cur
	cur.Enable = *in.Enable
	s.saveClientEdit(w, old, cur)
}

// saveClientEdit stores an edited user, carries it to their other locations and restarts Xray if needed.
func (s *Server) saveClientEdit(w http.ResponseWriter, old, cur store.Client) {
	before := xray.Eligible(old, time.Now().Unix())
	groupFlip := false
	if err := s.Svc.CheckClient(cur, old); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.St.SaveClient(cur); err != nil {
		fail(w, 500, err)
		return
	}
	if old.TotalBytes != cur.TotalBytes {
		s.St.ClearNotice(cur.ID, "q80") // a new quota gets its own 80% warning
	}
	if cur.Trial && (old.TotalBytes != cur.TotalBytes || old.Expiry != cur.Expiry) {
		if err := s.St.EndTrialMark(cur.ID); err != nil { // the owner made it a real service
			fail(w, 500, err)
			return
		}
	}
	if cur.Shared {
		// the limit, expiry and on/off belong to the customer: every location follows
		flipped, err := s.Svc.PropagateEdit(cur)
		if err != nil {
			fail(w, 500, err)
			return
		}
		for _, id := range flipped {
			if s.runsHere(id) {
				groupFlip = true
			}
		}
	}
	s.Svc.NoteChange(old, cur, false)
	// The running core only depends on who may connect and on which inbound; editing a note or a
	// device limit must not drop everybody's connections with a restart.
	if groupFlip || before != xray.Eligible(cur, time.Now().Unix()) && s.runsHere(cur.InboundID) {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed: %w", err))
			return
		}
	}
	writeJSON(w, 200, cur)
}

func (s *Server) resetClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	old := c
	local := s.runsHere(c.InboundID)
	for _, g := range s.Svc.Siblings(c) {
		local = local || s.runsHere(g.InboundID)
	}
	if err := s.Svc.ResetGroup(c); err != nil { // a shared quota is reset for every location
		fail(w, 500, err)
		return
	}
	c.Up, c.Down = 0, 0
	s.Svc.NoteChange(old, c, true)
	if local {
		if err := s.X.Restart(); err != nil {
			log.Printf("restart after reset: %v", err)
		}
	}
	writeJSON(w, 200, c)
}

// rotateSub issues a new subscription link for a client's customer and invalidates the old one.
func (s *Server) rotateSub(w http.ResponseWriter, r *http.Request) {
	if _, err := s.St.Client(pathID(r)); err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	c, told, err := s.Svc.RotateSub(pathID(r))
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"client": c, "sub": s.absSub(r, c.SubID), "told": told})
}

// rotateID replaces the UUID of a customer on every location, for a leaked config.
func (s *Server) rotateID(w http.ResponseWriter, r *http.Request) {
	if _, err := s.St.Client(pathID(r)); err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	rows, told, err := s.Svc.RotateUUID(pathID(r))
	if err != nil {
		fail(w, 500, err)
		return
	}
	local, remote := false, false
	for _, c := range rows {
		if s.runsHere(c.InboundID) {
			local = true
		} else {
			remote = true
		}
	}
	if len(rows) > 0 {
		s.Svc.Record(actorOf(r), "client.rotate-id", rows[0].Email)
	}
	if local {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed, so the old UUID may still work: %w", err))
			return
		}
	}
	writeJSON(w, 200, map[string]any{"told": told, "node": remote})
}

// rotateKeys gives a Reality inbound a new key pair and short id. Every customer on it has to refresh.
func (s *Server) rotateKeys(w http.ResponseWriter, r *http.Request) {
	i, err := s.St.Inbound(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("inbound not found"))
		return
	}
	if i.Security != "reality" {
		fail(w, 400, errors.New("only a Reality inbound has keys of its own"))
		return
	}
	priv, pub, err := xray.GenRealityKeys()
	if err != nil {
		fail(w, 500, err)
		return
	}
	i.RealityPriv, i.RealityPub, i.RealitySID = priv, pub, xray.GenShortID()
	if err := s.St.SaveInbound(&i); err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), "inbound.rotate-keys", i.Remark)
	if i.NodeID == 0 {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed, so the old keys may still be in use: %w", err))
			return
		}
	}
	s.Svc.TellKeysChanged(i.ID)
	writeJSON(w, 200, map[string]any{"node": i.NodeID != 0})
}

// runsHere reports whether the inbound is served by this machine's own core (and not by a node's agent).
// An unknown inbound counts as local, which only costs a restart that was not needed.
func (s *Server) runsHere(inboundID int64) bool {
	i, err := s.St.Inbound(inboundID)
	return err != nil || i.NodeID == 0
}

// hostFor is the address customers get in links: the subscription domain when there is one, else the server
// domain, else the host the request came in on. The panel's own domain stays out of anything a customer sees
// as soon as a subscription domain is set.
func (s *Server) hostFor(r *http.Request) string {
	if h := s.Svc.SubHost(); h != "" {
		return h
	}
	return s.reqHost(r)
}

// panelHostFor is the address of the panel itself, for the install command of a node and the like.
func (s *Server) panelHostFor(r *http.Request) string {
	if h := s.St.Setting("server_domain"); h != "" {
		return h
	}
	return s.reqHost(r)
}

func (s *Server) reqHost(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return r.Host
	}
	return h
}

// absSub returns the public subscription URL; falls back to the address the request came in on.
func (s *Server) absSub(r *http.Request, subID string) string {
	if u := s.Svc.SubURL(subID); strings.HasPrefix(u, "http") {
		return u
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := s.hostFor(r)
	port := s.St.SettingInt("sub_port", s.St.SettingInt("web_port", 2053))
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port)) + s.subPath() + "/" + subID
}

func pngResponse(w http.ResponseWriter, text string) {
	b, err := qr.PNG(text, 512)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(b)
}

// clientQR renders a client's subscription URL (?kind=sub, default) or direct link (?kind=link) as a QR PNG.
func (s *Server) clientQR(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	text := s.absSub(r, c.SubID)
	if r.URL.Query().Get("kind") == "link" {
		inb, err := s.St.Inbound(c.InboundID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		text = s.linkFor(r, inb, c)
	}
	pngResponse(w, text)
}

// subQR is public (the sub id is an unguessable secret, same as the subscription itself).
func (s *Server) subQR(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cs, err := s.St.Clients("sub_id=?", id)
	if err != nil || len(cs) == 0 || len(id) < 8 {
		gone(w, r)
		return
	}
	if !s.maySub(w, r) {
		return
	}
	pngResponse(w, s.absSub(r, id))
}

func (s *Server) liveSnap(w http.ResponseWriter, r *http.Request) {
	s.Live.Touch()
	snap, _, _ := s.liveAll()
	writeJSON(w, 200, snap)
}

func (s *Server) clientLinks(w http.ResponseWriter, r *http.Request) {
	c, err := s.St.Client(pathID(r))
	if err != nil {
		fail(w, 404, errors.New("client not found"))
		return
	}
	link := "" // a user on no location has only the subscription link
	if c.InboundID != 0 {
		inb, err := s.St.Inbound(c.InboundID)
		if err != nil {
			fail(w, 404, errors.New("inbound not found"))
			return
		}
		link = s.linkFor(r, inb, c)
	}
	writeJSON(w, 200, map[string]string{"link": link, "sub": s.absSub(r, c.SubID)})
}

// ---------- subscription (public, unguessable id) ----------

func (s *Server) sub(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) < 8 {
		gone(w, r)
		return
	}
	cs, err := s.St.Clients("sub_id=?", id)
	if err != nil || len(cs) == 0 {
		gone(w, r)
		return
	}
	if !s.maySub(w, r) {
		return
	}
	if wantsLanding(r) {
		s.landing(w, r, cs)
		return
	}
	now := time.Now().Unix()
	s.St.NoteSubFetch(id, s.clientIP(r), r.UserAgent(), now)
	var up, down int64
	for _, c := range cs {
		up += c.Up
		down += c.Down
	}
	u := service.UsageOf(cs)
	body := strings.Join(s.Svc.SubLines(cs, s.hostFor(r), now), "\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", up, down, u.Total, u.Expiry))
	s.subHeaders(w, r, id)
	if s.St.Setting("sub_encode") != "0" {
		body = base64.StdEncoding.EncodeToString([]byte(body))
	}
	_, _ = w.Write([]byte(body))
}

// ---------- plans & orders ----------

func (s *Server) listPlans(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Plans(false)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) savePlan(w http.ResponseWriter, r *http.Request) {
	var p store.Plan
	if !readJSON(w, r, &p) {
		return
	}
	p.ID = pathID(r)
	if strings.TrimSpace(p.Name) == "" || p.TotalGB < 0 || p.Days < 0 || p.Price < 0 {
		fail(w, 400, errors.New("invalid plan"))
		return
	}
	if len(p.InboundIDs) > 16 {
		fail(w, 400, errors.New("a plan can have at most 16 locations"))
		return
	}
	seen := map[int64]bool{}
	ids := []int64{}
	for _, id := range p.InboundIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err := s.St.Inbound(id); err != nil {
			fail(w, 400, fmt.Errorf("location %d does not exist", id))
			return
		}
		ids = append(ids, id)
	}
	p.InboundIDs = ids
	if err := s.St.SavePlan(&p); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) deletePlan(w http.ResponseWriter, r *http.Request) {
	if err := s.St.DeletePlan(pathID(r)); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	v, err := s.St.Orders(200)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, v)
}

func orderCode(err error) int {
	if errors.Is(err, service.ErrNotPending) {
		return 409
	}
	return 500
}

func (s *Server) approveOrder(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	o, _ := s.St.Order(id)
	c, err := s.Svc.ApproveOrder(id)
	if err != nil {
		fail(w, orderCode(err), err)
		return
	}
	s.Svc.Record(actorOf(r), "order.approve", fmt.Sprintf("#%d %s %d", id, o.PlanName, o.Amount))
	writeJSON(w, 200, c)
}

func (s *Server) rejectOrder(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	o, _ := s.St.Order(id)
	if err := s.Svc.RejectOrder(id); err != nil {
		fail(w, orderCode(err), err)
		return
	}
	s.Svc.Record(actorOf(r), "order.reject", fmt.Sprintf("#%d %s %d", id, o.PlanName, o.Amount))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- settings ----------

var editable = []string{"server_domain", "sub_domain", "sub_cert_file", "sub_key_file", "block_ir", "web_port", "sub_port", "sub_port_also", "sub_path", "web_base", "cert_file", "key_file", "bot_token", "bot_admin_ids",
	"bot_card_info", "bot_enabled", "default_inbound_id", "backup_to_bot", "backup_pass", "support_text", "adblock", "default_ip_limit",
	"notify_expiry", "notify_quota", "notify_blocked", "notify_admin", "notify_changes", "notify_audit", "tg_app_enabled", "tg_app_admin", "trusted_proxies",
	"routing_on", "routing_ir", "routing_ads", "routing_malware", "routing_direct", "routing_proxy", "routing_block", "routing_geoip", "routing_geosite", "routing_dns",
	"trial_enabled", "trial_mb", "trial_hours", "trial_daily", "tut_android", "tut_ios", "tut_windows", "tut_other",
	"tut_hiddify_android", "tut_hiddify_ios", "tut_hiddify_windows"}

// secretSettings are never sent back to the page; it only learns whether they are set ("<key>_set"). An empty value
// in a save means "keep"; clearing one is asked for with "<key>_clear".
var secretSettings = []string{"bot_token", "backup_pass"}

// sudoSettings decide who controls the panel, so changing one needs a fresh confirmation (see sudo).
var sudoSettings = map[string]bool{"bot_token": true, "bot_admin_ids": true, "backup_pass": true, "backup_to_bot": true, "trusted_proxies": true, "tg_app_admin": true,
	"bot_card_info": true, // the card number customers pay to
	// who gets free traffic, and the install guides every customer is told to follow (with download addresses)
	"trial_enabled": true, "trial_mb": true, "trial_hours": true, "trial_daily": true,
	"tut_android": true, "tut_ios": true, "tut_windows": true, "tut_other": true,
	"tut_hiddify_android": true, "tut_hiddify_ios": true, "tut_hiddify_windows": true}

var needsPanelRestart = map[string]bool{"web_port": true, "sub_port": true, "sub_port_also": true, "sub_path": true, "web_base": true, "cert_file": true, "sub_cert_file": true, "sub_key_file": true, "key_file": true}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	all, err := s.St.AllSettings()
	if err != nil {
		fail(w, 500, err)
		return
	}
	out := map[string]string{"username": all["username"]}
	for _, k := range editable {
		out[k] = all[k]
	}
	// switches that are on unless set to "0" must read as on when never saved
	for _, k := range []string{"notify_expiry", "notify_quota", "notify_blocked", "notify_admin", "notify_changes", "tg_app_enabled", "tg_app_admin", "routing_ir", "routing_ads", "routing_malware"} {
		if out[k] == "" {
			out[k] = "1"
		}
	}
	for _, k := range secretSettings {
		out[k+"_set"] = map[bool]string{true: "1", false: "0"}[out[k] != ""]
		out[k] = ""
	}
	out["appUrl"] = s.Svc.AppURL() // read-only, shown so it can be checked
	trial := s.Svc.TrialRules()    // show what is in force, also when never saved
	out["trial_mb"], out["trial_hours"], out["trial_daily"] = strconv.Itoa(trial.MB), strconv.Itoa(trial.Hours), strconv.Itoa(trial.Daily)
	for _, tt := range service.Tutorials {
		out["tut_"+tt.Key+"_default"] = tt.Text
	}
	styleDefaults(s.St, out)
	writeJSON(w, 200, out)
}

func (s *Server) postSettings(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if !readJSON(w, r, &in) {
		return
	}
	restart := false
	adOld := s.St.Setting("adblock") == "1"
	irOld := s.St.Setting("block_ir") == "1"
	routingTouched := false // true only when a routing value really changed
	if _, err := s.checkRouting(in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := checkStyle(in); err != nil {
		fail(w, 400, err)
		return
	}
	// Check everything first, then write: a mistake in one field must not leave half of the others saved.
	next := func(k string) string { // the value a key will have after this save
		if v, ok := in[k]; ok {
			return strings.TrimSpace(v)
		}
		return s.St.Setting(k)
	}
	for _, k := range secretSettings {
		if in[k+"_clear"] == "1" {
			in[k] = ""
		} else if strings.TrimSpace(in[k]) == "" {
			delete(in, k)
		}
	}
	if err := CheckPorts(s.St, next, s.listening()...); err != nil {
		fail(w, 400, err)
		return
	}
	type change struct{ k, v string }
	var changes []change
	for _, k := range editable {
		v, ok := in[k]
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "sub_path":
			nv, err := CheckSubPath(v, s.St.Setting("tg_app_path"))
			if err != nil {
				fail(w, 400, err)
				return
			}
			v = nv
		case "bot_admin_ids":
			nv, err := service.CheckAdminSetting(v)
			if err != nil {
				fail(w, 400, err)
				return
			}
			v = nv
		case "trusted_proxies":
			nv, err := CheckTrustedSetting(v)
			if err != nil {
				fail(w, 400, err)
				return
			}
			v = nv
		case "sub_domain":
			nv, err := CheckHostname(v)
			if err != nil {
				fail(w, 400, err)
				return
			}
			v = nv
		case "trial_mb", "trial_hours", "trial_daily":
			lo, hi := 1, service.TrialMaxDaily
			switch k {
			case "trial_mb":
				lo, hi = service.TrialMinMB, service.TrialMaxMB
			case "trial_hours":
				lo, hi = service.TrialMinHours, service.TrialMaxHours
			}
			if n, err := strconv.Atoi(v); err != nil || n < lo || n > hi {
				fail(w, 400, fmt.Errorf("%s must be a number from %d to %d", k, lo, hi))
				return
			}
		case "tut_android", "tut_ios", "tut_windows", "tut_other", "tut_hiddify_android", "tut_hiddify_ios", "tut_hiddify_windows":
			if utf8.RuneCountInString(v) > service.MaxTutorial {
				fail(w, 400, fmt.Errorf("an install guide can be at most %d characters", service.MaxTutorial))
				return
			}
		case "trial_enabled", "adblock", "block_ir", "notify_expiry", "notify_quota", "notify_blocked", "notify_admin", "notify_changes", "notify_audit", "tg_app_enabled", "tg_app_admin":
			if v != "1" {
				v = "0"
			}
		case "default_inbound_id":
			if n, err := strconv.ParseInt(v, 10, 64); v != "" && (err != nil || n < 0) {
				fail(w, 400, fmt.Errorf("the default inbound must be an inbound id, or empty"))
				return
			}
		case "default_ip_limit":
			if v == "" {
				v = "0"
			}
			if n, err := strconv.Atoi(v); err != nil || n < 0 || n > maxIPLimit {
				fail(w, 400, fmt.Errorf("device limit must be a number from 0 to %d", maxIPLimit))
				return
			}
		case "web_base":
			nv, err := CheckBasePath(v)
			if err != nil {
				fail(w, 400, err)
				return
			}
			v = nv
		case "backup_pass":
			if v != "" && len(v) < store.MinBackupPass {
				fail(w, 400, fmt.Errorf("the backup password must be at least %d characters", store.MinBackupPass))
				return
			}
		case "cert_file", "key_file", "sub_cert_file", "sub_key_file":
			if v != "" {
				if _, err := os.Stat(v); err != nil {
					fail(w, 400, fmt.Errorf("file not found: %s", v))
					return
				}
			}
		}
		if s.St.Setting(k) != v {
			changes = append(changes, change{k, v})
		}
	}
	newUser, newPass := strings.TrimSpace(in["username"]), in["password"]
	if newUser == s.St.Setting("username") {
		newUser = ""
	}
	if newPass != "" && len(newPass) < 8 {
		fail(w, 400, errors.New("password must be at least 8 characters"))
		return
	}
	if len(newUser) > 64 {
		fail(w, 400, errors.New("the username is too long"))
		return
	}
	needSudo := newUser != "" || newPass != ""
	for _, c := range changes {
		needSudo = needSudo || sudoSettings[c.k]
	}
	if needSudo && !s.hasSudo(r) {
		s.askSudo(w)
		return
	}
	for _, c := range changes {
		if err := s.St.SetSetting(c.k, c.v); err != nil {
			fail(w, 500, err)
			return
		}
		if strings.HasPrefix(c.k, "routing_") {
			routingTouched = true
		}
		if needsPanelRestart[c.k] {
			restart = true
		}
		if sudoSettings[c.k] {
			s.Svc.Record(actorOf(r), "settings."+c.k, "")
		}
	}
	if routingTouched {
		s.bumpRouting()
	}
	irNew := s.St.Setting("block_ir") == "1"
	if v, ok := in["adblock"]; (ok && (strings.TrimSpace(v) == "1") != adOld) || irNew != irOld {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("saved, but xray restart failed: %w", err))
			return
		}
	}
	if newUser != "" || newPass != "" {
		if newUser != "" {
			if err := s.St.SetSetting("username", newUser); err != nil {
				fail(w, 500, err)
				return
			}
			s.Svc.Record(actorOf(r), "settings.username", "")
		}
		if newPass != "" {
			if err := s.St.SetSetting("password_hash", auth.HashPassword(newPass)); err != nil {
				fail(w, 500, err)
				return
			}
			s.Svc.Record(actorOf(r), "settings.password", "")
		}
		if err := s.St.EndAllSessions(); err != nil { // whoever was signed in is out, the team included
			fail(w, 500, err)
			return
		}
	}
	writeJSON(w, 200, map[string]bool{"restartRequired": restart})
}

// ---------- Cloudflare WARP ----------

func (s *Server) warpDir() string         { return filepath.Join(filepath.Dir(s.St.Path), "warp") }
func (s *Server) warpProfilePath() string { return filepath.Join(s.warpDir(), "wgcf-profile.conf") }

func (s *Server) getWarp(w http.ResponseWriter, r *http.Request) {
	_, err := warpconfig.LoadWithAccount(s.warpProfilePath(), filepath.Join(s.warpDir(), "wgcf-account.toml"))
	configured := err == nil
	_, statErr := os.Stat(s.warpProfilePath())
	if statErr != nil && !os.IsNotExist(statErr) {
		fail(w, 500, statErr)
		return
	}
	problem := ""
	if err != nil && statErr == nil {
		problem = err.Error() // a profile is on disk but unusable
	}
	_, wgQuickErr := exec.LookPath("wg-quick")
	_, wgBinErr := exec.LookPath("wg")
	systemAvailable := wgQuickErr == nil && wgBinErr == nil
	systemUp := false
	if _, err := exec.LookPath("wg"); err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, "wg", "show", "azad-warp").CombinedOutput()
		systemUp = e == nil && len(out) > 0
	}
	inbs, _ := s.St.Inbounds()
	selected := map[int64]bool{}
	for _, raw := range strings.Split(s.St.Setting("warp_inbound_ids"), ",") {
		if id, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); e == nil && id > 0 {
			for _, i := range inbs {
				if i.ID == id { // a number left over from a deleted inbound is not shown and not sent back
					selected[id] = true
				}
			}
		}
	}
	writeJSON(w, 200, map[string]any{"configured": configured, "profileExists": statErr == nil, "problem": problem, "xrayEnabled": s.St.Setting("warp_xray_enabled") == "1", "systemUp": systemUp, "systemAvailable": systemAvailable, "xrayUp": s.X.Running(), "xrayError": s.X.LastError(), "nodes": s.warpNodes(inbs, selected), "inbounds": inbs, "routes": selected, "systemRoutes": s.St.Setting("warp_system_routes")})
}

func (s *Server) provisionWarp(w http.ResponseWriter, r *http.Request) {
	accountPath := filepath.Join(s.warpDir(), "wgcf-account.toml")
	_, statErr := os.Stat(s.warpProfilePath())
	if statErr == nil {
		if _, err := warpconfig.LoadWithAccount(s.warpProfilePath(), accountPath); err == nil {
			fail(w, 409, errors.New("a working WARP account already exists; delete it first if you want a new one"))
			return
		}
		// A profile is on disk but unusable (usually: no client_id). Repair it
		// in place instead of making the admin delete files by hand.
		if !s.finishWarp(w, r) {
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "configured": true, "repaired": true})
		return
	}
	if _, err := findWgcf(); err != nil {
		fail(w, 503, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if err := registerWarp(ctx, s.warpDir()); err != nil {
		fail(w, 502, err)
		return
	}
	if !s.finishWarp(w, r) {
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "configured": true})
}

func findWgcf() (string, error) {
	if bin, err := exec.LookPath("wgcf"); err == nil {
		return bin, nil
	}
	places := []string{"/usr/local/azad/bin/wgcf"}
	if exe, err := os.Executable(); err == nil {
		places = append([]string{filepath.Join(filepath.Dir(exe), "bin", "wgcf")}, places...)
	}
	for _, p := range places {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", errors.New("wgcf is not installed; run: azad warp install")
}

// registerWarp makes a WARP account (unless dir has one already) and its WireGuard profile in dir.
func registerWarp(ctx context.Context, dir string) error {
	bin, err := findWgcf()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	commands := [][]string{{"generate", "--keepalive"}}
	if _, err := os.Stat(filepath.Join(dir, "wgcf-account.toml")); os.IsNotExist(err) {
		commands = append([][]string{{"register"}}, commands...)
	}
	for _, args := range commands {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HOME="+dir)
		if args[0] == "register" {
			cmd.Stdin = strings.NewReader("y\n")
		}
		if out, e := cmd.CombinedOutput(); e != nil {
			return fmt.Errorf("wgcf %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// finishWarp makes the on-disk wgcf account usable: it fetches the missing
// client_id from Cloudflare, re-validates the profile and tightens file modes.
// It writes the error response itself and reports whether the caller may go on.
func (s *Server) finishWarp(w http.ResponseWriter, r *http.Request) bool {
	accountPath := filepath.Join(s.warpDir(), "wgcf-account.toml")
	_, err := warpconfig.LoadWithAccount(s.warpProfilePath(), accountPath)
	if errors.Is(err, warpconfig.ErrNoClientID) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if e := warpconfig.FetchClientID(ctx, accountPath); e != nil {
			fail(w, 502, fmt.Errorf("could not get client_id from Cloudflare: %w. Delete the WARP account and create it again", e))
			return false
		}
		_, err = warpconfig.LoadWithAccount(s.warpProfilePath(), accountPath)
	}
	if err != nil {
		fail(w, 502, fmt.Errorf("%w. Delete the WARP account and create it again", err))
		return false
	}
	for _, f := range []string{s.warpProfilePath(), accountPath} {
		if err := os.Chmod(f, 0600); err != nil && !os.IsNotExist(err) {
			fail(w, 500, err)
			return false
		}
	}
	return true
}

// resetWarp deletes the wgcf account and profile so a new one can be created.
// WARP is switched off everywhere first, otherwise Xray would keep a route to
// an outbound whose profile no longer exists.
func (s *Server) resetWarp(w http.ResponseWriter, r *http.Request) {
	if warpSystemUp() {
		fail(w, 409, errors.New("turn the system WireGuard tunnel off first"))
		return
	}
	wasOn := s.St.Setting("warp_xray_enabled") == "1"
	if wasOn {
		if err := s.St.SetSetting("warp_xray_enabled", "0"); err != nil {
			fail(w, 500, err)
			return
		}
	}
	s.removeNodeWarp(0)
	_ = s.St.SetSetting("warp_port", "")
	_ = s.St.SetSetting("warp_no_reserved", "")
	for _, name := range []string{"wgcf-profile.conf", "wgcf-account.toml", "azad-warp.conf"} {
		if err := os.Remove(filepath.Join(s.warpDir(), name)); err != nil && !os.IsNotExist(err) {
			fail(w, 500, err)
			return
		}
	}
	if wasOn {
		if err := s.X.Restart(); err != nil {
			fail(w, 500, fmt.Errorf("WARP account deleted, but xray restart failed: %w", err))
			return
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// testWarp sends real traffic through the stored WARP account in a throw-away core and says what happened.
// Turning WARP on with a dead tunnel would cut the internet of every user routed through it.
func (s *Server) testWarp(w http.ResponseWriter, r *http.Request) {
	p, err := warpconfig.LoadWithAccount(s.warpProfilePath(), filepath.Join(s.warpDir(), "wgcf-account.toml"))
	if err != nil {
		fail(w, 400, errors.New("create a WARP account first"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	rep := s.X.TestWarp(ctx, p)
	// the port that answered is the one the core must use from now on
	if s.X.KeepWarpChoice(rep) && s.St.Setting("warp_xray_enabled") == "1" {
		if err := s.X.Restart(); err != nil {
			log.Printf("restart after WARP test: %v", err)
		}
	}
	writeJSON(w, 200, rep)
}

func (s *Server) setWarpXray(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Enabled {
		selected := map[int64]bool{}
		for _, raw := range strings.Split(s.St.Setting("warp_inbound_ids"), ",") {
			if id, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); e == nil && id > 0 {
				selected[id] = true
			}
		}
		inbs, err := s.St.Inbounds()
		if err != nil {
			fail(w, 500, err)
			return
		}
		here, onNode := false, false
		for _, ib := range inbs {
			if ib.Enable && selected[ib.ID] {
				here = here || ib.NodeID == 0
				onNode = onNode || ib.NodeID != 0
			}
		}
		if !here && !onNode {
			fail(w, 400, errors.New("select at least one enabled inbound for WARP first"))
			return
		}
		if here { // a node has an account of its own, so this server only needs one for its own inbounds
			if _, err := warpconfig.LoadWithAccount(s.warpProfilePath(), filepath.Join(s.warpDir(), "wgcf-account.toml")); err != nil {
				fail(w, 400, errors.New("create a WARP account first"))
				return
			}
		}
	}
	v := "0"
	if in.Enabled {
		v = "1"
	}
	if err := s.St.SetSetting("warp_xray_enabled", v); err != nil {
		fail(w, 500, err)
		return
	}
	if err := s.X.Restart(); err != nil {
		_ = s.St.SetSetting("warp_xray_enabled", map[bool]string{true: "0", false: "1"}[in.Enabled])
		_ = s.X.Restart()
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "enabled": in.Enabled, "nodeErrors": s.ensureNodeWarp(r.Context())})
}

func (s *Server) setWarpRoutes(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	inbs, err := s.St.Inbounds()
	if err != nil {
		fail(w, 500, err)
		return
	}
	enabled := map[int64]bool{}
	for _, ib := range inbs {
		enabled[ib.ID] = ib.Enable
	}
	seen := map[int64]bool{}
	values := make([]string, 0, len(in.IDs))
	for _, id := range in.IDs {
		on, exists := enabled[id]
		if !exists {
			continue // deleted since the page was opened, or left over from before: not a reason to refuse the rest
		}
		if !on {
			fail(w, 400, fmt.Errorf("inbound %d is switched off; switch it on first", id))
			return
		}
		if !seen[id] {
			seen[id] = true
			values = append(values, strconv.FormatInt(id, 10))
		}
	}
	old := s.St.Setting("warp_inbound_ids")
	if err := s.St.SetSetting("warp_inbound_ids", strings.Join(values, ",")); err != nil {
		fail(w, 500, err)
		return
	}
	if s.St.Setting("warp_xray_enabled") == "1" {
		if err := s.X.Restart(); err != nil {
			_ = s.St.SetSetting("warp_inbound_ids", old)
			_ = s.X.Restart()
			fail(w, 500, err)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "nodeErrors": s.ensureNodeWarp(r.Context())})
}

func warpSystemUp() bool {
	wg, err := exec.LookPath("wg")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, wg, "show", "azad-warp").CombinedOutput()
	return err == nil && len(out) > 0
}

func applyWarpSystemRoutes(routes []string, add bool) error {
	if len(routes) == 0 {
		return nil
	}
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		return errors.New("iproute2 (ip command) is required for system WARP routes")
	}
	for _, route := range routes {
		ip, _, err := net.ParseCIDR(route)
		if err != nil {
			return err
		}
		args := []string{"route", "replace", route, "dev", "azad-warp"}
		if !add {
			args[1] = "del"
		}
		if ip.To4() == nil {
			args = append([]string{"-6"}, args...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		out, runErr := exec.CommandContext(ctx, ipBin, args...).CombinedOutput()
		cancel()
		if runErr != nil && add {
			return fmt.Errorf("ip %s failed for %s: %s", strings.Join(args, " "), route, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (s *Server) setWarpSystem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool     `json:"enabled"`
		Routes  []string `json:"routes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	p, err := warpconfig.LoadWithAccount(s.warpProfilePath(), filepath.Join(s.warpDir(), "wgcf-account.toml"))
	if err != nil {
		fail(w, 400, errors.New("create a WARP account first"))
		return
	}
	wgQuick, err := exec.LookPath("wg-quick")
	if err != nil {
		fail(w, 503, errors.New("wireguard-tools is not installed"))
		return
	}
	if err := os.MkdirAll(s.warpDir(), 0700); err != nil {
		fail(w, 500, err)
		return
	}
	conf := filepath.Join(s.warpDir(), "azad-warp.conf")
	p = s.X.PinWarp(p)
	if err := os.WriteFile(conf, []byte(p.SystemConfig()), 0600); err != nil {
		fail(w, 500, err)
		return
	}

	oldRoutes, _ := warpconfig.NormalizeRoutes(strings.Split(s.St.Setting("warp_system_routes"), ","))
	routes := oldRoutes
	if in.Routes != nil {
		routes, err = warpconfig.NormalizeRoutes(in.Routes)
		if err != nil {
			fail(w, 400, err)
			return
		}
	}
	wasUp := warpSystemUp()
	startedNow := false
	if in.Enabled && !wasUp {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		out, upErr := exec.CommandContext(ctx, wgQuick, "up", conf).CombinedOutput()
		cancel()
		if upErr != nil {
			fail(w, 502, fmt.Errorf("wg-quick up failed: %s", strings.TrimSpace(string(out))))
			return
		}
		startedNow = true
	}
	if wasUp {
		_ = applyWarpSystemRoutes(oldRoutes, false)
	}
	if in.Enabled {
		if err := applyWarpSystemRoutes(routes, true); err != nil {
			_ = applyWarpSystemRoutes(routes, false)
			_ = applyWarpSystemRoutes(oldRoutes, true)
			if startedNow {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				_, _ = exec.CommandContext(ctx, wgQuick, "down", conf).CombinedOutput()
				cancel()
			}
			fail(w, 502, err)
			return
		}
	} else if wasUp {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		out, downErr := exec.CommandContext(ctx, wgQuick, "down", conf).CombinedOutput()
		cancel()
		if downErr != nil {
			_ = applyWarpSystemRoutes(oldRoutes, true)
			fail(w, 502, fmt.Errorf("wg-quick down failed: %s", strings.TrimSpace(string(out))))
			return
		}
	}
	if err := s.St.SetSetting("warp_system_routes", strings.Join(routes, ",")); err != nil {
		if in.Enabled {
			_ = applyWarpSystemRoutes(routes, false)
			_ = applyWarpSystemRoutes(oldRoutes, true)
			if startedNow {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				_, _ = exec.CommandContext(ctx, wgQuick, "down", conf).CombinedOutput()
				cancel()
			}
		} else if wasUp {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			_, _ = exec.CommandContext(ctx, wgQuick, "up", conf).CombinedOutput()
			cancel()
			_ = applyWarpSystemRoutes(oldRoutes, true)
		}
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true, "enabled": in.Enabled})
}

// ---------- operations ----------

// backup sends a sealed copy of the database. It is always locked with a password: the file holds every customer's
// credentials, and it is about to leave the server.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Pass string }
	if !readJSON(w, r, &in) {
		return
	}
	var buf bytes.Buffer
	if len(in.Pass) < store.MinBackupPass {
		fail(w, 400, fmt.Errorf("the backup password must be at least %d characters", store.MinBackupPass))
		return
	}
	if err := s.St.BackupSealed(&buf, in.Pass); err != nil {
		fail(w, 500, err)
		return
	}
	s.Svc.Record(actorOf(r), "backup.download", s.clientIP(r))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="azad-backup-`+time.Now().Format("20060102-150405")+`.azb"`)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) restartXray(w http.ResponseWriter, r *http.Request) {
	if err := s.X.Restart(); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) restartPanel(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]bool{"ok": true})
	if s.Exit != nil {
		go func() { time.Sleep(500 * time.Millisecond); s.Exit() }()
	}
}

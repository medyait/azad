// Azad — MedyaIT · designed by Saeed

// azad: x-ui-style Xray management panel with an integrated Telegram sales bot.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"azad/internal/auth"
	"azad/internal/bot"
	"azad/internal/brand"
	"azad/internal/job"
	"azad/internal/limit"
	"azad/internal/live"
	"azad/internal/node"
	"azad/internal/notify"
	"azad/internal/release"
	"azad/internal/safelog"
	"azad/internal/service"
	"azad/internal/store"
	"azad/internal/web"
	"azad/internal/xray"
)

var version = "dev"

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	dir := env("AZAD_DIR", "/etc/azad")
	cmd := "run"
	args := []string{}
	if len(os.Args) > 1 {
		cmd, args = os.Args[1], os.Args[2:]
	}
	switch cmd {
	case "run":
		run(dir)
	case "setting":
		settingCmd(dir, args)
	case "backup":
		backupCmd(dir, args)
	case "restore":
		restoreCmd(dir, args)
	case "node":
		nodeCmd(dir, args)
	case "verify-release":
		verifyReleaseCmd(args)
	case "version", "-v", "--version":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "usage: azad [run|node|setting|backup|restore|verify-release|version]\n")
		os.Exit(2)
	}
}

// verifyReleaseCmd is what "azad update" asks before it installs anything.
func verifyReleaseCmd(args []string) {
	fs := flag.NewFlagSet("verify-release", flag.ExitOnError)
	tag := fs.String("tag", "", "release tag, such as v2.9.0")
	sums := fs.String("sums", "", "checksums.txt of the release")
	sig := fs.String("sig", "", "its signature")
	_ = fs.Parse(args)
	keys := release.Embedded()
	if len(keys) == 0 {
		fmt.Println("release signing is not set up in this build; only the checksum protects this download")
		return
	}
	read := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "release %s is not signed (%v)\n", *tag, err)
			os.Exit(1)
		}
		return b
	}
	if err := release.Verify(keys, *tag, read(*sums), read(*sig)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("signature OK")
}

func dbPath(dir string) string { return filepath.Join(dir, "azad.db") }

func mustOpen(dir string) *store.Store {
	st, err := store.Open(dbPath(dir))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	return st
}

// ensureDefaults fills missing settings. On the very first run it creates random credentials.
func ensureDefaults(st *store.Store, announce bool) {
	set := func(k, v string) {
		if st.Setting(k) == "" {
			_ = st.SetSetting(k, v)
		}
	}
	set("web_port", "2053")
	set("sub_port", "2083")
	set("sub_path", "/sub")
	set("web_base", "/"+auth.RandString(10))
	set("tg_app_path", "/app-"+auth.RandString(10))
	_ = st.SetSetting("session_secret", "") // logins were signed with it before 2.8.0; sessions are rows now
	if st.Setting("username") == "" || st.Setting("password_hash") == "" {
		u, p := auth.RandString(8), auth.RandString(14)
		_ = st.SetSetting("username", u)
		_ = st.SetSetting("password_hash", auth.HashPassword(p))
		if announce {
			fmt.Printf("FIRST RUN — panel credentials (shown once):\n  username: %s\n  password: %s\n", u, p)
		}
	}
}

func panelURL(st *store.Store) string {
	scheme := "http"
	if fileOK(st.Setting("cert_file")) && fileOK(st.Setting("key_file")) {
		scheme = "https"
	}
	host := st.Setting("server_domain")
	if host == "" {
		host = "<server-ip>"
	}
	return fmt.Sprintf("%s://%s:%s%s/", scheme, host, st.Setting("web_port"), st.Setting("web_base"))
}

func fileOK(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func run(dir string) {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetOutput(safelog.New(os.Stderr))
	st := mustOpen(dir)
	defer st.Close()
	ensureDefaults(st, true)

	bin := env("XRAY_BIN", "/usr/local/azad/bin/xray")
	xm := xray.New(st, bin, dir)
	svc := &service.Service{St: st, X: xm}
	bt := bot.New(st, svc)
	svc.Notify = bt.Send
	svc.NotifyPhoto = bt.SendPhoto
	svc.PromptPayment = bt.PromptPayment
	nt := &notify.Notifier{St: st, Admins: svc.AdminIDs, Out: notify.Sender{Send: bt.Send, SendRenew: bt.SendRenew}}
	tr := live.New(xm, 3*time.Second)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := xm.Restart(); err != nil {
		log.Printf("xray start failed (binary: %s): %v", bin, err)
	}
	go bt.Run(ctx)
	go tr.Run(ctx)
	go job.Run(ctx, st, svc, xm, bt, tr, nt, dir, version)
	lm := limit.New(xm)
	svc.Changed = func(b, a store.Client, reset bool) { nt.Changed(b, a, reset, time.Now()) }
	svc.Removed = nt.Removed
	lm.OnBlock = func(email string) { nt.Blocked(email, time.Now()) }
	go lm.Run(ctx, st)

	srv := &web.Server{St: st, Svc: svc, X: xm, Live: tr, Limits: lm, Version: version, Exit: stop}
	srv.OnLogin = func(ok, codeWrong bool, who, ip string) { nt.Login(ok, codeWrong, who, ip, time.Now()) }
	srv.Report = func() int {
		now := time.Now()
		return nt.SendReport(job.BuildReport(st, xm, tr, dir, version, now), now)
	}
	log.Printf("Azad %s by %s (designed by %s) — %s — %s", version, brand.Company, brand.Author, brand.Website, brand.SloganEN)
	if err := srv.Run(ctx); err != nil {
		log.Printf("web server: %v", err)
	}
	tr.Flush(st) // do not lose the last seconds of traffic accounting
	xm.Stop()
	time.Sleep(200 * time.Millisecond)
}

func settingCmd(dir string, args []string) {
	fs := flag.NewFlagSet("setting", flag.ExitOnError)
	show := fs.Bool("show", false, "show current panel settings")
	user := fs.String("username", "", "set admin username")
	pass := fs.String("password", "", "set admin password (min 8 chars)")
	port := fs.String("port", "", "set panel port")
	subPort := fs.String("sub-port", "", "set public subscription port")
	subAlso := fs.String("sub-port-also", "", "second port that also serves subscriptions, so old links keep working ('off' removes it)")
	subPath := fs.String("sub-path", "", "set public subscription path, e.g. /s/abc")
	base := fs.String("base", "", "set panel base path, e.g. /abc123 (use 'random' to generate)")
	domain := fs.String("domain", "", "set server domain or IP used in links")
	cert := fs.String("cert", "", "TLS certificate (fullchain) file")
	key := fs.String("key", "", "TLS private key file")
	subDomain := fs.String("sub-domain", "", "domain customers use for subscriptions and links (separate from the panel's; 'off' clears it)")
	subCert := fs.String("sub-cert", "", "TLS certificate (fullchain) of the subscription domain")
	subKey := fs.String("sub-key", "", "TLS private key of the subscription domain")
	panelAllow := fs.String("panel-allow", "", "IPs/CIDRs allowed to reach the panel port, comma separated ('off' lets everyone in again)")
	panelBind := fs.String("panel-bind", "", "address the panel listens on, e.g. 127.0.0.1 ('all' = every address)")
	no2fa := fs.Bool("no-2fa", false, "turn two-factor login off (for a lost phone and lost recovery codes)")
	token := fs.String("bot-token", "", "Telegram bot token")
	admins := fs.String("admin-ids", "", "Telegram admin IDs, comma separated")
	_ = fs.Parse(args)

	st := mustOpen(dir)
	defer st.Close()
	ensureDefaults(st, false)
	if *user != "" {
		_ = st.SetSetting("username", *user)
		_ = st.EndAllSessions()
	}
	if *pass != "" {
		if len(*pass) < 8 {
			log.Fatal("password must be at least 8 characters")
		}
		_ = st.SetSetting("password_hash", auth.HashPassword(*pass))
		_ = st.EndAllSessions() // whoever was signed in is out
	}
	if *port != "" || *subPort != "" || *subAlso != "" {
		set := map[string]string{}
		if *port != "" {
			set["web_port"] = *port
		}
		if *subPort != "" {
			set["sub_port"] = *subPort
		}
		if *subAlso == "off" {
			set["sub_port_also"] = ""
		} else if *subAlso != "" {
			set["sub_port_also"] = *subAlso
		}
		// A port the panel cannot listen on would keep it from starting at all, so it is refused here too.
		if err := web.CheckPorts(st, func(k string) string {
			if v, ok := set[k]; ok {
				return v
			}
			return st.Setting(k)
		}); err != nil {
			log.Fatalf("ports: %v", err)
		}
		for k, v := range set {
			_ = st.SetSetting(k, v)
		}
	}
	if *subPath != "" {
		b, err := web.CheckSubPath(*subPath, st.Setting("tg_app_path"))
		if err != nil {
			log.Fatalf("-sub-path: %v", err)
		}
		_ = st.SetSetting("sub_path", b)
	}
	if *base != "" {
		b := *base
		if b == "random" {
			b = auth.RandString(10)
		}
		b, err := web.CheckBasePath(b)
		if err != nil {
			log.Fatalf("-base: %v", err)
		}
		_ = st.SetSetting("web_base", b)
	}
	if *subDomain != "" {
		v := ""
		if *subDomain != "off" {
			var err error
			if v, err = web.CheckHostname(*subDomain); err != nil {
				log.Fatalf("-sub-domain: %v", err)
			}
		}
		_ = st.SetSetting("sub_domain", v)
		if v == "" { // removing the domain removes its certificate pair too, so it cannot linger on the public listener
			_ = st.SetSetting("sub_cert_file", "")
			_ = st.SetSetting("sub_key_file", "")
		}
	}
	if *panelAllow != "" {
		v := ""
		if *panelAllow != "off" {
			var err error
			if v, err = web.CheckTrustedSetting(*panelAllow); err != nil {
				log.Fatalf("-panel-allow: %v", err)
			}
		}
		_ = st.SetSetting("panel_allow", v)
	}
	if *panelBind != "" {
		v := strings.TrimSpace(*panelBind)
		if v == "all" {
			v = ""
		} else if a, err := netip.ParseAddr(v); err != nil || a.IsUnspecified() {
			log.Fatal("-panel-bind must be an IP address such as 127.0.0.1, or 'all'")
		}
		_ = st.SetSetting("panel_bind", v)
	}
	if *no2fa {
		for _, k := range []string{"totp_secret", "totp_pending", "totp_last", "totp_recovery"} {
			_ = st.SetSetting(k, "")
		}
		fmt.Println("two-factor login is off")
	}
	for k, v := range map[string]string{"sub_cert_file": *subCert, "sub_key_file": *subKey, "server_domain": *domain, "cert_file": *cert, "key_file": *key, "bot_token": *token, "bot_admin_ids": *admins} {
		if v != "" {
			_ = st.SetSetting(k, v)
		}
	}
	if *show || len(args) == 0 {
		fmt.Printf("username : %s\npanel port: %s\nsubscription port: %s\nsecond sub port  : %s\nsubscription path: %s\nbase path: %s\ndomain   : %s\nTLS      : %v\nurl      : %s\n",
			st.Setting("username"), st.Setting("web_port"), st.Setting("sub_port"), orNone(st.Setting("sub_port_also")), st.Setting("sub_path"), st.Setting("web_base"), st.Setting("server_domain"),
			fileOK(st.Setting("cert_file")) && fileOK(st.Setting("key_file")), panelURL(st))
		fmt.Printf("sub domain: %s\nsub TLS  : %v\npanel allow: %s\npanel bind : %s\n2FA      : %v\n",
			orNone(st.Setting("sub_domain")), fileOK(st.Setting("sub_cert_file")) && fileOK(st.Setting("sub_key_file")), orNone(st.Setting("panel_allow")), orNone(st.Setting("panel_bind")), st.Setting("totp_secret") != "")
	}
}

func orNone(v string) string {
	if v == "" {
		return "(none)"
	}
	return v
}

func backupCmd(dir string, args []string) {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	out := fs.String("o", "", "output file (default: ./azad-backup-DATE.db.gz, or .azb when sealed)")
	_ = fs.Parse(args)
	pass := os.Getenv("AZAD_BACKUP_PASS") // set: the file is sealed with it (AES-256-GCM)
	if *out == "" {
		*out = "azad-backup-" + time.Now().Format("20060102-150405") + map[bool]string{true: ".azb", false: ".db.gz"}[pass != ""]
	}
	st := mustOpen(dir)
	defer st.Close()
	if err := st.BackupFile(*out, pass); err != nil {
		log.Fatalf("backup failed: %v", err)
	}
	fmt.Println(*out)
}

func restoreCmd(dir string, args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	file := fs.String("f", "", "backup file (.db.gz, or .azb with the password in AZAD_BACKUP_PASS) to restore")
	check := fs.Bool("check", false, "only check the backup (nothing is changed, the service can keep running)")
	_ = fs.Parse(args)
	if *file == "" {
		log.Fatal("usage: azad restore [-check] -f FILE   (stop the service first, except with -check)")
	}
	if *check {
		r, err := store.CheckBackup(*file, os.Getenv("AZAD_BACKUP_PASS"))
		if err != nil {
			log.Fatalf("backup is NOT usable: %v", err)
		}
		fmt.Printf("backup is usable: %d inbounds, %d clients, %d plans, %d orders, %d settings\n", r.Inbounds, r.Clients, r.Plans, r.Orders, r.Settings)
		return
	}
	if err := store.Restore(dbPath(dir), *file, os.Getenv("AZAD_BACKUP_PASS")); err != nil {
		log.Fatalf("restore failed: %v", err)
	}
	fmt.Println("restored. start the service again. Everyone has to sign in again.")
}

// nodeCmd runs this machine as a node of another panel: it serves the inbounds the panel assigned to it and
// reports traffic back. It never opens a panel, a bot or a database of customers.
func nodeCmd(dir string, args []string) {
	fs := flag.NewFlagSet("node", flag.ExitOnError)
	panel := fs.String("panel", env("AZAD_NODE_PANEL", ""), "panel address with its path, e.g. https://panel.example.com:2053/k3j2h (env AZAD_NODE_PANEL)")
	token := fs.String("token", env("AZAD_NODE_TOKEN", ""), "node token shown once when the node was created (env AZAD_NODE_TOKEN)")
	insecure := fs.Bool("insecure", env("AZAD_NODE_INSECURE", "") == "1", "allow a plain http:// panel address")
	_ = fs.Parse(args)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetOutput(safelog.New(os.Stderr))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatalf("node: %v", err)
	}
	bin := env("XRAY_BIN", "/usr/local/azad/bin/xray")
	a, err := node.NewAgent(*panel, *token, dir, bin, *insecure)
	if err != nil {
		log.Fatalf("node: %v", err)
	}
	a.Version = version
	defer a.St.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("Azad node %s", version) // not the panel address: it carries the secret path
	if err := a.Run(ctx); errors.Is(err, node.ErrRestartForUpdate) {
		// the new binary is in place; a normal exit is enough, the service unit restarts it (Restart=always)
		log.Printf("node: updated, exiting so the service starts the new version")
	}
}

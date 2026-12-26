// Azad — MedyaIT · designed by Saeed

// Package store: SQLite persistence for settings, inbounds, clients, plans and orders.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB   *sql.DB
	Path string
}

type Inbound struct {
	ID          int64  `json:"id"`
	Remark      string `json:"remark"`
	Port        int    `json:"port"`
	Protocol    string `json:"protocol"` // vless | vmess | trojan
	Network     string `json:"network"`  // tcp | ws | grpc
	Security    string `json:"security"` // none | tls | reality
	Host        string `json:"host"`     // ws Host header / tls SNI
	Path        string `json:"path"`     // ws path / grpc serviceName
	RealityDest string `json:"realityDest"`
	RealitySNI  string `json:"realitySni"`
	RealityPriv string `json:"realityPrivateKey"`
	RealityPub  string `json:"realityPublicKey"`
	RealitySID  string `json:"realityShortId"`
	Fingerprint string `json:"fingerprint"`
	Enable      bool   `json:"enable"`
	NodeID      int64  `json:"nodeId"`  // 0 = this server; otherwise the node (another machine) that runs it
	Country     string `json:"country"` // two letters; only picks the flag in the customer's app. Empty on a node: the node's country
}

type Client struct {
	ID         int64  `json:"id"`
	InboundID  int64  `json:"inboundId"`
	Email      string `json:"email"`
	UUID       string `json:"uuid"`
	TotalBytes int64  `json:"totalBytes"` // 0 = unlimited
	Up         int64  `json:"up"`
	Down       int64  `json:"down"`
	Expiry     int64  `json:"expiry"` // unix seconds, 0 = never
	Enable     bool   `json:"enable"`
	SubID      string `json:"subId"`
	TgUserID   int64  `json:"tgUserId"`
	Note       string `json:"note"`
	CreatedAt  int64  `json:"createdAt"`
	IPLimit    int    `json:"ipLimit"` // max simultaneous source IPs ("devices"); 0 = unlimited

	// Shared quota. A purchase of a plan with several locations makes one client per location, all with the same
	// subscription id and Shared set. The traffic limit and the expiry are those of the customer, not of each row:
	// the used traffic of the rows is added up. The three fields below are computed when the client is read.
	Shared    bool  `json:"shared"`
	GroupUsed int64 `json:"groupUsed"` // up+down of every row of the group (0 when not shared)
	GroupSize int   `json:"groupSize"` // rows in the group (1 when not shared)
	Lead      bool  `json:"lead"`      // the first row of its group (always true when not shared); customer-level notices come from it

	// Trial marks a free test account. It is not a purchase: it cannot be renewed, sends no reminders, does not make
	// its holder an existing customer and is removed a few days after it ends.
	Trial bool `json:"trial"`
	// Paid is how many locations the customer had before the owner first changed them (0: never changed).
	Paid int `json:"-"`
}

// Used is the traffic that counts against this client's limit: its own, or the whole group's when the quota is shared.
func (c Client) Used() int64 {
	if own := c.Up + c.Down; !c.Shared || c.GroupUsed < own {
		return own
	}
	return c.GroupUsed
}

type Plan struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	TotalGB int64  `json:"totalGb"` // 0 = unlimited
	Days    int    `json:"days"`    // 0 = no expiry
	Price   int64  `json:"price"`
	Active  bool   `json:"active"`
	// InboundIDs are the locations: a purchase makes one client on each, all sharing one quota. Empty means the
	// default inbound (one client), as before locations existed.
	InboundIDs []int64 `json:"inboundIds"`
}

type Order struct {
	ID         int64  `json:"id"`
	TgUserID   int64  `json:"tgUserId"`
	TgUsername string `json:"tgUsername"`
	PlanID     int64  `json:"planId"`
	PlanName   string `json:"planName"`
	Amount     int64  `json:"amount"`
	Status     string `json:"status"`   // pending | review | processing | delivered | rejected | cancelled
	ClientID   int64  `json:"clientId"` // set for renewals up-front, for new orders after delivery
	ReceiptMsg int64  `json:"receiptMsg"`
	CreatedAt  int64  `json:"createdAt"`
}

var schema = []string{
	`CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS inbounds(
		id INTEGER PRIMARY KEY AUTOINCREMENT, remark TEXT NOT NULL DEFAULT '',
		port INTEGER NOT NULL, protocol TEXT NOT NULL, network TEXT NOT NULL DEFAULT 'tcp',
		security TEXT NOT NULL DEFAULT 'none', host TEXT NOT NULL DEFAULT '', path TEXT NOT NULL DEFAULT '',
		reality_dest TEXT NOT NULL DEFAULT '', reality_sni TEXT NOT NULL DEFAULT '',
		reality_priv TEXT NOT NULL DEFAULT '', reality_pub TEXT NOT NULL DEFAULT '',
		reality_sid TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT 'chrome', enable INTEGER NOT NULL DEFAULT 1,
		node_id INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS nodes(
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, country TEXT NOT NULL DEFAULT '',
		host TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, enable INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL DEFAULT 0, last_seen INTEGER NOT NULL DEFAULT 0, running INTEGER NOT NULL DEFAULT 0,
		xray_ver TEXT NOT NULL DEFAULT '', agent_ver TEXT NOT NULL DEFAULT '', last_error TEXT NOT NULL DEFAULT '',
		stats_seq INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS clients(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		inbound_id INTEGER NOT NULL, -- 0: on no inbound (see places.go)
		email TEXT NOT NULL UNIQUE, uuid TEXT NOT NULL,
		total_bytes INTEGER NOT NULL DEFAULT 0, up INTEGER NOT NULL DEFAULT 0, down INTEGER NOT NULL DEFAULT 0,
		expiry INTEGER NOT NULL DEFAULT 0, enable INTEGER NOT NULL DEFAULT 1, sub_id TEXT NOT NULL,
		tg_user_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS sub_agents(
		sub_id TEXT NOT NULL, ip TEXT NOT NULL, ua TEXT NOT NULL DEFAULT '', seen INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(sub_id, ip))`,
	`CREATE TABLE IF NOT EXISTS notices(
		client_id INTEGER NOT NULL, kind TEXT NOT NULL, stamp TEXT NOT NULL DEFAULT '', sent INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(client_id, kind))`,
	`CREATE INDEX IF NOT EXISTS idx_clients_sub ON clients(sub_id)`,
	`CREATE INDEX IF NOT EXISTS idx_clients_tg ON clients(tg_user_id)`,
	`CREATE TABLE IF NOT EXISTS plans(
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, total_gb INTEGER NOT NULL DEFAULT 0,
		days INTEGER NOT NULL DEFAULT 30, price INTEGER NOT NULL DEFAULT 0, active INTEGER NOT NULL DEFAULT 1)`,
	`CREATE TABLE IF NOT EXISTS orders(
		id INTEGER PRIMARY KEY AUTOINCREMENT, tg_user_id INTEGER NOT NULL, tg_username TEXT NOT NULL DEFAULT '',
		plan_id INTEGER NOT NULL, plan_name TEXT NOT NULL DEFAULT '', amount INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL, client_id INTEGER NOT NULL DEFAULT 0, receipt_msg INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS support_tickets(
		id INTEGER PRIMARY KEY AUTOINCREMENT, tg_user_id INTEGER NOT NULL,
		username TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open',
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS idx_support_user_status ON support_tickets(tg_user_id,status)`,
	`CREATE TABLE IF NOT EXISTS staff(
		id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL, perms TEXT NOT NULL DEFAULT '', tg_user_id INTEGER NOT NULL DEFAULT 0,
		enable INTEGER NOT NULL DEFAULT 1, token_ver INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL DEFAULT 0, last_login INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS audit(
		id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER NOT NULL, actor TEXT NOT NULL,
		action TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS sni_reports(
		id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER NOT NULL, staff TEXT NOT NULL, isp TEXT NOT NULL DEFAULT '',
		domain TEXT NOT NULL, ok_n INTEGER NOT NULL DEFAULT 0, fail_n INTEGER NOT NULL DEFAULT 0, rtt_med INTEGER NOT NULL DEFAULT 0,
		scan_ok INTEGER NOT NULL DEFAULT -1, scan_note TEXT NOT NULL DEFAULT '')`,
	`CREATE INDEX IF NOT EXISTS idx_sni_domain ON sni_reports(domain)`,
	`CREATE TABLE IF NOT EXISTS sni_dismissed(domain TEXT PRIMARY KEY, at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS sni_links(
		id INTEGER PRIMARY KEY AUTOINCREMENT, token TEXT NOT NULL UNIQUE, label TEXT NOT NULL, domains TEXT NOT NULL,
		created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, revoked INTEGER NOT NULL DEFAULT 0,
		runs INTEGER NOT NULL DEFAULT 0, last_at INTEGER NOT NULL DEFAULT 0)`,
	`CREATE TABLE IF NOT EXISTS sessions(
		id TEXT PRIMARY KEY, who TEXT NOT NULL, created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL,
		sudo_until INTEGER NOT NULL DEFAULT 0, ip TEXT NOT NULL DEFAULT '')`,
}

// MaxTraffic is the largest usage counter that is kept, and the largest single step added to one: 1 PiB. No customer
// gets there. It exists because the counters are added up: without a ceiling, numbers sent by a broken or hostile
// node overflow, SQLite turns them into floating point, and every query that reads the clients fails.
const MaxTraffic = int64(1) << 50

func clampTraffic(n int64) int64 { return min(max(n, 0), MaxTraffic) }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)" // a deleted customer is gone from the file too
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // never run a query while iterating rows
	for _, q := range append(append([]string{}, schema...), sellerSchema...) {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate: %w", err)
		}
	}
	// Additive migration: preserve existing inbound records and client relationships.
	if err := ensureColumn(db, "inbounds", "fingerprint", "TEXT NOT NULL DEFAULT 'chrome'"); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate fingerprint: %w", err)
	}
	if err := ensureColumn(db, "clients", "ip_limit", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate ip_limit: %w", err)
	}
	if err := ensureColumn(db, "clients", "trial", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		db.Close()
		return nil, err
	}
	// who has had a test account; the row outlives the account, so nobody gets a second one
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS trials(tg_user_id INTEGER PRIMARY KEY, client_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL)"); err != nil {
		db.Close()
		return nil, err
	}
	for _, c := range [][2]string{{"link_id", "INTEGER NOT NULL DEFAULT 0"}, {"asn", "INTEGER NOT NULL DEFAULT 0"}, {"foreign_ip", "INTEGER NOT NULL DEFAULT 0"}} {
		if err := ensureColumn(db, "sni_reports", c[0], c[1]); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate sni_reports.%s: %w", c[0], err)
		}
	}
	for _, c := range [][3]string{{"clients", "shared", "INTEGER NOT NULL DEFAULT 0"}, {"plans", "inbound_ids", "TEXT NOT NULL DEFAULT ''"},
		{"nodes", "health", "TEXT NOT NULL DEFAULT ''"}, {"nodes", "update_to", "TEXT NOT NULL DEFAULT ''"},
		{"nodes", "update_id", "INTEGER NOT NULL DEFAULT 0"}, {"nodes", "update_state", "TEXT NOT NULL DEFAULT ''"},
		{"nodes", "update_err", "TEXT NOT NULL DEFAULT ''"},
		{"nodes", "drain", "INTEGER NOT NULL DEFAULT 0"}, {"nodes", "update_kind", "TEXT NOT NULL DEFAULT ''"},
		{"nodes", "down_since", "INTEGER NOT NULL DEFAULT 0"}, {"nodes", "down_told", "INTEGER NOT NULL DEFAULT 0"},
		{"orders", "seller_id", "INTEGER NOT NULL DEFAULT 0"}, {"clients", "seller_id", "INTEGER NOT NULL DEFAULT 0"},
		{"clients", "paid", "INTEGER NOT NULL DEFAULT 0"}} {
		if err := ensureColumn(db, c[0], c[1], c[2]); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate %s.%s: %w", c[0], c[1], err)
		}
	}
	if err := migrateInboundsPerNode(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate nodes: %w", err)
	}
	if err := detachClients(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate clients: %w", err)
	}
	if err := dropStaffOrdersRight(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate staff: %w", err)
	}
	// Heal counters an earlier version let overflow, so one bad row cannot keep the panel down.
	for _, c := range []string{"up", "down"} {
		if _, err := db.Exec("UPDATE clients SET "+c+"=CASE WHEN "+c+"<0 THEN 0 ELSE ? END WHERE typeof("+c+")<>'integer' OR "+c+"<0 OR "+c+">?", MaxTraffic, MaxTraffic); err != nil {
			db.Close()
			return nil, fmt.Errorf("repair traffic counters: %w", err)
		}
	}
	_ = os.Chmod(path, 0o600)
	return &Store{DB: db, Path: path}, nil
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func (s *Store) Close() error { return s.DB.Close() }

// ---------- support ----------

// OpenSupport returns the user's current open ticket or creates one.
func (s *Store) OpenSupport(tg int64, username string) (int64, error) {
	var id int64
	err := s.DB.QueryRow("SELECT id FROM support_tickets WHERE tg_user_id=? AND status='open' ORDER BY id DESC LIMIT 1", tg).Scan(&id)
	if err == nil {
		_, _ = s.DB.Exec("UPDATE support_tickets SET username=?,updated_at=? WHERE id=?", username, time.Now().Unix(), id)
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	now := time.Now().Unix()
	res, err := s.DB.Exec("INSERT INTO support_tickets(tg_user_id,username,status,created_at,updated_at) VALUES(?,?,'open',?,?)", tg, username, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) OpenSupportForUser(tg int64) (id int64, err error) {
	err = s.DB.QueryRow("SELECT id FROM support_tickets WHERE tg_user_id=? AND status='open' ORDER BY id DESC LIMIT 1", tg).Scan(&id)
	return
}

func (s *Store) SupportTicket(id int64) (tg int64, status string, err error) {
	err = s.DB.QueryRow("SELECT tg_user_id,status FROM support_tickets WHERE id=?", id).Scan(&tg, &status)
	return
}

func (s *Store) CloseSupport(id int64) error {
	res, err := s.DB.Exec("UPDATE support_tickets SET status='closed',updated_at=? WHERE id=? AND status='open'", time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("open support ticket not found")
	}
	return nil
}

// ---------- settings ----------

func (s *Store) Setting(key string) string {
	var v string
	_ = s.DB.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&v)
	return v
}

func fileThere(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// PublicCert is the certificate customers meet: the one on the subscription listener and on TLS inbounds. It
// is the pair set for the subscription domain when a subscription domain is set and both files exist,
// otherwise the panel's own pair, so a panel with a single domain behaves as it always did (and a pair left
// behind after the subscription domain was removed is not served for the panel's domain). Both are "" when
// there is no certificate.
func (s *Store) PublicCert() (cert, key string) {
	if strings.TrimSpace(s.Setting("sub_domain")) != "" {
		c, k := s.Setting("sub_cert_file"), s.Setting("sub_key_file")
		if fileThere(c) && fileThere(k) {
			return c, k
		}
	}
	c, k := s.Setting("cert_file"), s.Setting("key_file")
	if fileThere(c) && fileThere(k) {
		return c, k
	}
	return "", ""
}

func (s *Store) SettingInt(key string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s.Setting(key)))
	if err != nil {
		return def
	}
	return n
}

func (s *Store) SetSetting(key, val string) error {
	_, err := s.DB.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, val)
	return err
}

func (s *Store) AllSettings() (map[string]string, error) {
	rows, err := s.DB.Query("SELECT key,value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// ---------- inbounds ----------

type scanner interface{ Scan(...any) error }

const inboundCols = "id,remark,port,protocol,network,security,host,path,reality_dest,reality_sni,reality_priv,reality_pub,reality_sid,fingerprint,enable,node_id,country"

func scanInbound(sc scanner) (Inbound, error) {
	var i Inbound
	err := sc.Scan(&i.ID, &i.Remark, &i.Port, &i.Protocol, &i.Network, &i.Security, &i.Host, &i.Path,
		&i.RealityDest, &i.RealitySNI, &i.RealityPriv, &i.RealityPub, &i.RealitySID, &i.Fingerprint, &i.Enable, &i.NodeID, &i.Country)
	return i, err
}

func (s *Store) Inbounds() ([]Inbound, error) {
	rows, err := s.DB.Query("SELECT " + inboundCols + " FROM inbounds ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Inbound{}
	for rows.Next() {
		i, err := scanInbound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Store) Inbound(id int64) (Inbound, error) {
	return scanInbound(s.DB.QueryRow("SELECT "+inboundCols+" FROM inbounds WHERE id=?", id))
}

func (s *Store) SaveInbound(i *Inbound) error {
	if i.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO inbounds(remark,port,protocol,network,security,host,path,reality_dest,reality_sni,reality_priv,reality_pub,reality_sid,fingerprint,enable,node_id,country)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, i.Remark, i.Port, i.Protocol, i.Network, i.Security, i.Host, i.Path,
			i.RealityDest, i.RealitySNI, i.RealityPriv, i.RealityPub, i.RealitySID, i.Fingerprint, i.Enable, i.NodeID, i.Country)
		if err != nil {
			return err
		}
		i.ID, _ = res.LastInsertId()
		return nil
	}
	// node_id is not updated: moving an inbound to another machine means making a new one.
	res, err := s.DB.Exec(`UPDATE inbounds SET remark=?,port=?,protocol=?,network=?,security=?,host=?,path=?,reality_dest=?,reality_sni=?,reality_priv=?,reality_pub=?,reality_sid=?,fingerprint=?,enable=?,country=? WHERE id=?`,
		i.Remark, i.Port, i.Protocol, i.Network, i.Security, i.Host, i.Path, i.RealityDest, i.RealitySNI,
		i.RealityPriv, i.RealityPub, i.RealitySID, i.Fingerprint, i.Enable, i.Country, i.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("inbound not found")
	}
	return nil
}

func (s *Store) DeleteInbound(id int64) error {
	var clients int
	if err := s.DB.QueryRow("SELECT count(*) FROM clients WHERE inbound_id=?", id).Scan(&clients); err != nil {
		return err
	}
	if clients > 0 {
		return fmt.Errorf("cannot delete inbound %d: %d client(s) are attached; move or remove clients first", id, clients)
	}
	res, err := s.DB.Exec("DELETE FROM inbounds WHERE id=?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("inbound not found")
	}
	return nil
}

// ---------- clients ----------

const clientCols = "id,inbound_id,email,uuid,total_bytes,up,down,expiry,enable,sub_id,tg_user_id,note,created_at,ip_limit,shared," +
	"CASE WHEN shared=1 THEN COALESCE((SELECT SUM(g.up+g.down) FROM clients g WHERE g.shared=1 AND g.sub_id=clients.sub_id),0) ELSE 0 END," +
	"CASE WHEN shared=1 THEN (SELECT COUNT(*) FROM clients g WHERE g.shared=1 AND g.sub_id=clients.sub_id) ELSE 1 END," +
	"CASE WHEN shared=1 AND id>(SELECT MIN(g.id) FROM clients g WHERE g.shared=1 AND g.sub_id=clients.sub_id) THEN 0 ELSE 1 END,trial,paid"

func scanClient(sc scanner) (Client, error) {
	var c Client
	err := sc.Scan(&c.ID, &c.InboundID, &c.Email, &c.UUID, &c.TotalBytes, &c.Up, &c.Down, &c.Expiry, &c.Enable,
		&c.SubID, &c.TgUserID, &c.Note, &c.CreatedAt, &c.IPLimit, &c.Shared, &c.GroupUsed, &c.GroupSize, &c.Lead, &c.Trial, &c.Paid)
	return c, err
}

// Clients lists clients; where must be a trusted constant SQL fragment.
func (s *Store) Clients(where string, args ...any) ([]Client, error) {
	q := "SELECT " + clientCols + " FROM clients"
	if where != "" {
		q += " WHERE " + where
	}
	rows, err := s.DB.Query(q+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Client{}
	for rows.Next() {
		c, err := scanClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Client(id int64) (Client, error) {
	return scanClient(s.DB.QueryRow("SELECT "+clientCols+" FROM clients WHERE id=?", id))
}

// EmailsTaken returns every account name, in lower case.
func (s *Store) EmailsTaken() (map[string]bool, error) {
	rows, err := s.DB.Query("SELECT email FROM clients")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out[strings.ToLower(e)] = true
	}
	return out, rows.Err()
}

// EmailTaken reports whether another client already has this name. Xray compares names without regard to case and
// refuses a config with two that only differ in it, so the panel must not accept them either.
func (s *Store) EmailTaken(email string, self int64) (bool, error) {
	rows, err := s.DB.Query("SELECT id,email FROM clients")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	want := strings.ToLower(email)
	for rows.Next() {
		var id int64
		var e string
		if err := rows.Scan(&id, &e); err != nil {
			return false, err
		}
		if id != self && strings.ToLower(e) == want {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) InsertClient(c *Client) error {
	res, err := s.DB.Exec(`INSERT INTO clients(inbound_id,email,uuid,total_bytes,up,down,expiry,enable,sub_id,tg_user_id,note,created_at,ip_limit,shared,trial)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, c.InboundID, c.Email, c.UUID, c.TotalBytes, c.Up, c.Down, c.Expiry, c.Enable,
		c.SubID, c.TgUserID, c.Note, c.CreatedAt, c.IPLimit, c.Shared, c.Trial)
	if err != nil {
		return err
	}
	c.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) SaveClient(c Client) error {
	// inbound_id is not written here: only the places code moves a row, so a copy read earlier cannot undo a move
	_, err := s.DB.Exec(`UPDATE clients SET total_bytes=?,up=?,down=?,expiry=?,enable=?,sub_id=?,tg_user_id=?,note=?,ip_limit=?,shared=? WHERE id=?`,
		c.TotalBytes, c.Up, c.Down, c.Expiry, c.Enable, c.SubID, c.TgUserID, c.Note, c.IPLimit, c.Shared, c.ID)
	return err
}

func (s *Store) DeleteClient(id int64) error {
	_, err := s.DB.Exec("DELETE FROM clients WHERE id=?", id)
	if err == nil {
		s.ClearNotices(id)
	}
	return err
}

func (s *Store) AddUsage(email string, up, down int64) error {
	_, err := s.DB.Exec("UPDATE clients SET up=MIN(up+?,?), down=MIN(down+?,?) WHERE email=?", clampTraffic(up), MaxTraffic, clampTraffic(down), MaxTraffic, email)
	return err
}

// ---------- notices (what the bot has already told a user) ----------

// NoticeSent reports whether a notice of this kind was already sent for the same stamp.
// The stamp ties it to one situation (for example the expiry date it warned about), so a renewal
// that moves the expiry makes the next warning fire again.
func (s *Store) NoticeSent(clientID int64, kind, stamp string) bool {
	var got string
	err := s.DB.QueryRow("SELECT stamp FROM notices WHERE client_id=? AND kind=?", clientID, kind).Scan(&got)
	return err == nil && got == stamp
}

// NoticeAt returns when a notice of this kind was last sent (0 = never).
func (s *Store) NoticeAt(clientID int64, kind string) int64 {
	var at int64
	_ = s.DB.QueryRow("SELECT sent FROM notices WHERE client_id=? AND kind=?", clientID, kind).Scan(&at)
	return at
}

func (s *Store) MarkNotice(clientID int64, kind, stamp string, now int64) {
	_, _ = s.DB.Exec(`INSERT INTO notices(client_id,kind,stamp,sent) VALUES(?,?,?,?)
		ON CONFLICT(client_id,kind) DO UPDATE SET stamp=excluded.stamp, sent=excluded.sent`, clientID, kind, stamp, now)
}

// ClearNotices forgets everything sent for a client. Call it when usage is reset or the service is renewed.
func (s *Store) ClearNotices(clientID int64) {
	_, _ = s.DB.Exec("DELETE FROM notices WHERE client_id=?", clientID)
}

// ClearNotice forgets one kind of notice for a client (the quota warning applies again after a reset or a raised quota).
func (s *Store) ClearNotice(clientID int64, kind string) {
	_, _ = s.DB.Exec("DELETE FROM notices WHERE client_id=? AND kind=?", clientID, kind)
}

// ---------- subscription fetches (which app asked, from which IP) ----------

// SubAgent is the last subscription download from one IP for one subscription id.
type SubAgent struct {
	IP   string `json:"ip"`
	UA   string `json:"ua"`
	Seen int64  `json:"seen"`
}

// NoteSubFetch remembers the User-Agent of a subscription download. It is the only place a
// client app identifies itself: the proxy protocols carry no device or app name.
func (s *Store) NoteSubFetch(subID, ip, ua string, now int64) {
	if len(ua) > 160 {
		ua = ua[:160]
	}
	_, _ = s.DB.Exec(`INSERT INTO sub_agents(sub_id,ip,ua,seen) VALUES(?,?,?,?)
		ON CONFLICT(sub_id,ip) DO UPDATE SET ua=excluded.ua, seen=excluded.seen`, subID, ip, ua, now)
	_, _ = s.DB.Exec("DELETE FROM sub_agents WHERE seen<?", now-60*86400)
}

// RotateSubID gives every client that shares oldID the subscription id newID and forgets the downloads
// recorded for the old one. It returns how many clients changed (0 when oldID is unknown).
func (s *Store) RotateSubID(oldID, newID string) (int64, error) {
	if oldID == "" || newID == "" || oldID == newID {
		return 0, errors.New("invalid subscription id")
	}
	res, err := s.DB.Exec("UPDATE clients SET sub_id=? WHERE sub_id=?", newID, oldID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	_, _ = s.DB.Exec("DELETE FROM sub_agents WHERE sub_id=?", oldID)
	return n, nil
}

// SubAgents returns the recorded downloads for a subscription id, newest first.
func (s *Store) SubAgents(subID string) ([]SubAgent, error) {
	rows, err := s.DB.Query("SELECT ip,ua,seen FROM sub_agents WHERE sub_id=? ORDER BY seen DESC", subID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubAgent{}
	for rows.Next() {
		var a SubAgent
		if err := rows.Scan(&a.IP, &a.UA, &a.Seen); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- plans ----------

func (s *Store) Plans(onlyActive bool) ([]Plan, error) {
	q := "SELECT id,name,total_gb,days,price,active,inbound_ids FROM plans"
	if onlyActive {
		q += " WHERE active=1"
	}
	rows, err := s.DB.Query(q + " ORDER BY price, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		var ids string
		if err := rows.Scan(&p.ID, &p.Name, &p.TotalGB, &p.Days, &p.Price, &p.Active, &ids); err != nil {
			return nil, err
		}
		p.InboundIDs = parseIDs(ids)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Plan(id int64) (Plan, error) {
	var p Plan
	var ids string
	err := s.DB.QueryRow("SELECT id,name,total_gb,days,price,active,inbound_ids FROM plans WHERE id=?", id).
		Scan(&p.ID, &p.Name, &p.TotalGB, &p.Days, &p.Price, &p.Active, &ids)
	p.InboundIDs = parseIDs(ids)
	return p, err
}

// parseIDs reads the comma-separated list stored in plans.inbound_ids. Bad entries are dropped.
func parseIDs(s string) []int64 {
	out := []int64{}
	for _, f := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(f), 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func joinIDs(a []int64) string {
	var b []string
	for _, n := range a {
		b = append(b, strconv.FormatInt(n, 10))
	}
	return strings.Join(b, ",")
}

func (s *Store) SavePlan(p *Plan) error {
	if p.ID == 0 {
		res, err := s.DB.Exec("INSERT INTO plans(name,total_gb,days,price,active,inbound_ids) VALUES(?,?,?,?,?,?)", p.Name, p.TotalGB, p.Days, p.Price, p.Active, joinIDs(p.InboundIDs))
		if err != nil {
			return err
		}
		p.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec("UPDATE plans SET name=?,total_gb=?,days=?,price=?,active=?,inbound_ids=? WHERE id=?", p.Name, p.TotalGB, p.Days, p.Price, p.Active, joinIDs(p.InboundIDs), p.ID)
	return err
}

func (s *Store) DeletePlan(id int64) error {
	_, err := s.DB.Exec("DELETE FROM plans WHERE id=?", id)
	return err
}

// ---------- orders ----------

const orderCols = "id,tg_user_id,tg_username,plan_id,plan_name,amount,status,client_id,receipt_msg,created_at"

func scanOrder(sc scanner) (Order, error) {
	var o Order
	err := sc.Scan(&o.ID, &o.TgUserID, &o.TgUsername, &o.PlanID, &o.PlanName, &o.Amount, &o.Status, &o.ClientID, &o.ReceiptMsg, &o.CreatedAt)
	return o, err
}

func (s *Store) InsertOrder(o *Order) error {
	o.CreatedAt = time.Now().Unix()
	res, err := s.DB.Exec(`INSERT INTO orders(tg_user_id,tg_username,plan_id,plan_name,amount,status,client_id,receipt_msg,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, o.TgUserID, o.TgUsername, o.PlanID, o.PlanName, o.Amount, o.Status, o.ClientID, o.ReceiptMsg, o.CreatedAt)
	if err != nil {
		return err
	}
	o.ID, _ = res.LastInsertId()
	// The seller is fixed when the order is made: who brought the customer at that moment gets the sale.
	if v, err := s.SellerOfCustomer(o.TgUserID); err == nil {
		if _, err := s.DB.Exec("UPDATE orders SET seller_id=? WHERE id=?", v.ID, o.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Order(id int64) (Order, error) {
	return scanOrder(s.DB.QueryRow("SELECT "+orderCols+" FROM orders WHERE id=?", id))
}

func (s *Store) Orders(limit int) ([]Order, error) {
	rows, err := s.DB.Query("SELECT "+orderCols+" FROM orders ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// OrdersFor returns one user's newest orders.
func (s *Store) OrdersFor(tg int64, limit int) ([]Order, error) {
	rows, err := s.DB.Query("SELECT "+orderCols+" FROM orders WHERE tg_user_id=? ORDER BY id DESC LIMIT ?", tg, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LatestPendingOrder returns the user's newest order still waiting for a receipt.
func (s *Store) LatestPendingOrder(tg int64) (Order, error) {
	return scanOrder(s.DB.QueryRow("SELECT "+orderCols+" FROM orders WHERE tg_user_id=? AND status='pending' ORDER BY id DESC LIMIT 1", tg))
}

// CancelPending cancels all of a user's orders that are still waiting for a receipt.
func (s *Store) CancelPending(tg int64) error {
	_, err := s.DB.Exec("UPDATE orders SET status='cancelled' WHERE tg_user_id=? AND status='pending'", tg)
	return err
}

// Transition atomically moves an order from one of the given states to a new one.
// It reports whether a row was changed, which makes approvals idempotent.
func (s *Store) Transition(id int64, from []string, to string) (bool, error) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(from)), ",")
	args := []any{to, id}
	for _, f := range from {
		args = append(args, f)
	}
	res, err := s.DB.Exec("UPDATE orders SET status=? WHERE id=? AND status IN ("+ph+")", args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// OrdersSince counts the orders a user made after a moment, whatever became of them.
func (s *Store) OrdersSince(tg, since int64) (n int, err error) {
	err = s.DB.QueryRow("SELECT count(*) FROM orders WHERE tg_user_id=? AND created_at>?", tg, since).Scan(&n)
	return n, err
}

// DropStaleOrders deletes orders that were cancelled before a receipt came in and are older than the moment given.
func (s *Store) DropStaleOrders(before int64) {
	_, _ = s.DB.Exec("DELETE FROM orders WHERE status='cancelled' AND receipt_msg=0 AND created_at<?", before)
}

func (s *Store) SetReceipt(id, msg int64) error {
	_, err := s.DB.Exec("UPDATE orders SET receipt_msg=?, status='review' WHERE id=? AND status='pending'", msg, id)
	return err
}

func (s *Store) FinishOrder(id, clientID int64) error {
	_, err := s.DB.Exec("UPDATE orders SET client_id=?, status='delivered' WHERE id=?", clientID, id)
	return err
}

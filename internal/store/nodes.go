package store

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// A node is another machine that runs Xray for inbounds assigned to it. The panel keeps the truth (inbounds,
// clients, usage); the node's agent pulls what it should serve and reports traffic and health.

type Node struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Country   string `json:"country"` // ISO 3166 alpha-2, upper case, may be empty
	Host      string `json:"host"`    // address customers connect to (domain or IP)
	Enable    bool   `json:"enable"`
	CreatedAt int64  `json:"createdAt"`
	LastSeen  int64  `json:"lastSeen"`
	Running   bool   `json:"running"`
	XrayVer   string `json:"xrayVersion"`
	AgentVer  string `json:"agentVersion"`
	LastError string `json:"lastError"`
	StatsSeq  int64  `json:"-"`
	Health    string `json:"-"` // the agent's last system report, raw JSON; the web layer reads it
	// The update the owner asked for: UpdateTo is the version the agent must install while it is pending (empty
	// otherwise); UpdateID names the request so a second press is told apart from the first; UpdateState is
	// "", "pending", "downloading", "installing", "done" or "failed" with UpdateErr as the reason.
	UpdateTo    string `json:"updateTo"`
	UpdateID    int64  `json:"updateId"`
	UpdateState string `json:"updateState"`
	UpdateErr   string `json:"updateError"`
	UpdateKind  string `json:"updateKind"` // what UpdateTo names: "" the agent, "xray" the core
	// Drain takes a node out of sales: its customers keep working and can renew, nothing new is sold on it.
	Drain bool `json:"drain"`
	// DownSince and DownTold remember an outage between two looks of the watcher, so it is told once.
	DownSince  int64 `json:"-"`
	DownTold   bool  `json:"-"`
	Inbounds   int   `json:"inbounds"` // counts, filled by NodeList
	Clients    int   `json:"clients"`
	Active     int   `json:"active"`     // clients that can connect today, filled by NodeList
	LastExpiry int64 `json:"lastExpiry"` // the latest end date among them; 0 = one of them never ends, or none
}

const nodeCols = "id,name,country,host,enable,created_at,last_seen,running,xray_ver,agent_ver,last_error,stats_seq,health,update_to,update_id,update_state,update_err,update_kind,drain,down_since,down_told"

func scanNode(sc scanner, extra ...any) (Node, error) {
	var n Node
	dst := append([]any{&n.ID, &n.Name, &n.Country, &n.Host, &n.Enable, &n.CreatedAt, &n.LastSeen, &n.Running,
		&n.XrayVer, &n.AgentVer, &n.LastError, &n.StatsSeq, &n.Health, &n.UpdateTo, &n.UpdateID, &n.UpdateState, &n.UpdateErr,
		&n.UpdateKind, &n.Drain, &n.DownSince, &n.DownTold}, extra...)
	err := sc.Scan(dst...)
	return n, err
}

// TokenHash is how a node token is stored: the token is a long random secret, so a plain hash is enough.
func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (s *Store) NodeList() ([]Node, error) {
	rows, err := s.DB.Query("SELECT " + nodeCols + " FROM nodes ORDER BY id")
	if err != nil {
		return nil, err
	}
	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for k := range out {
		_ = s.DB.QueryRow("SELECT count(*) FROM inbounds WHERE node_id=?", out[k].ID).Scan(&out[k].Inbounds)
		_ = s.DB.QueryRow("SELECT count(*) FROM clients WHERE inbound_id IN (SELECT id FROM inbounds WHERE node_id=?)", out[k].ID).Scan(&out[k].Clients)
		var forever int
		_ = s.DB.QueryRow(`SELECT count(*), COALESCE(sum(expiry=0),0), COALESCE(max(expiry),0) FROM clients
			WHERE enable=1 AND (expiry=0 OR expiry>?) AND (total_bytes=0 OR up+down<total_bytes)
			AND inbound_id IN (SELECT id FROM inbounds WHERE node_id=?)`, time.Now().Unix(), out[k].ID).Scan(&out[k].Active, &forever, &out[k].LastExpiry)
		if forever > 0 {
			out[k].LastExpiry = 0
		}
	}
	if out == nil {
		out = []Node{}
	}
	return out, nil
}

func (s *Store) Node(id int64) (Node, error) {
	return scanNode(s.DB.QueryRow("SELECT "+nodeCols+" FROM nodes WHERE id=?", id))
}

// NodeByToken finds the node a bearer token belongs to. A disabled node is still found (the caller decides
// what a disabled node may do), so its agent can be told to stop serving instead of just failing.
func (s *Store) NodeByToken(token string) (Node, error) {
	if len(token) < 32 {
		return Node{}, sql.ErrNoRows
	}
	want := TokenHash(token)
	rows, err := s.DB.Query("SELECT " + nodeCols + ",token_hash FROM nodes")
	if err != nil {
		return Node{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var h string
		n, err := scanNode(rows, &h)
		if err != nil {
			return Node{}, err
		}
		if subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
			return n, nil
		}
	}
	return Node{}, sql.ErrNoRows
}

func (s *Store) InsertNode(n *Node, token string) error {
	res, err := s.DB.Exec("INSERT INTO nodes(name,country,host,token_hash,enable,created_at) VALUES(?,?,?,?,?,?)",
		n.Name, n.Country, n.Host, TokenHash(token), n.Enable, n.CreatedAt)
	if err != nil {
		return err
	}
	n.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) SaveNode(n Node) error {
	res, err := s.DB.Exec("UPDATE nodes SET name=?,country=?,host=?,enable=?,drain=? WHERE id=?", n.Name, n.Country, n.Host, n.Enable, n.Drain, n.ID)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return errors.New("node not found")
	}
	return nil
}

// SetNodeToken replaces the secret; the agent that used the old one stops being accepted at once.
func (s *Store) SetNodeToken(id int64, token string) error {
	res, err := s.DB.Exec("UPDATE nodes SET token_hash=?, stats_seq=stats_seq WHERE id=?", TokenHash(token), id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return errors.New("node not found")
	}
	return nil
}

// DeleteNode refuses while inbounds are still assigned: they carry customers.
func (s *Store) DeleteNode(id int64) error {
	var n int
	if err := s.DB.QueryRow("SELECT count(*) FROM inbounds WHERE node_id=?", id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%d inbound(s) still run on this node; delete or move them first", n)
	}
	res, err := s.DB.Exec("DELETE FROM nodes WHERE id=?", id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return errors.New("node not found")
	}
	return nil
}

// NoteNodeSeen records that the agent is alive; the health fields are only replaced when given.
func (s *Store) NoteNodeSeen(id, now int64) {
	_, _ = s.DB.Exec("UPDATE nodes SET last_seen=? WHERE id=?", now, id)
}

// NoteNodeHealth stores what an agent reported. health is the system report as JSON ("" keeps the last one).
func (s *Store) NoteNodeHealth(id int64, running bool, xrayVer, agentVer, lastErr, health string, now int64) {
	if len(lastErr) > 300 {
		lastErr = lastErr[:300]
	}
	if health == "" {
		_, _ = s.DB.Exec("UPDATE nodes SET last_seen=?,running=?,xray_ver=?,agent_ver=?,last_error=? WHERE id=?",
			now, running, xrayVer, agentVer, lastErr, id)
		return
	}
	_, _ = s.DB.Exec("UPDATE nodes SET last_seen=?,running=?,xray_ver=?,agent_ver=?,last_error=?,health=? WHERE id=?",
		now, running, xrayVer, agentVer, lastErr, health, id)
}

// AskNodeUpdate records the owner's request: the node must install version `to` of the agent (kind "") or of
// Xray (kind "xray").
func (s *Store) AskNodeUpdate(id int64, kind, to string, reqID int64) error {
	res, err := s.DB.Exec("UPDATE nodes SET update_to=?,update_kind=?,update_id=?,update_state='pending',update_err='' WHERE id=?", to, kind, reqID, id)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return errors.New("node not found")
	}
	return nil
}

// SetNodeDown stores what the watcher knows about a running outage (0, false ends it).
func (s *Store) SetNodeDown(id, since int64, told bool) {
	_, _ = s.DB.Exec("UPDATE nodes SET down_since=?,down_told=? WHERE id=?", since, told, id)
}

// NoteNodeUpdate moves a pending request along ("downloading", "installing") for the request with this id.
func (s *Store) NoteNodeUpdate(id, reqID int64, state string) {
	_, _ = s.DB.Exec("UPDATE nodes SET update_state=? WHERE id=? AND update_id=? AND update_to<>''", state, id, reqID)
}

// FinishNodeUpdate ends a pending request: "done" (the agent runs the wanted version) or "failed" with a reason.
// The request is cleared so the agent is not told again; pressing the button makes a new one.
func (s *Store) FinishNodeUpdate(id int64, state, reason string) {
	if len(reason) > 300 {
		reason = reason[:300]
	}
	_, _ = s.DB.Exec("UPDATE nodes SET update_to='',update_state=?,update_err=? WHERE id=? AND update_to<>''", state, reason, id)
}

// ApplyNodeStats adds one batch of traffic from a node, once. Batches are numbered by the agent: the next
// batch has seq = last applied + 1, a batch that was already applied (its answer was lost) is acknowledged
// without being added again, and anything else is refused so a gap is never papered over. Traffic is only
// credited to clients that live on this node's inbounds. It returns the last applied number.
func (s *Store) ApplyNodeStats(nodeID, seq int64, deltas map[string][2]int64) (last int64, applied bool, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow("SELECT stats_seq FROM nodes WHERE id=?", nodeID).Scan(&last); err != nil {
		return 0, false, err
	}
	if seq <= last {
		return last, false, nil
	}
	if seq != last+1 {
		return last, false, fmt.Errorf("batch %d does not follow %d", seq, last)
	}
	for email, d := range deltas {
		if d[0] < 0 || d[1] < 0 || d[0] > MaxTraffic || d[1] > MaxTraffic {
			continue // not a number a real machine can report
		}
		if _, err := tx.Exec(`UPDATE clients SET up=MIN(up+?,`+fmt.Sprint(MaxTraffic)+`), down=MIN(down+?,`+fmt.Sprint(MaxTraffic)+`) WHERE email=? AND inbound_id IN (SELECT id FROM inbounds WHERE node_id=?)`,
			d[0], d[1], email, nodeID); err != nil {
			return last, false, err
		}
	}
	if _, err := tx.Exec("UPDATE nodes SET stats_seq=? WHERE id=?", seq, nodeID); err != nil {
		return last, false, err
	}
	if err := tx.Commit(); err != nil {
		return last, false, err
	}
	return seq, true, nil
}

// ReplaceNodeState is for the agent: its small database holds exactly what the panel last sent. IDs are kept,
// because the core's inbound tags are built from them.
// Scrub rewrites the database file, so nothing that was deleted earlier can still be read out of it.
func (s *Store) Scrub() error {
	for _, q := range []string{"VACUUM", "PRAGMA wal_checkpoint(TRUNCATE)"} {
		if _, err := s.DB.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ReplaceNodeState(inbs []Inbound, clients []Client) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM clients"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM inbounds"); err != nil {
		return err
	}
	for _, i := range inbs {
		if _, err := tx.Exec(`INSERT INTO inbounds(`+inboundCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,?)`,
			i.ID, i.Remark, i.Port, i.Protocol, i.Network, i.Security, i.Host, i.Path, i.RealityDest, i.RealitySNI,
			i.RealityPriv, i.RealityPub, i.RealitySID, i.Fingerprint, i.Enable, i.Country); err != nil {
			return err
		}
	}
	for _, c := range clients {
		sid := "n-" + c.Email
		if c.Shared && c.SubID != "" { // rows of one customer: the device limit counts them together
			sid = "n-" + c.SubID
		}
		if _, err := tx.Exec(`INSERT INTO clients(id,inbound_id,email,uuid,total_bytes,up,down,expiry,enable,sub_id,tg_user_id,note,created_at,ip_limit,shared)
			VALUES(?,?,?,?,0,0,0,0,1,?,0,'',0,?,?)`, c.ID, c.InboundID, c.Email, c.UUID, sid, max(c.IPLimit, 0), c.Shared); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// migrateInboundsPerNode lets two machines use the same port. Old databases declared port UNIQUE on the
// table, which SQLite can only drop by rebuilding the table (the documented procedure: new table, copy,
// drop, rename). Clients keep pointing at the same inbound ids and nothing changes for a server without nodes.
func migrateInboundsPerNode(db *sql.DB) error {
	var def string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='inbounds'").Scan(&def); err != nil {
		return err
	}
	if strings.Contains(def, "port INTEGER NOT NULL UNIQUE") {
		if err := rebuildInbounds(db); err != nil {
			return err
		}
	}
	if err := ensureColumn(db, "inbounds", "node_id", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// after any rebuild above, so a rebuilt table gets it too
	if err := ensureColumn(db, "inbounds", "country", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	_, err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_inbounds_node_port ON inbounds(node_id, port)")
	return err
}

func rebuildInbounds(db *sql.DB) error {
	// foreign keys must be off while the table is dropped, or ON DELETE CASCADE would remove every client
	if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer db.Exec("PRAGMA foreign_keys=ON")
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var seq sql.NullInt64
	_ = tx.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='inbounds'").Scan(&seq)
	stmts := []string{
		`CREATE TABLE inbounds_new(
			id INTEGER PRIMARY KEY AUTOINCREMENT, remark TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL, protocol TEXT NOT NULL, network TEXT NOT NULL DEFAULT 'tcp',
			security TEXT NOT NULL DEFAULT 'none', host TEXT NOT NULL DEFAULT '', path TEXT NOT NULL DEFAULT '',
			reality_dest TEXT NOT NULL DEFAULT '', reality_sni TEXT NOT NULL DEFAULT '',
			reality_priv TEXT NOT NULL DEFAULT '', reality_pub TEXT NOT NULL DEFAULT '',
			reality_sid TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT 'chrome', enable INTEGER NOT NULL DEFAULT 1,
			node_id INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO inbounds_new(id,remark,port,protocol,network,security,host,path,reality_dest,reality_sni,reality_priv,reality_pub,reality_sid,fingerprint,enable)
			SELECT id,remark,port,protocol,network,security,host,path,reality_dest,reality_sni,reality_priv,reality_pub,reality_sid,fingerprint,enable FROM inbounds`,
		`DROP TABLE inbounds`,
		`ALTER TABLE inbounds_new RENAME TO inbounds`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("%s: %w", strings.Fields(q)[0], err)
		}
	}
	if seq.Valid { // keep ids that were used and deleted from being handed out again
		if _, err := tx.Exec("UPDATE sqlite_sequence SET seq=? WHERE name='inbounds'", seq.Int64); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	var bad int
	rows, err := db.Query("PRAGMA foreign_key_check")
	if err == nil {
		for rows.Next() {
			bad++
		}
		rows.Close()
	}
	if bad > 0 {
		return fmt.Errorf("foreign key check after rebuilding inbounds: %d broken rows", bad)
	}
	return nil
}

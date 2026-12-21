package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenAddsFingerprintToLegacyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE inbounds(
		id INTEGER PRIMARY KEY AUTOINCREMENT, remark TEXT NOT NULL DEFAULT '',
		port INTEGER NOT NULL UNIQUE, protocol TEXT NOT NULL, network TEXT NOT NULL DEFAULT 'tcp',
		security TEXT NOT NULL DEFAULT 'none', host TEXT NOT NULL DEFAULT '', path TEXT NOT NULL DEFAULT '',
		reality_dest TEXT NOT NULL DEFAULT '', reality_sni TEXT NOT NULL DEFAULT '',
		reality_priv TEXT NOT NULL DEFAULT '', reality_pub TEXT NOT NULL DEFAULT '',
		reality_sid TEXT NOT NULL DEFAULT '', enable INTEGER NOT NULL DEFAULT 1);
		INSERT INTO inbounds(remark,port,protocol) VALUES('legacy',23456,'vless');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.Inbound(1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Remark != "legacy" || got.Port != 23456 || got.Fingerprint != "chrome" {
		t.Fatalf("legacy inbound was not preserved/migrated: %+v", got)
	}
}

func TestOpenAddsIPLimitToLegacyClients(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy2.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE inbounds(
		id INTEGER PRIMARY KEY AUTOINCREMENT, remark TEXT NOT NULL DEFAULT '',
		port INTEGER NOT NULL UNIQUE, protocol TEXT NOT NULL, network TEXT NOT NULL DEFAULT 'tcp',
		security TEXT NOT NULL DEFAULT 'none', host TEXT NOT NULL DEFAULT '', path TEXT NOT NULL DEFAULT '',
		reality_dest TEXT NOT NULL DEFAULT '', reality_sni TEXT NOT NULL DEFAULT '',
		reality_priv TEXT NOT NULL DEFAULT '', reality_pub TEXT NOT NULL DEFAULT '',
		reality_sid TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT 'chrome', enable INTEGER NOT NULL DEFAULT 1);
		INSERT INTO inbounds(remark,port,protocol) VALUES('i',23457,'vless');
		CREATE TABLE clients(
		id INTEGER PRIMARY KEY AUTOINCREMENT, inbound_id INTEGER NOT NULL, email TEXT NOT NULL UNIQUE, uuid TEXT NOT NULL,
		total_bytes INTEGER NOT NULL DEFAULT 0, up INTEGER NOT NULL DEFAULT 0, down INTEGER NOT NULL DEFAULT 0,
		expiry INTEGER NOT NULL DEFAULT 0, enable INTEGER NOT NULL DEFAULT 1, sub_id TEXT NOT NULL,
		tg_user_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL DEFAULT 0);
		INSERT INTO clients(inbound_id,email,uuid,sub_id) VALUES(1,'old@x','u','s1234567');`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cs, err := st.Clients("")
	if err != nil || len(cs) != 1 || cs[0].Email != "old@x" || cs[0].IPLimit != 0 {
		t.Fatalf("old client must survive with no limit: %+v %v", cs, err)
	}
	cs[0].IPLimit = 2
	if err := st.SaveClient(cs[0]); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Client(cs[0].ID)
	if got.IPLimit != 2 {
		t.Fatalf("ip limit not saved: %+v", got)
	}
}

func TestSubAgents(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.NoteSubFetch("sub12345", "1.2.3.4", "v2rayNG/1.8", 1000)
	st.NoteSubFetch("sub12345", "1.2.3.4", "Hiddify/2", 2000)
	st.NoteSubFetch("sub12345", "5.6.7.8", "Streisand", 1500)
	as, err := st.SubAgents("sub12345")
	if err != nil || len(as) != 2 || as[0].IP != "1.2.3.4" || as[0].UA != "Hiddify/2" {
		t.Fatalf("want the newest fetch per IP, newest first: %+v %v", as, err)
	}
}

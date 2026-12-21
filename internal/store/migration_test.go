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

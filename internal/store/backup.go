package store

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"azad/internal/auth"
)

// ---------- backup / restore ----------
//
// Two kinds of backup exist. A plain one (.db.gz) stays on this server, in a folder only root can read. Anything
// that leaves the server (a download from the panel, the daily file for Telegram) is sealed with a password (.azb).
//
// Neither kind holds a login: sessions, the old signing secret and the backup password itself are taken out of the
// snapshot before it is written, and again when an older backup is restored. What is left is still private (the
// customers' credentials, the Reality keys, the bot token), which is why the travelling kind is always sealed.

const (
	sealMagic = "AZADBK1\n"
	sealIters = 600000
	// MinBackupPass is the shortest password a sealed backup may have.
	MinBackupPass = 10
	maxBackup     = 2 << 30
)

// ErrBackupPass means the file is sealed and the password is missing or wrong (or the file was changed).
var ErrBackupPass = errors.New("this backup is locked: wrong or missing password, or the file is damaged")

// loginState is removed from every snapshot.
var loginState = []string{
	"DELETE FROM sessions",
	"DELETE FROM settings WHERE key IN ('session_secret','totp_pending','backup_pass')",
}

func openRaw(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=secure_delete(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func stripLogins(path string) error {
	db, err := openRaw(path)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, q := range append(append([]string{}, loginState...), "VACUUM") { // VACUUM: nothing deleted stays behind in free pages
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// BackupGz writes a consistent gzip-compressed snapshot of the database, without logins, to w.
func (s *Store) BackupGz(w io.Writer) error {
	tmp := filepath.Join(filepath.Dir(s.Path), fmt.Sprintf(".snap-%d.db", time.Now().UnixNano()))
	defer removeDB(tmp)
	if _, err := s.DB.Exec("VACUUM INTO '" + strings.ReplaceAll(tmp, "'", "''") + "'"); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	if err := stripLogins(tmp); err != nil {
		return fmt.Errorf("cleaning the snapshot: %w", err)
	}
	f, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := gzip.NewWriter(w)
	if _, err := io.Copy(zw, f); err != nil {
		return err
	}
	return zw.Close()
}

// BackupSealed writes a backup only the password opens (AES-256-GCM, key from PBKDF2-SHA256).
func (s *Store) BackupSealed(w io.Writer, pass string) error {
	if len(pass) < MinBackupPass {
		return fmt.Errorf("the backup password must be at least %d characters", MinBackupPass)
	}
	var plain bytes.Buffer
	if err := s.BackupGz(&plain); err != nil {
		return err
	}
	b, err := seal(pass, plain.Bytes())
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func sealer(pass string, salt []byte, iters int) (cipher.AEAD, error) {
	blk, err := aes.NewCipher(auth.DeriveKey(pass, salt, iters))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

func seal(pass string, plain []byte) ([]byte, error) {
	rnd := make([]byte, 16+12)
	if _, err := rand.Read(rnd); err != nil {
		return nil, err
	}
	g, err := sealer(pass, rnd[:16], sealIters)
	if err != nil {
		return nil, err
	}
	head := binary.BigEndian.AppendUint32([]byte(sealMagic), sealIters)
	head = append(head, rnd...)
	return append(head, g.Seal(nil, rnd[16:], plain, head)...), nil
}

func unseal(pass string, b []byte) ([]byte, error) {
	n := len(sealMagic)
	if len(b) < n+4+28+16 || pass == "" {
		return nil, ErrBackupPass
	}
	iters := int(binary.BigEndian.Uint32(b[n:]))
	if iters < 100000 || iters > 5_000_000 {
		return nil, ErrBackupPass
	}
	head, rnd := b[:n+4+28], b[n+4:n+4+28]
	g, err := sealer(pass, rnd[:16], iters)
	if err != nil {
		return nil, err
	}
	out, err := g.Open(nil, rnd[16:], b[len(head):], head)
	if err != nil {
		return nil, ErrBackupPass
	}
	return out, nil
}

// BackupFile writes a backup to a file (mode 0600): sealed when pass is set, plain otherwise. The file appears only
// when it is complete, so a failed backup never damages one that is already there.
func (s *Store) BackupFile(path, pass string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".backup-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if pass != "" {
		err = s.BackupSealed(f, pass)
	} else {
		err = s.BackupGz(f)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// BackupReport is what a backup file holds, found without touching the live database.
type BackupReport struct {
	Settings int `json:"settings"`
	Inbounds int `json:"inbounds"`
	Clients  int `json:"clients"`
	Plans    int `json:"plans"`
	Orders   int `json:"orders"`
}

// unpack writes the snapshot inside a backup file to dst. pass is only used for a sealed file.
func unpack(file, dst, pass string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	var src io.Reader = in
	head := make([]byte, len(sealMagic))
	if n, _ := io.ReadFull(in, head); n == len(head) && string(head) == sealMagic {
		rest, err := io.ReadAll(io.LimitReader(in, maxBackup))
		if err != nil {
			return err
		}
		plain, err := unseal(pass, append(head, rest...))
		if err != nil {
			return err
		}
		src = bytes.NewReader(plain)
	} else if _, err := in.Seek(0, io.SeekStart); err != nil {
		return err
	}
	zr, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("not a gzip backup: %w", err)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, zr); err != nil { // also catches a truncated or corrupt gzip stream
		out.Close()
		return fmt.Errorf("backup is damaged: %w", err)
	}
	return out.Close()
}

func removeDB(path string) {
	for _, suf := range []string{"", "-wal", "-shm", "-journal"} {
		os.Remove(path + suf)
	}
}

// inspectDB opens an unpacked snapshot and checks that it is a usable AZAD database: SQLite's own
// integrity check passes, it migrates to the current schema, and it still holds the admin login (a backup
// without it would lock the owner out of the restored panel).
func inspectDB(path string) (BackupReport, error) {
	var r BackupReport
	db, err := Open(path)
	if err != nil {
		return r, fmt.Errorf("backup is not a valid database: %w", err)
	}
	defer db.Close()
	var chk string
	if err := db.DB.QueryRow("PRAGMA integrity_check").Scan(&chk); err != nil || chk != "ok" {
		return r, fmt.Errorf("database integrity check failed: %v %s", err, chk)
	}
	for _, c := range []struct {
		table string
		dst   *int
	}{{"settings", &r.Settings}, {"inbounds", &r.Inbounds}, {"clients", &r.Clients}, {"plans", &r.Plans}, {"orders", &r.Orders}} {
		if err := db.DB.QueryRow("SELECT count(*) FROM " + c.table).Scan(c.dst); err != nil {
			return r, fmt.Errorf("backup has no usable %s table: %w", c.table, err)
		}
	}
	if r.Settings == 0 {
		return r, errors.New("backup has no settings table content; refusing to restore")
	}
	for _, k := range []string{"username", "password_hash"} {
		if db.Setting(k) == "" {
			return r, fmt.Errorf("backup has no %q setting; the restored panel would have no working login", k)
		}
	}
	return r, nil
}

// CheckBackup unpacks a backup into a temporary file and inspects it. The live database and the running
// service are not touched, so it is safe to run before anything is stopped.
func CheckBackup(file, pass string) (BackupReport, error) {
	f, err := os.CreateTemp("", "azad-check-*.db")
	if err != nil {
		return BackupReport{}, err
	}
	tmp := f.Name()
	f.Close()
	defer removeDB(tmp)
	if err := unpack(file, tmp, pass); err != nil {
		return BackupReport{}, err
	}
	return inspectDB(tmp)
}

// Restore replaces the database at dbPath with the snapshot in file after validating it. Logins that an older
// backup still carries are dropped, so nobody who had that file can use them on the restored panel.
// The panel service must be stopped while this runs.
func Restore(dbPath, file, pass string) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}
	tmp := dbPath + ".restore"
	if err := unpack(file, tmp, pass); err != nil {
		removeDB(tmp)
		return err
	}
	if _, err := inspectDB(tmp); err != nil {
		removeDB(tmp)
		return err
	}
	if err := stripLogins(tmp); err != nil {
		removeDB(tmp)
		return err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		os.Remove(dbPath + suf)
		os.Remove(tmp + suf)
	}
	return os.Rename(tmp, dbPath)
}

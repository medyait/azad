package store

import (
	"database/sql"
	"errors"
	"time"
)

// A seller brings customers and is paid in traffic: every approved purchase of one of those customers adds a
// share of the sold volume to the seller's wallet, which the seller can hand out as accounts. The wallet is the sum
// of an append-only ledger, so how it got to its number can always be read back.
type Seller struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Code      string `json:"code"` // in the customer link t.me/<bot>?start=s_<code>
	TgUserID  int64  `json:"tgUserId"`
	Percent   int    `json:"percent"`
	Enable    bool   `json:"enable"`
	CreatedAt int64  `json:"createdAt"`
}

// Ledger entry kinds.
const (
	LedgerSale   = "sale"   // an approved purchase: the seller's share (may be 0)
	LedgerAdjust = "adjust" // the owner adds (a gift) or takes away (settled some other way)
	LedgerSpend  = "spend"  // the seller turns wallet traffic into an account
)

type LedgerEntry struct {
	ID        int64  `json:"id"`
	SellerID  int64  `json:"sellerId"`
	At        int64  `json:"at"`
	Kind      string `json:"kind"`
	Bytes     int64  `json:"bytes"` // signed change of the wallet
	OrderID   int64  `json:"orderId"`
	ClientID  int64  `json:"clientId"`
	Amount    int64  `json:"amount"`    // money of the sale (toman)
	SoldBytes int64  `json:"soldBytes"` // volume of the sold plan
	Percent   int    `json:"percent"`   // the share at the time of the sale
	Note      string `json:"note"`
}

// SellerTotals is what the owner sees next to a seller.
type SellerTotals struct {
	Balance     int64 `json:"balance"`
	Customers   int   `json:"customers"`
	Sales       int   `json:"sales"`
	Amount      int64 `json:"amount"`
	SoldBytes   int64 `json:"soldBytes"`
	MonthSales  int   `json:"monthSales"`
	MonthAmount int64 `json:"monthAmount"`
	MonthBytes  int64 `json:"monthBytes"`
	Earned      int64 `json:"earned"`   // commission so far
	Spent       int64 `json:"spent"`    // handed out as accounts
	Adjusted    int64 `json:"adjusted"` // gifts and corrections
}

type SellerCustomer struct {
	TgUserID int64  `json:"tgUserId"`
	Username string `json:"username"`
	At       int64  `json:"at"`
}

var sellerSchema = []string{
	`CREATE TABLE IF NOT EXISTS sellers(
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, code TEXT NOT NULL UNIQUE,
		tg_user_id INTEGER NOT NULL DEFAULT 0, percent INTEGER NOT NULL DEFAULT 0,
		enable INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL DEFAULT 0)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_sellers_tg ON sellers(tg_user_id) WHERE tg_user_id<>0`,
	`CREATE TABLE IF NOT EXISTS seller_customers(
		tg_user_id INTEGER PRIMARY KEY, seller_id INTEGER NOT NULL, username TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS seller_ledger(
		id INTEGER PRIMARY KEY AUTOINCREMENT, seller_id INTEGER NOT NULL, at INTEGER NOT NULL, kind TEXT NOT NULL,
		bytes INTEGER NOT NULL DEFAULT 0, order_id INTEGER NOT NULL DEFAULT 0, client_id INTEGER NOT NULL DEFAULT 0,
		amount INTEGER NOT NULL DEFAULT 0, sold_bytes INTEGER NOT NULL DEFAULT 0, percent INTEGER NOT NULL DEFAULT 0,
		note TEXT NOT NULL DEFAULT '')`,
	`CREATE INDEX IF NOT EXISTS idx_ledger_seller ON seller_ledger(seller_id,id)`,
	// one purchase can never be paid to a seller twice
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_ledger_sale ON seller_ledger(order_id) WHERE kind='sale'`,
}

const sellerCols = "id,name,code,tg_user_id,percent,enable,created_at"

func scanSeller(sc scanner) (v Seller, err error) {
	err = sc.Scan(&v.ID, &v.Name, &v.Code, &v.TgUserID, &v.Percent, &v.Enable, &v.CreatedAt)
	return
}

func (s *Store) Seller(id int64) (Seller, error) {
	return scanSeller(s.DB.QueryRow("SELECT "+sellerCols+" FROM sellers WHERE id=?", id))
}

func (s *Store) SellerByTG(tg int64) (Seller, error) {
	if tg == 0 {
		return Seller{}, sql.ErrNoRows
	}
	return scanSeller(s.DB.QueryRow("SELECT "+sellerCols+" FROM sellers WHERE tg_user_id=?", tg))
}

func (s *Store) SellerByCode(code string) (Seller, error) {
	return scanSeller(s.DB.QueryRow("SELECT "+sellerCols+" FROM sellers WHERE code=?", code))
}

func (s *Store) Sellers() ([]Seller, error) {
	rows, err := s.DB.Query("SELECT " + sellerCols + " FROM sellers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Seller{}
	for rows.Next() {
		v, err := scanSeller(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) InsertSeller(v *Seller) error {
	v.CreatedAt = time.Now().Unix()
	res, err := s.DB.Exec("INSERT INTO sellers(name,code,tg_user_id,percent,enable,created_at) VALUES(?,?,?,?,?,?)",
		v.Name, v.Code, v.TgUserID, v.Percent, v.Enable, v.CreatedAt)
	if err != nil {
		return err
	}
	v.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) SaveSeller(v Seller) error {
	_, err := s.DB.Exec("UPDATE sellers SET name=?,tg_user_id=?,percent=?,enable=? WHERE id=?", v.Name, v.TgUserID, v.Percent, v.Enable, v.ID)
	return err
}

// SellerOfCustomer is the seller a Telegram user belongs to, if that seller is switched on.
func (s *Store) SellerOfCustomer(tg int64) (Seller, error) {
	return scanSeller(s.DB.QueryRow(`SELECT s.id,s.name,s.code,s.tg_user_id,s.percent,s.enable,s.created_at
		FROM seller_customers c JOIN sellers s ON s.id=c.seller_id WHERE c.tg_user_id=? AND s.enable=1`, tg))
}

// BindCustomer gives a Telegram user to a seller. With move false an existing binding stays as it is.
func (s *Store) BindCustomer(sellerID, tg int64, username string, move bool) (bool, error) {
	q := "INSERT OR IGNORE INTO seller_customers(tg_user_id,seller_id,username,at) VALUES(?,?,?,?)"
	if move {
		q = "INSERT OR REPLACE INTO seller_customers(tg_user_id,seller_id,username,at) VALUES(?,?,?,?)"
	}
	res, err := s.DB.Exec(q, tg, sellerID, username, time.Now().Unix())
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) UnbindCustomer(sellerID, tg int64) error {
	_, err := s.DB.Exec("DELETE FROM seller_customers WHERE seller_id=? AND tg_user_id=?", sellerID, tg)
	return err
}

func (s *Store) SellerCustomers(sellerID int64) ([]SellerCustomer, error) {
	rows, err := s.DB.Query("SELECT tg_user_id,username,at FROM seller_customers WHERE seller_id=? ORDER BY at DESC, tg_user_id", sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SellerCustomer{}
	for rows.Next() {
		var c SellerCustomer
		if err := rows.Scan(&c.TgUserID, &c.Username, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// HasHistory reports whether a Telegram user already had a service or a delivered order here.
func (s *Store) HasHistory(tg int64) (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM clients WHERE tg_user_id=? AND trial=0)+(SELECT COUNT(*) FROM orders WHERE tg_user_id=? AND status IN('delivered','review','processing'))`, tg, tg).Scan(&n)
	return n > 0, err
}

// sellerOwns is the one rule for what a seller may see: accounts made from the own wallet, and the services of
// the customers bound to the seller.
const sellerOwns = "trial=0 AND (seller_id=? OR (tg_user_id<>0 AND tg_user_id IN (SELECT tg_user_id FROM seller_customers WHERE seller_id=?)))"

// SellerClients lists the services a seller may see, one row per customer service (the lead row of a group).
func (s *Store) SellerClients(sellerID int64) ([]Client, error) {
	all, err := s.Clients(sellerOwns, sellerID, sellerID)
	if err != nil {
		return nil, err
	}
	out := []Client{}
	for _, c := range all {
		if c.Lead {
			out = append(out, c)
		}
	}
	return out, nil
}

// SellerClient returns a client only if the seller may see it.
func (s *Store) SellerClient(sellerID, clientID int64) (Client, error) {
	all, err := s.Clients("id=? AND "+sellerOwns, clientID, sellerID, sellerID)
	if err != nil {
		return Client{}, err
	}
	if len(all) != 1 {
		return Client{}, sql.ErrNoRows
	}
	return all[0], nil
}

// MadeBySeller reports whether the seller made this account from the wallet (and so hands out its link).
func (s *Store) MadeBySeller(sellerID, clientID int64) bool {
	var n int
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE id=? AND seller_id=?", clientID, sellerID).Scan(&n)
	return n == 1
}

func (s *Store) SetClientSeller(clientID, sellerID int64) error {
	_, err := s.DB.Exec("UPDATE clients SET seller_id=? WHERE id=?", sellerID, clientID)
	return err
}

func (s *Store) OrderSeller(orderID int64) (id int64) {
	_ = s.DB.QueryRow("SELECT seller_id FROM orders WHERE id=?", orderID).Scan(&id)
	return id
}

// FinishSale closes an order and, in the same transaction, books it to the seller.
func (s *Store) FinishSale(orderID, clientID int64, e LedgerEntry) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.Exec("UPDATE orders SET status='delivered',client_id=? WHERE id=?", clientID, orderID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO seller_ledger(seller_id,at,kind,bytes,order_id,client_id,amount,sold_bytes,percent,note)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, e.SellerID, time.Now().Unix(), LedgerSale, e.Bytes, orderID, clientID, e.Amount, e.SoldBytes, e.Percent, e.Note); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrNotEnough means the wallet holds less than what would be taken from it.
var ErrNotEnough = errors.New("not enough traffic in the wallet")

// Take removes bytes from a wallet (kind spend or adjust). One statement checks the balance and writes, so two
// requests at the same moment cannot both spend the same traffic.
func (s *Store) Take(sellerID, bytes int64, kind, note string) (int64, error) {
	if bytes <= 0 {
		return 0, ErrNotEnough
	}
	res, err := s.DB.Exec(`INSERT INTO seller_ledger(seller_id,at,kind,bytes,note)
		SELECT ?,?,?,?,? WHERE (SELECT COALESCE(SUM(bytes),0) FROM seller_ledger WHERE seller_id=?)>=?`,
		sellerID, time.Now().Unix(), kind, -bytes, note, sellerID, bytes)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrNotEnough
	}
	return res.LastInsertId()
}

func (s *Store) Give(sellerID, bytes int64, note string) error {
	_, err := s.DB.Exec("INSERT INTO seller_ledger(seller_id,at,kind,bytes,note) VALUES(?,?,?,?,?)", sellerID, time.Now().Unix(), LedgerAdjust, bytes, note)
	return err
}

// UndoTake removes a spend whose account could not be made.
func (s *Store) UndoTake(entry int64) error {
	_, err := s.DB.Exec("DELETE FROM seller_ledger WHERE id=? AND kind=?", entry, LedgerSpend)
	return err
}

func (s *Store) SetEntryClient(entry, clientID int64) {
	_, _ = s.DB.Exec("UPDATE seller_ledger SET client_id=? WHERE id=?", clientID, entry)
}

func (s *Store) Balance(sellerID int64) (n int64, err error) {
	err = s.DB.QueryRow("SELECT COALESCE(SUM(bytes),0) FROM seller_ledger WHERE seller_id=?", sellerID).Scan(&n)
	return
}

func (s *Store) Ledger(sellerID int64, limit int) ([]LedgerEntry, error) {
	rows, err := s.DB.Query(`SELECT id,seller_id,at,kind,bytes,order_id,client_id,amount,sold_bytes,percent,note
		FROM seller_ledger WHERE seller_id=? ORDER BY id DESC LIMIT ?`, sellerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LedgerEntry{}
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.SellerID, &e.At, &e.Kind, &e.Bytes, &e.OrderID, &e.ClientID, &e.Amount, &e.SoldBytes, &e.Percent, &e.Note); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Totals adds up a seller's ledger; month is the first second of the current month.
func (s *Store) Totals(sellerID, month int64) (t SellerTotals, err error) {
	err = s.DB.QueryRow(`SELECT COALESCE(SUM(bytes),0),
		COALESCE(SUM(kind='sale'),0), COALESCE(SUM(amount),0), COALESCE(SUM(sold_bytes),0),
		COALESCE(SUM(kind='sale' AND at>=?),0), COALESCE(SUM(CASE WHEN at>=? THEN amount ELSE 0 END),0), COALESCE(SUM(CASE WHEN at>=? THEN sold_bytes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='sale' THEN bytes ELSE 0 END),0), COALESCE(SUM(CASE WHEN kind='spend' THEN -bytes ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='adjust' THEN bytes ELSE 0 END),0)
		FROM seller_ledger WHERE seller_id=?`, month, month, month, sellerID).Scan(
		&t.Balance, &t.Sales, &t.Amount, &t.SoldBytes, &t.MonthSales, &t.MonthAmount, &t.MonthBytes, &t.Earned, &t.Spent, &t.Adjusted)
	if err != nil {
		return t, err
	}
	err = s.DB.QueryRow("SELECT COUNT(*) FROM seller_customers WHERE seller_id=?", sellerID).Scan(&t.Customers)
	return t, err
}

// TopUp sets the limit and end date of a client and switches it on, without touching the traffic counters. It
// writes only if the two still are what the caller worked from, and reports false otherwise: a renewal that landed
// in between is never overwritten.
func (s *Store) TopUp(was Client, total, expiry int64) (bool, error) {
	res, err := s.DB.Exec("UPDATE clients SET total_bytes=?,expiry=?,enable=1 WHERE id=? AND total_bytes=? AND expiry=?",
		total, expiry, was.ID, was.TotalBytes, was.Expiry)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SwitchOff turns a finished client off. It changes nothing but the switch, and only while the row still is the one
// that was found finished (same limit and end date, traffic not reset).
func (s *Store) SwitchOff(seen Client) (bool, error) {
	res, err := s.DB.Exec("UPDATE clients SET enable=0 WHERE id=? AND total_bytes=? AND expiry=? AND up+down>=?",
		seen.ID, seen.TotalBytes, seen.Expiry, seen.Up+seen.Down)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

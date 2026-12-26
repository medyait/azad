// Azad — MedyaIT · designed by Saeed

package store

// A customer's "places" are the inbounds their rows sit on: one row per place, one shared quota and one
// subscription link. A row with inbound_id 0 is a customer who is on no inbound right now (the one they were
// on was removed); they keep their link, quota and expiry until the owner puts them somewhere.

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxPlaces is the most places one customer can have, the same as a plan.
const MaxPlaces = 16

var (
	ErrNoPlace       = errors.New("this inbound does not exist")
	ErrTooManyPlaces = fmt.Errorf("a customer can be on at most %d locations", MaxPlaces)
	ErrTrialPlaces   = errors.New("a test account has one location; give it a new limit or date first to make it a real service")
)

// PlaceChange is what one customer's rows looked like before and after.
type PlaceChange struct {
	Before []Client
	After  []Client
}

type querier interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func queryClients(q querier, where string, args ...any) ([]Client, error) {
	rows, err := q.Query("SELECT "+clientCols+" FROM clients WHERE "+where+" ORDER BY id", args...)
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

// groupOf returns every row of the customer that client id belongs to, the first row first.
func groupOf(q querier, id int64) ([]Client, error) {
	c, err := scanClient(q.QueryRow("SELECT "+clientCols+" FROM clients WHERE id=?", id))
	if err != nil {
		return nil, err
	}
	if !c.Shared || c.SubID == "" {
		return []Client{c}, nil
	}
	return queryClients(q, "shared=1 AND sub_id=?", c.SubID)
}

// Group is groupOf outside a transaction.
func (s *Store) Group(id int64) ([]Client, error) { return groupOf(s.DB, id) }

// RotateUUIDs gives every row of the customer of client id a new id (the password of a Trojan user), in one step,
// and returns the rows as they are now. The subscription link does not change: the app gets the new ids from it.
func (s *Store) RotateUUIDs(id int64, newUUID func() string) ([]Client, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := groupOf(tx, id)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].UUID = newUUID()
		if _, err := tx.Exec("UPDATE clients SET uuid=? WHERE id=?", rows[i].UUID, rows[i].ID); err != nil {
			return nil, err
		}
	}
	return rows, tx.Commit()
}

// SetPlaces makes the customer of client id sit on exactly the inbounds in want (none: on no inbound).
func (s *Store) SetPlaces(id int64, want []int64, newUUID func() string, now int64) (PlaceChange, error) {
	var ch PlaceChange
	tx, err := s.DB.Begin()
	if err != nil {
		return ch, err
	}
	defer tx.Rollback()
	if ch, err = setPlaces(tx, id, want, newUUID, now); err != nil {
		return PlaceChange{}, err
	}
	return ch, tx.Commit()
}

// EditPlaces puts inbound onto the customers in add and takes it from the customers in remove, all or nothing.
func (s *Store) EditPlaces(inbound int64, add, remove []int64, newUUID func() string, now int64) ([]PlaceChange, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var out []PlaceChange
	done := map[int64]bool{} // by first row: two ids of one customer are one change
	one := func(id int64, on bool) error {
		rows, err := groupOf(tx, id)
		if err != nil {
			return fmt.Errorf("client %d: %w", id, err)
		}
		if done[rows[0].ID] {
			return nil
		}
		done[rows[0].ID] = true
		want, has := []int64{}, false
		for _, r := range rows {
			switch {
			case r.InboundID == inbound:
				has = true
				if on {
					want = append(want, r.InboundID)
				}
			case r.InboundID != 0:
				want = append(want, r.InboundID)
			}
		}
		if has == on {
			return nil // already as asked
		}
		if on {
			want = append(want, inbound)
		}
		ch, err := setPlaces(tx, rows[0].ID, want, newUUID, now)
		if err != nil {
			return ClientError{Name: rows[0].Email, Err: err}
		}
		out = append(out, ch)
		return nil
	}
	for _, id := range add {
		if err := one(id, true); err != nil {
			return nil, err
		}
	}
	for _, id := range remove {
		if err := one(id, false); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit()
}

// RemoveInbounds deletes inbounds without deleting a single customer. Each one who was on them moves to moveTo;
// with moveTo 0 they simply lose that place, and someone who had no other is left on no inbound. When node is not
// 0 that node is deleted in the same step.
func (s *Store) RemoveInbounds(ids []int64, moveTo, node int64, newUUID func() string, now int64) ([]PlaceChange, error) {
	gone := map[int64]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	if gone[moveTo] {
		return nil, errors.New("the users cannot be moved to an inbound that is being deleted")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var out []PlaceChange
	done := map[int64]bool{}
	for _, inb := range ids {
		on, err := queryClients(tx, "inbound_id=?", inb)
		if err != nil {
			return nil, err
		}
		for _, c := range on {
			rows, err := groupOf(tx, c.ID)
			if errors.Is(err, sql.ErrNoRows) {
				continue // this row went away with an earlier change of the same customer
			}
			if err != nil {
				return nil, err
			}
			if done[rows[0].ID] {
				continue
			}
			done[rows[0].ID] = true
			want, have := []int64{}, map[int64]bool{}
			for _, r := range rows {
				if r.InboundID != 0 && !gone[r.InboundID] && !have[r.InboundID] {
					have[r.InboundID] = true
					want = append(want, r.InboundID)
				}
			}
			if moveTo != 0 && !have[moveTo] {
				want = append(want, moveTo)
			}
			ch, err := setPlaces(tx, rows[0].ID, want, newUUID, now)
			if err != nil {
				return nil, ClientError{Name: rows[0].Email, Err: err}
			}
			out = append(out, ch)
		}
	}
	for _, id := range ids {
		res, err := tx.Exec("DELETE FROM inbounds WHERE id=?", id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, errors.New("inbound not found")
		}
	}
	if node != 0 {
		var left int
		if err := tx.QueryRow("SELECT count(*) FROM inbounds WHERE node_id=?", node).Scan(&left); err != nil {
			return nil, err
		}
		if left > 0 {
			return nil, errors.New("an inbound was added to this node just now; try again")
		}
		res, err := tx.Exec("DELETE FROM nodes WHERE id=?", node)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, errors.New("node not found")
		}
	}
	for _, key := range []string{"default_inbound_id", "warp_inbound_ids"} {
		var v string
		if err := tx.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&v); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		var keep []string
		for _, f := range strings.Split(v, ",") {
			if id, e := strconv.ParseInt(strings.TrimSpace(f), 10, 64); e == nil && !gone[id] {
				keep = append(keep, strconv.FormatInt(id, 10))
			}
		}
		if _, err := tx.Exec("UPDATE settings SET value=? WHERE key=?", strings.Join(keep, ","), key); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit()
}

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ClientError says which customer a change failed for. The panel shows the name to the manager; a log must take Err.
type ClientError struct {
	Name string
	Err  error
}

func (e ClientError) Error() string { return e.Name + ": " + e.Err.Error() }
func (e ClientError) Unwrap() error { return e.Err }

var numbered = regexp.MustCompile(`-([2-9]|1[0-9])$`)

// freeName gives the next unused "name-N" for a customer's new row. Names are what the core counts traffic by,
// so two rows may not share one (and Xray ignores case).
func freeName(q querier, first string) (string, error) {
	base := numbered.ReplaceAllString(first, "")
	if r := []rune(base); len(r) > 58 { // room for the suffix within the 64 the core takes
		base = string(r[:58])
	}
	all, err := q.Query("SELECT email FROM clients")
	if err != nil {
		return "", err
	}
	defer all.Close()
	taken := map[string]bool{}
	for all.Next() {
		var e string
		if err := all.Scan(&e); err != nil {
			return "", err
		}
		taken[strings.ToLower(e)] = true
	}
	if err := all.Err(); err != nil {
		return "", err
	}
	for k := 2; k < 10000; k++ {
		if name := base + "-" + strconv.Itoa(k); !taken[strings.ToLower(name)] {
			return name, nil
		}
	}
	return "", errors.New("could not find a free name for the new location")
}

// setPlaces rearranges one customer's rows. Three things must survive it: the first row's id (orders, sellers and
// notices point at it), the traffic already used (a removed row hands its count to the first one), and the UUID of
// every place that stays (so a copied config keeps working).
func setPlaces(tx *sql.Tx, id int64, want []int64, newUUID func() string, now int64) (PlaceChange, error) {
	var ch PlaceChange
	rows, err := groupOf(tx, id)
	if err != nil {
		return ch, err
	}
	ch.Before = rows
	lead := rows[0]

	wanted := map[int64]bool{}
	protocol := map[int64]string{}
	var order []int64
	for _, w := range want {
		if wanted[w] {
			continue
		}
		var proto string
		if err := tx.QueryRow("SELECT protocol FROM inbounds WHERE id=?", w).Scan(&proto); errors.Is(err, sql.ErrNoRows) {
			return ch, ErrNoPlace
		} else if err != nil {
			return ch, err
		}
		protocol[w] = proto
		wanted[w] = true
		order = append(order, w)
	}
	if len(order) > MaxPlaces {
		return ch, ErrTooManyPlaces
	}
	if lead.Trial && len(order) > 1 {
		return ch, ErrTrialPlaces
	}

	kept := map[int64]Client{}
	var spare []Client
	for _, r := range rows {
		if _, dup := kept[r.InboundID]; !dup && wanted[r.InboundID] {
			kept[r.InboundID] = r
		} else {
			spare = append(spare, r)
		}
	}
	var missing []int64
	for _, w := range order {
		if _, ok := kept[w]; !ok {
			missing = append(missing, w)
		}
	}
	if len(missing) == 0 && len(spare) == 0 {
		ch.After = rows
		return ch, nil
	}
	// what the customer paid for, remembered before the owner's first change (see PlansFor)
	if lead.Paid == 0 {
		lead.Paid = len(rows)
	}

	// spare rows move to the missing places first; they keep their name and UUID
	n := min(len(spare), len(missing))
	for i := 0; i < n; i++ {
		// a custom trojan password is not a valid id anywhere else
		if protocol[missing[i]] != "trojan" && !uuidShape.MatchString(spare[i].UUID) {
			spare[i].UUID = newUUID()
		}
		if _, err := tx.Exec("UPDATE clients SET inbound_id=?, uuid=? WHERE id=?", missing[i], spare[i].UUID, spare[i].ID); err != nil {
			return ch, err
		}
		spare[i].InboundID = missing[i]
		kept[missing[i]] = spare[i]
	}
	for _, w := range missing[n:] {
		name, err := freeName(tx, lead.Email)
		if err != nil {
			return ch, err
		}
		if _, err := tx.Exec(`INSERT INTO clients(inbound_id,email,uuid,total_bytes,up,down,expiry,enable,sub_id,tg_user_id,note,created_at,ip_limit,shared,seller_id,paid)
			SELECT ?,?,?,total_bytes,0,0,expiry,enable,sub_id,tg_user_id,note,?,ip_limit,1,seller_id,? FROM clients WHERE id=?`,
			w, name, newUUID(), now, lead.Paid, lead.ID); err != nil {
			return ch, err
		}
	}

	drop := spare[n:]
	if len(drop) > 0 && drop[0].ID == lead.ID { // the first row itself has no place in the new set
		drop = drop[1:]
		if len(order) == 0 {
			if _, err := tx.Exec("UPDATE clients SET inbound_id=0 WHERE id=?", lead.ID); err != nil {
				return ch, err
			}
		} else { // it takes over another row's place and UUID, and that row goes instead
			heir := kept[order[0]]
			if _, err := tx.Exec("UPDATE clients SET inbound_id=?, uuid=? WHERE id=?", heir.InboundID, heir.UUID, lead.ID); err != nil {
				return ch, err
			}
			drop = append(drop, heir)
		}
	}
	for _, r := range drop {
		if _, err := tx.Exec(`UPDATE clients SET up=MIN(up+(SELECT up FROM clients WHERE id=?),?), down=MIN(down+(SELECT down FROM clients WHERE id=?),?) WHERE id=?`,
			r.ID, MaxTraffic, r.ID, MaxTraffic, lead.ID); err != nil {
			return ch, err
		}
		if _, err := tx.Exec("DELETE FROM clients WHERE id=?", r.ID); err != nil {
			return ch, err
		}
		if _, err := tx.Exec("DELETE FROM notices WHERE client_id=?", r.ID); err != nil {
			return ch, err
		}
	}

	var total int
	if err := tx.QueryRow("SELECT count(*) FROM clients WHERE id=? OR (shared=1 AND sub_id=?)", lead.ID, lead.SubID).Scan(&total); err != nil {
		return ch, err
	}
	if total > 1 {
		if _, err := tx.Exec("UPDATE clients SET shared=1 WHERE id=? OR (shared=1 AND sub_id=?)", lead.ID, lead.SubID); err != nil {
			return ch, err
		}
	}
	if _, err := tx.Exec("UPDATE clients SET paid=? WHERE id=? OR (shared=1 AND sub_id=?)", lead.Paid, lead.ID, lead.SubID); err != nil {
		return ch, err
	}
	ch.After, err = groupOf(tx, lead.ID)
	return ch, err
}

var clientsForeignKey = regexp.MustCompile(`(?i)\s+REFERENCES\s+inbounds\s*\(\s*id\s*\)(\s+ON\s+DELETE\s+CASCADE)?`)

// detachClients drops the foreign key that tied a client to an inbound (and deleted it with the inbound). SQLite
// can only do that by rebuilding the table: new table, copy, drop, rename.
func detachClients(db *sql.DB) error {
	var def string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='clients'").Scan(&def); err != nil {
		return err
	}
	if !clientsForeignKey.MatchString(def) {
		return nil
	}
	def = clientsForeignKey.ReplaceAllString(def, "")
	open := strings.Index(def, "(")
	if open < 0 {
		return errors.New("unexpected definition of the clients table")
	}
	var indexes []string
	ix, err := db.Query("SELECT sql FROM sqlite_master WHERE type='index' AND tbl_name='clients' AND sql IS NOT NULL")
	if err != nil {
		return err
	}
	for ix.Next() {
		var q string
		if err := ix.Scan(&q); err != nil {
			ix.Close()
			return err
		}
		indexes = append(indexes, q)
	}
	if err := ix.Close(); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var seq sql.NullInt64
	_ = tx.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='clients'").Scan(&seq)
	// same columns in the same order, so SELECT * lines up
	stmts := []string{"CREATE TABLE clients_new " + def[open:], "INSERT INTO clients_new SELECT * FROM clients", "DROP TABLE clients", "ALTER TABLE clients_new RENAME TO clients"}
	for _, q := range append(stmts, indexes...) {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("%s: %w", strings.Fields(q)[0], err)
		}
	}
	if seq.Valid { // an id that was used and deleted must not be handed out again: old orders may name it
		if _, err := tx.Exec("DELETE FROM sqlite_sequence WHERE name='clients'"); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO sqlite_sequence(name,seq) VALUES('clients',?)", seq.Int64); err != nil {
			return err
		}
	}
	return tx.Commit()
}

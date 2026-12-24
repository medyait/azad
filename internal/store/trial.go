package store

// TrialUsed reports whether this Telegram account has had a test account before.
func (s *Store) TrialUsed(tg int64) (bool, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM trials WHERE tg_user_id=?", tg).Scan(&n)
	return n > 0, err
}

// ClaimTrial reserves the one test account of tg, unless daily of them were already given since `since`. It is one
// statement, so two taps at once cannot both pass. It reports false when nothing was reserved.
func (s *Store) ClaimTrial(tg, now, since int64, daily int) (bool, error) {
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO trials(tg_user_id,created_at)
		SELECT ?,? WHERE (SELECT COUNT(*) FROM trials WHERE created_at>?)<?`, tg, now, since, daily)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// DropTrialClaim gives the reservation back when the account could not be made.
func (s *Store) DropTrialClaim(tg int64) error {
	_, err := s.DB.Exec("DELETE FROM trials WHERE tg_user_id=? AND client_id=0", tg)
	return err
}

func (s *Store) SetTrialClient(tg, clientID int64) error {
	_, err := s.DB.Exec("UPDATE trials SET client_id=? WHERE tg_user_id=?", clientID, tg)
	return err
}

// EndTrialMark turns a test account into an ordinary service (the owner changed its volume or end date).
func (s *Store) EndTrialMark(clientID int64) error {
	_, err := s.DB.Exec("UPDATE clients SET trial=0 WHERE id=?", clientID)
	return err
}

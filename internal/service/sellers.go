package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode"

	"azad/internal/auth"
	"azad/internal/store"
	"azad/internal/xray"
)

const (
	gib = int64(1) << 30
	// WalletDays is how long an account made or revived from a seller's wallet lasts.
	WalletDays = 30
	// MaxWalletGB bounds one gift, correction or account.
	MaxWalletGB = 100000
)

var (
	ErrNoSeller      = errors.New("seller not found")
	ErrNotYours      = errors.New("this service is not one of yours")
	ErrUnlimited     = errors.New("this service has no traffic limit; there is nothing to add")
	ErrSwitchedOff   = errors.New("this service was switched off by the manager")
	ErrNoLocation    = errors.New("this service is on no server at the moment; ask the manager")
	ErrBadVolume     = errors.New("choose a whole number of gigabytes")
	ErrSellerOff     = errors.New("this seller account is switched off")
	ErrChanged       = errors.New("this service changed just now; try again")
	errSellerBadName = errors.New("give the seller a name of 1 to 40 characters")
)

// GBText writes a byte count as gigabytes for people: 5, 2.5, 0.25.
func GBText(n int64) string {
	s := strconv.FormatFloat(float64(n)/float64(gib), 'f', 2, 64)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// MonthStart is the first second of the current calendar month (UTC), the period the sales alert counts.
func MonthStart(now time.Time) int64 {
	u := now.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC).Unix()
}

// NewSellerCode returns the random part of a seller's customer link.
func NewSellerCode() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

// CleanLabel makes a name safe to store and show: one line, no control characters, at most max characters.
func CleanLabel(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u202e' || r == '\u202d' {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > max {
		r = r[:max]
	}
	return strings.TrimSpace(string(r))
}

// CheckSeller validates what the owner typed. self is the id being edited, 0 for a new seller.
func (s *Service) CheckSeller(v store.Seller) error {
	if n := len([]rune(v.Name)); n < 1 || n > 40 {
		return errSellerBadName
	}
	if v.Percent < 0 || v.Percent > 100 {
		return errors.New("the share is a percentage from 0 to 100")
	}
	if v.TgUserID < 0 {
		return errors.New("invalid Telegram id")
	}
	if v.TgUserID > 0 {
		if other, err := s.St.SellerByTG(v.TgUserID); err == nil && other.ID != v.ID {
			return errors.New("this Telegram id already belongs to another seller")
		}
		for _, a := range s.AdminIDs() {
			if a == v.TgUserID {
				return errors.New("this Telegram id is the manager's own")
			}
		}
	}
	return nil
}

// BindByLink gives a new Telegram user to the seller whose link they opened. Someone who already has a service
// here, a manager or a seller is nobody's new customer: a link must not move existing customers to a seller.
func (s *Service) BindByLink(code string, tg int64, username string) bool {
	v, err := s.St.SellerByCode(code)
	if err != nil || !v.Enable || tg <= 0 {
		return false
	}
	for _, a := range s.AdminIDs() {
		if a == tg {
			return false
		}
	}
	if _, err := s.St.SellerByTG(tg); err == nil {
		return false
	}
	if had, err := s.St.HasHistory(tg); err != nil || had {
		return false
	}
	ok, err := s.St.BindCustomer(v.ID, tg, username, false)
	if err != nil {
		log.Printf("seller %d: bind customer: %v", v.ID, err)
	}
	return ok
}

func (s *Service) tellOwners(text string) {
	if s.Notify == nil {
		return
	}
	for _, a := range s.OrderApprovers() {
		s.Notify(a, text)
	}
}

// finishOrder marks an order delivered and books it to the seller who brought the customer.
func (s *Service) finishOrder(o store.Order, p store.Plan, clientID int64) error {
	v, err := s.St.Seller(s.St.OrderSeller(o.ID))
	if err != nil {
		return s.St.FinishOrder(o.ID, clientID)
	}
	sold := min(max(p.TotalGB, 0), int64(MaxWalletGB)) * gib
	e := store.LedgerEntry{SellerID: v.ID, Amount: o.Amount, SoldBytes: sold, Percent: v.Percent, Note: o.PlanName}
	if v.Enable {
		e.Bytes = sold * int64(v.Percent) / 100
	} else {
		e.Percent = 0
	}
	month := MonthStart(time.Now())
	before, _ := s.St.Totals(v.ID, month)
	if err := s.St.FinishSale(o.ID, clientID, e); err != nil {
		return err
	}
	after, err := s.St.Totals(v.ID, month)
	if err != nil {
		return nil
	}
	if e.Bytes > 0 && v.TgUserID != 0 && s.Notify != nil {
		s.Notify(v.TgUserID, fmt.Sprintf("💰 یک فروش تأیید شد (%s).\n%s گیگ به کیف شما اضافه شد. موجودی: %s گیگ",
			html.EscapeString(o.PlanName), GBText(e.Bytes), GBText(after.Balance)))
	}
	// Once for every further step of sold volume in the month.
	if step := int64(s.St.SettingInt("seller_alert_gb", 0)) * gib; step > 0 && after.MonthBytes/step > before.MonthBytes/step {
		s.tellOwners(fmt.Sprintf("📈 فروش %s در این ماه میلادی از %s گیگ رد شد.\nالان: %d فروش، %s گیگ، %s تومان",
			html.EscapeString(v.Name), GBText(after.MonthBytes/step*step), after.MonthSales, GBText(after.MonthBytes), strconv.FormatInt(after.MonthAmount, 10)))
	}
	return nil
}

func (s *Service) activeSeller(id int64) (store.Seller, error) {
	v, err := s.St.Seller(id)
	if err != nil {
		return v, ErrNoSeller
	}
	if !v.Enable {
		return v, ErrSellerOff
	}
	return v, nil
}

// SellerNewAccount turns gb gigabytes of a seller's wallet into a new account for someone without Telegram here.
func (s *Service) SellerNewAccount(sellerID int64, gb int, label string) (store.Client, error) {
	var zero store.Client
	v, err := s.activeSeller(sellerID)
	if err != nil {
		return zero, err
	}
	if gb < 1 || gb > MaxWalletGB {
		return zero, ErrBadVolume
	}
	inb, err := s.pickInbound(true)
	if err != nil {
		return zero, err
	}
	label = CleanLabel(label, 40)
	entry, err := s.St.Take(v.ID, int64(gb)*gib, store.LedgerSpend, label)
	if err != nil {
		return zero, err
	}
	c := store.Client{
		InboundID: inb, Email: fmt.Sprintf("s%d-%s", v.ID, strings.ToLower(auth.RandString(8))), Enable: true, Note: label,
		TotalBytes: int64(gb) * gib, Expiry: time.Now().AddDate(0, 0, WalletDays).Unix(), IPLimit: s.St.SettingInt("default_ip_limit", 0),
	}
	if err := s.CreateClient(&c); err != nil {
		if uerr := s.St.UndoTake(entry); uerr != nil {
			log.Printf("seller %d: %d GB taken but the account failed and the refund failed: %v", v.ID, gb, uerr)
		}
		return zero, err
	}
	if err := s.St.SetClientSeller(c.ID, v.ID); err != nil {
		log.Printf("seller %d: client %d: %v", v.ID, c.ID, err)
	}
	s.St.SetEntryClient(entry, c.ID)
	s.walletUsed(v, gb, "اکانت جدید "+label, "seller.account", c)
	return c, nil
}

// SellerCharge moves gb gigabytes from a seller's wallet into one of the seller's services. A service that is
// still running keeps its end date (otherwise one gigabyte would buy another month for everything left on it); an
// expired one starts again with these gigabytes only, for WalletDays.
func (s *Service) SellerCharge(sellerID, clientID int64, gb int) (store.Client, error) {
	var zero store.Client
	v, err := s.activeSeller(sellerID)
	if err != nil {
		return zero, err
	}
	if gb < 1 || gb > MaxWalletGB {
		return zero, ErrBadVolume
	}
	s.rows.Lock()
	defer s.rows.Unlock()
	c, err := s.St.SellerClient(v.ID, clientID)
	if err != nil {
		return zero, ErrNotYours
	}
	if c.TotalBytes == 0 {
		return zero, ErrUnlimited
	}
	if c.InboundID == 0 { // the seller would pay for traffic nobody can use
		return zero, ErrNoLocation
	}
	now := time.Now()
	if !c.Enable {
		on := c
		on.Enable = true
		if xray.Eligible(on, now.Unix()) {
			return zero, ErrSwitchedOff // it did not run out, so somebody switched it off on purpose
		}
	}
	add := int64(gb) * gib
	total, expiry := max(c.TotalBytes, c.Used())+add, c.Expiry
	if c.Expiry > 0 && c.Expiry <= now.Unix() {
		total, expiry = c.Used()+add, now.AddDate(0, 0, WalletDays).Unix()
	}
	total = min(total, store.MaxTraffic)
	entry, err := s.St.Take(v.ID, add, store.LedgerSpend, c.Note)
	if err != nil {
		return zero, err
	}
	s.St.SetEntryClient(entry, c.ID)
	rows := append([]store.Client{c}, s.Siblings(c)...)
	for n, g := range rows {
		was := xray.Eligible(g, now.Unix())
		ok, err := s.St.TopUp(g, total, expiry)
		if n == 0 && (err != nil || !ok) { // nothing was changed yet, so the traffic goes back
			if uerr := s.St.UndoTake(entry); uerr != nil {
				log.Printf("seller %d: %d GB taken, client %d not charged and the refund failed: %v", v.ID, gb, g.ID, uerr)
			}
			if err != nil {
				return zero, err
			}
			return zero, ErrChanged
		}
		if err != nil {
			log.Printf("seller %d: charge of client %d: %v", v.ID, g.ID, err)
			return zero, err
		}
		if !ok {
			continue // this location was renewed just now; leave the renewal alone
		}
		s.St.ClearNotices(g.ID)
		fresh, err := s.St.Client(g.ID)
		if err != nil {
			return zero, err
		}
		inb, ierr := s.St.Inbound(g.InboundID)
		if ierr == nil && inb.NodeID == 0 && inb.Enable && !was && xray.Eligible(fresh, now.Unix()) {
			if err := s.X.AddUser(inb, fresh); err != nil {
				if err := s.X.Restart(); err != nil {
					log.Printf("xray sync after charge failed: %v", err)
				}
			}
		}
	}
	if c, err = s.St.Client(c.ID); err != nil {
		return zero, err
	}
	s.walletUsed(v, gb, "شارژ "+c.Note+" ("+c.Email+")", "seller.charge", c)
	return c, nil
}

func (s *Service) walletUsed(v store.Seller, gb int, what, action string, c store.Client) {
	s.Record("seller:"+v.Name, action, fmt.Sprintf("%d GB %s", gb, c.Email))
	left, _ := s.St.Balance(v.ID)
	s.tellOwners(fmt.Sprintf("👤 %s از کیفش %d گیگ استفاده کرد: %s\nموجودی کیف: %s گیگ",
		html.EscapeString(v.Name), gb, html.EscapeString(what), GBText(left)))
}

// AdjustWallet is the owner's gift (gb > 0) or deduction (gb < 0).
func (s *Service) AdjustWallet(sellerID int64, gb int, note, actor string) error {
	v, err := s.St.Seller(sellerID)
	if err != nil {
		return ErrNoSeller
	}
	if gb == 0 || gb > MaxWalletGB || gb < -MaxWalletGB {
		return ErrBadVolume
	}
	note = CleanLabel(note, 120)
	if gb > 0 {
		err = s.St.Give(v.ID, int64(gb)*gib, note)
	} else {
		_, err = s.St.Take(v.ID, int64(-gb)*gib, store.LedgerAdjust, note)
	}
	if err != nil {
		return err
	}
	s.Record(actor, "seller.wallet", fmt.Sprintf("%s %+d GB %s", v.Name, gb, note))
	if gb > 0 && v.TgUserID != 0 && s.Notify != nil {
		left, _ := s.St.Balance(v.ID)
		s.Notify(v.TgUserID, fmt.Sprintf("🎁 %d گیگ هدیه به کیف شما اضافه شد. موجودی: %s گیگ", gb, GBText(left)))
	}
	return nil
}

// Azad — MedyaIT · designed by Saeed

// Package service holds the business logic shared by the web panel and the Telegram bot,
// so "buy in bot" and "create in panel" always run exactly the same code path.
package service

import (
	"errors"
	"fmt"
	"html"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"azad/internal/auth"
	"azad/internal/qr"
	"azad/internal/store"
	"azad/internal/xray"
)

var ErrNotPending = errors.New("order is not awaiting approval (already processed?)")

type Service struct {
	// rows is held while a customer's rows are rearranged, renewed or charged, so a new location cannot miss a renewal.
	rows sync.Mutex
	St   *store.Store
	X    *xray.Manager
	// Notify sends an HTML-formatted message to a Telegram chat (set by main; may be nil).
	Notify func(chatID int64, text string)
	// NotifyPhoto sends a PNG image (used for the QR code of a new subscription; may be nil).
	NotifyPhoto func(chatID int64, png []byte, caption string)
	// PromptPayment tells the buyer how to pay for a new order (set by main; may be nil).
	PromptPayment func(o store.Order, p store.Plan)
	// Probe sends a plain message to a chat and returns Telegram's error, if any (set by the bot; may be nil).
	Probe func(chatID int64, text string) error
	// BotName returns the bot's @username from Telegram (set by the bot; may be nil).
	BotName func() (string, error)
	// Changed is told after a manager changed a customer's service (set by main; may be nil).
	Changed func(before, after store.Client, usageReset bool)
	// Removed is told after a manager deleted a customer's service (set by main; may be nil).
	Removed func(c store.Client)

	adminMu sync.Mutex

	orderMu sync.Mutex
	asked   map[int64][]time.Time // recent order requests per Telegram user
}

var (
	// ErrTooManyOrders means a user opens orders faster than a person buying something would.
	ErrTooManyOrders = errors.New("too many orders in a short time; wait a few minutes")
	// ErrPlanTooSmall means a renewal with a plan that has fewer locations than the service being renewed.
	ErrPlanTooSmall = errors.New("this plan has fewer locations than your service; choose another plan")
)

const (
	orderBurst  = 8 // requests one user may make inside orderWindow
	orderWindow = 10 * time.Minute
	orderPerDay = 20 // orders one user may open in 24 hours
)

// mayOrder counts one request and says whether the user is still inside the limits.
func (s *Service) mayOrder(tg int64, now time.Time) bool {
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	if s.asked == nil || len(s.asked) > 20000 {
		s.asked = map[int64][]time.Time{}
	}
	var keep []time.Time
	for _, t := range s.asked[tg] {
		if now.Sub(t) < orderWindow {
			keep = append(keep, t)
		}
	}
	if len(keep) >= orderBurst {
		s.asked[tg] = keep
		return false
	}
	s.asked[tg] = append(keep, now)
	n, err := s.St.OrdersSince(tg, now.Add(-24*time.Hour).Unix())
	return err != nil || n < orderPerDay
}

// planSize is how many locations a purchase of the plan gives.
func planSize(p store.Plan) int {
	seen := map[int64]bool{}
	for _, id := range p.InboundIDs {
		seen[id] = true
	}
	return max(len(seen), 1)
}

// PlansFor keeps the plans a service may be renewed with: at least as many locations as it has now. A renewal leaves
// the customer's locations as they are, so with a smaller plan they would keep the big service at the small price.
func (s *Service) PlansFor(all []store.Plan, c store.Client) []store.Plan {
	if c.InboundID == 0 { // on no location: a renewal would be money for a service that cannot connect
		return nil
	}
	need := c.GroupSize
	if c.Paid > 0 && c.Paid < need {
		need = c.Paid // locations the owner added by hand do not make a renewal dearer
	}
	out := []store.Plan{}
	for _, p := range all {
		if planSize(p) >= need {
			out = append(out, p)
		}
	}
	return out
}

// ErrPlanGone means the plan is missing or no longer for sale.
var ErrPlanGone = errors.New("this plan is no longer available")

// CreateOrder opens an order for a Telegram user. renewClientID is 0 for a new service, or the id of
// one of the user's own services to renew. Older unpaid orders of the user are cancelled, and the
// buyer gets the payment instructions in the bot chat. The bot menu and the mini app both call this.
func (s *Service) CreateOrder(tgID int64, username string, planID, renewClientID int64) (store.Order, store.Plan, error) {
	var zero store.Order
	p, err := s.St.Plan(planID)
	if err != nil || !p.Active {
		return zero, store.Plan{}, ErrPlanGone
	}
	if renewClientID != 0 {
		c, err := s.St.Client(renewClientID)
		if err != nil || c.TgUserID != tgID {
			return zero, p, errors.New("service not found") // users may only renew their own services
		}
		if c.Trial {
			return zero, p, ErrTrialRenew
		}
		if len(s.PlansFor([]store.Plan{p}, c)) == 0 {
			return zero, p, ErrPlanTooSmall
		}
	}
	if renewClientID == 0 && !s.Sellable(p) {
		return zero, p, ErrPlanGone // nobody should pay for something that cannot be delivered
	}
	now := time.Now()
	if !s.mayOrder(tgID, now) {
		return zero, p, ErrTooManyOrders
	}
	// Asking twice for the same thing reuses the open order instead of adding another row.
	if o, err := s.St.LatestPendingOrder(tgID); err == nil && o.PlanID == p.ID && o.ClientID == renewClientID &&
		o.Amount == p.Price && o.PlanName == p.Name && now.Unix()-o.CreatedAt < 1800 {
		if s.PromptPayment != nil {
			s.PromptPayment(o, p)
		}
		return o, p, nil
	}
	_ = s.St.CancelPending(tgID)
	o := store.Order{TgUserID: tgID, TgUsername: username, PlanID: p.ID, PlanName: p.Name, Amount: p.Price, Status: "pending", ClientID: renewClientID}
	if err := s.St.InsertOrder(&o); err != nil {
		return zero, p, err
	}
	if s.PromptPayment != nil {
		s.PromptPayment(o, p)
	}
	return o, p, nil
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// TLSEnabled reports whether the panel serves HTTPS (certificate + key files exist).
func (s *Service) TLSEnabled() bool {
	return fileExists(s.St.Setting("cert_file")) && fileExists(s.St.Setting("key_file"))
}

// SubHost is the domain customers use for subscriptions, links and the Telegram mini app. It is the panel's own
// domain unless the owner set a separate one (`sub_domain`), so the panel's domain never has to appear in
// anything a customer sees.
func (s *Service) SubHost() string {
	if h := strings.TrimSpace(s.St.Setting("sub_domain")); h != "" {
		return h
	}
	return s.St.Setting("server_domain")
}

// SubCerts returns the certificate the subscription listener and TLS inbounds serve: the subscription
// domain's own pair when it is set and both files exist, otherwise the panel's pair.
func (s *Service) SubCerts() (cert, key string) { return s.St.PublicCert() }

// SubTLSEnabled reports whether the subscription listener (and the mini app on it) serves HTTPS.
func (s *Service) SubTLSEnabled() bool {
	c, _ := s.SubCerts()
	return c != ""
}

// SubCertSeparate reports whether the subscription listener has a certificate of its own.
func (s *Service) SubCertSeparate() bool {
	return fileExists(s.St.Setting("sub_cert_file")) && fileExists(s.St.Setting("sub_key_file"))
}

// SubURL returns the public subscription URL for a sub id.
func (s *Service) SubURL(subID string) string {
	host := s.SubHost()
	if host == "" {
		path := strings.Trim(s.St.Setting("sub_path"), "/")
		if path == "" {
			path = "sub"
		}
		return "/" + path + "/" + subID
	}
	scheme := "http"
	if s.SubTLSEnabled() {
		scheme = "https"
	}
	port := s.St.Setting("sub_port")
	if port == "" {
		port = s.St.Setting("web_port")
	}
	path := strings.Trim(s.St.Setting("sub_path"), "/")
	if path == "" {
		path = "sub"
	}
	return fmt.Sprintf("%s://%s:%s/%s/%s", scheme, host, port, path, subID)
}

// AppURL is the address of the Telegram mini app, or "" when it cannot work: Telegram only opens
// HTTPS pages, so it needs a domain and a certificate. The app is served by the subscription listener.
func (s *Service) AppURL() string {
	if s.St.Setting("tg_app_enabled") == "0" || !s.SubTLSEnabled() {
		return ""
	}
	host, path := s.SubHost(), strings.Trim(s.St.Setting("tg_app_path"), "/")
	if host == "" || path == "" {
		return ""
	}
	port := s.St.Setting("sub_port")
	if port == "" {
		port = s.St.Setting("web_port")
	}
	return fmt.Sprintf("https://%s:%s/%s/", host, port, path)
}

// SubQR renders the subscription URL as a PNG QR code. It needs an absolute URL (server_domain set).
func (s *Service) SubQR(subID string) ([]byte, error) {
	u := s.SubURL(subID)
	if !strings.HasPrefix(u, "http") {
		return nil, errors.New("set a domain in settings so links are absolute")
	}
	return qr.PNG(u, 512)
}

// ---------- clients ----------

// ErrEmailTaken means another client has the same name (upper and lower case count as the same).
var ErrEmailTaken = errors.New("email already exists")

var subIDOK = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// CheckClient refuses values that would harm more than the client itself: a name or credential the core rejects
// (which would keep it from starting for everybody), a name whose traffic cannot be counted, a negative limit (which
// would mean unlimited). old is the client before an edit, or the zero value; what did not change is not checked
// again, so a client from an older version can still be renewed or switched off.
func (s *Service) CheckClient(c, old store.Client) error {
	if c.TotalBytes < 0 || c.Expiry < 0 {
		return errors.New("negative values are not allowed")
	}
	if c.TotalBytes > store.MaxTraffic {
		return errors.New("the traffic limit is too large; use 0 for unlimited")
	}
	if len(c.Note) > 500 {
		return errors.New("the note is too long")
	}
	if c.SubID != old.SubID && !subIDOK.MatchString(c.SubID) {
		return errors.New("subscription id: 8 to 64 letters, digits, dash or underscore")
	}
	if c.InboundID != old.InboundID || c.UUID != old.UUID || c.Email != old.Email {
		inb, err := s.St.Inbound(c.InboundID)
		if err != nil {
			return errors.New("inbound not found")
		}
		if err := xray.CheckUser(inb.Protocol, c.Email, c.UUID); err != nil {
			return err
		}
	}
	if c.Email != old.Email {
		taken, err := s.St.EmailTaken(c.Email, c.ID)
		if err != nil {
			return err
		}
		if taken {
			return ErrEmailTaken
		}
	}
	return nil
}

func (s *Service) CreateClient(c *store.Client) error {
	inb, err := s.St.Inbound(c.InboundID)
	if err != nil {
		return errors.New("inbound not found")
	}
	if c.UUID == "" {
		c.UUID = auth.UUID()
	}
	if c.SubID == "" {
		c.SubID = auth.RandString(16)
	}
	if c.Email == "" {
		c.Email = "u" + auth.RandString(8)
	}
	c.Email = strings.TrimSpace(c.Email)
	if err := s.CheckClient(*c, store.Client{}); err != nil {
		return err
	}
	c.CreatedAt = time.Now().Unix()
	if err := s.St.InsertClient(c); err != nil {
		return err
	}
	// The sale/creation is already durable; a sync problem is logged and healed by the watchdog job.
	// A client on a node is not touched here: that node's agent sees it at its next sync (within a second).
	if inb.NodeID == 0 && inb.Enable && xray.Eligible(*c, time.Now().Unix()) {
		if err := s.X.AddUser(inb, *c); err != nil {
			if err := s.X.Restart(); err != nil {
				log.Printf("xray sync after create failed: %v", err)
			}
		}
	}
	return nil
}

// RotateSub replaces the subscription id of the customer that client id belongs to (a customer's clients
// on several inbounds share one id, so they all move together). The old link stops working at once; the
// proxy connections themselves are untouched, because they use the UUID, not the subscription id.
// If the customer has a Telegram account and the server has a public address, the new link is sent to them,
// and told reports that. Callers that cannot tell the customer must pass them the link some other way.
func (s *Service) RotateSub(id int64) (c store.Client, told bool, err error) {
	c, err = s.St.Client(id)
	if err != nil {
		return c, false, err
	}
	if _, err = s.St.RotateSubID(c.SubID, auth.RandString(16)); err != nil {
		return c, false, err
	}
	if c, err = s.St.Client(id); err != nil {
		return c, false, err
	}
	if u := s.SubURL(c.SubID); c.TgUserID != 0 && s.Notify != nil && strings.HasPrefix(u, "http") {
		s.Notify(c.TgUserID, "🔄 لینک اشتراک شما عوض شد و لینک قبلی دیگه کار نمی‌کنه.\nلینک جدید:\n"+html.EscapeString(u)+
			"\nتوی برنامه‌ی خودت لینک قبلی رو با این جایگزین کن و یک بار به‌روزرسانی بزن. اتصال فعلی‌ات قطع نمیشه.")
		told = true
	}
	return c, told, nil
}

// RotateUUID replaces the connection ids of one customer, for when a config has leaked. The caller restarts the
// core: only that also ends connections that were opened with the old id. The customer is told if they use the bot.
func (s *Service) RotateUUID(id int64) (rows []store.Client, told bool, err error) {
	rows, err = s.St.RotateUUIDs(id, auth.UUID)
	if err != nil || len(rows) == 0 {
		return rows, false, err
	}
	for _, c := range rows {
		if c.TgUserID != 0 && s.Notify != nil {
			s.Notify(c.TgUserID, "🔑 کلید اتصال سرویس شما عوض شد.\nتوی برنامه‌ی خودت اشتراک رو یک بار به‌روزرسانی کن تا دوباره وصل بشی. لینک اشتراک همون قبلیه."+
				"\nاگه کانفیگ رو تکی وارد کرده بودی، از بات دوباره بگیرش.")
			return rows, true, nil
		}
	}
	return rows, false, nil
}

// TellKeysChanged asks every bot customer on the inbound to refresh. It does not wait for Telegram: with many
// customers that would hold the panel's request open for minutes.
func (s *Service) TellKeysChanged(inboundID int64) {
	cs, err := s.St.Clients("inbound_id=?", inboundID)
	if err != nil || s.Notify == nil {
		return
	}
	seen, ids := map[int64]bool{}, []int64{}
	now := time.Now().Unix()
	for _, c := range cs {
		if c.TgUserID != 0 && !seen[c.TgUserID] && xray.Eligible(c, now) {
			seen[c.TgUserID] = true
			ids = append(ids, c.TgUserID)
		}
	}
	send := s.Notify
	go func() {
		for _, id := range ids {
			send(id, "🔑 کلیدهای سرور عوض شد.\nتوی برنامه‌ی خودت اشتراک رو یک بار به‌روزرسانی کن تا دوباره وصل بشی.\nاگه کانفیگ رو تکی وارد کرده بودی، از بات دوباره بگیرش.")
			time.Sleep(50 * time.Millisecond) // under Telegram's limit for a bot
		}
	}()
}

func (s *Service) removeLive(c store.Client) {
	inb, err := s.St.Inbound(c.InboundID)
	if err != nil || inb.NodeID != 0 { // a node drops the client by itself: it is no longer in the state it pulls
		return
	}
	if err := s.X.RemoveUser(inb, c.Email); err != nil {
		if err := s.X.Restart(); err != nil {
			log.Printf("xray sync after remove failed: %v", err)
		}
	}
}

// Siblings returns the other rows of a shared-quota group (empty for a client that is not shared).
func (s *Service) Siblings(c store.Client) []store.Client {
	if !c.Shared || c.SubID == "" {
		return nil
	}
	rows, err := s.St.Clients("shared=1 AND sub_id=? AND id<>?", c.SubID, c.ID)
	if err != nil {
		return nil
	}
	return rows
}

// PropagateEdit copies what belongs to the customer (limit, expiry, on/off, note, Telegram id, device limit) from
// c, already saved, to the other rows of its group. It returns the inbounds of the rows whose right to connect
// changed, so the caller can restart the local core if any of them is on this server.
func (s *Service) PropagateEdit(c store.Client) ([]int64, error) {
	var flipped []int64
	now := time.Now().Unix()
	for _, g := range s.Siblings(c) {
		was := xray.Eligible(g, now)
		g.TotalBytes, g.Expiry, g.Enable, g.Note, g.TgUserID, g.IPLimit = c.TotalBytes, c.Expiry, c.Enable, c.Note, c.TgUserID, c.IPLimit
		if err := s.St.SaveClient(g); err != nil {
			return flipped, err
		}
		if now2, err := s.St.Client(g.ID); err == nil && xray.Eligible(now2, now) != was {
			flipped = append(flipped, g.InboundID)
		}
	}
	return flipped, nil
}

// ResetGroup sets the used traffic of every row in the group of c (c included) back to zero.
func (s *Service) ResetGroup(c store.Client) error {
	for _, g := range append(s.Siblings(c), c) {
		g.Up, g.Down = 0, 0
		if err := s.St.SaveClient(g); err != nil {
			return err
		}
		s.St.ClearNotice(g.ID, "q80") // the quota warning applies again after a reset
	}
	return nil
}

// DisableClient switches off a client whose time or traffic has run out and drops it from the running core. The
// caller's copy may be old (it may have been renewed since it was read), so the row is read again and only the
// switch is written. It reports false when there was nothing to switch off.
func (s *Service) DisableClient(c store.Client) (bool, error) {
	now, err := s.St.Client(c.ID)
	if err != nil || xray.Eligible(now, time.Now().Unix()) {
		return false, err
	}
	ok, err := s.St.SwitchOff(now)
	if err != nil || !ok {
		return false, err
	}
	s.removeLive(now)
	return true, nil
}

func (s *Service) DeleteClient(id int64) error {
	c, err := s.St.Client(id)
	if err != nil {
		return err
	}
	if err := s.St.DeleteClient(id); err != nil {
		return err
	}
	s.removeLive(c)
	return nil
}

// ---------- orders ----------

// nodeUsable is false for an inbound whose node is switched off: nobody can connect there, so nothing should be sold on it.
func (s *Service) nodeUsable(i store.Inbound) bool {
	if i.NodeID == 0 {
		return true
	}
	n, err := s.St.Node(i.NodeID)
	return err == nil && n.Enable
}

// Locations are the inbounds a purchase of the plan lands on: the plan's own list, or the default inbound when the
// plan has none. Every place must exist, be switched on and not sit on a switched-off node; the plan is not sold
// otherwise, because a customer who paid for three locations must not silently get two.
// A drained node is still a place here: this is what delivers an order that may have been paid before the drain.
func (s *Service) Locations(p store.Plan) ([]store.Inbound, error) { return s.locations(p, false) }

// Sellable tells whether a new purchase of the plan may be offered: all its places can be delivered and none of
// them is on a node that is being taken out of sales.
func (s *Service) Sellable(p store.Plan) bool {
	_, err := s.locations(p, true)
	return err == nil
}

// ForSale keeps the plans a new customer may buy.
func (s *Service) ForSale(all []store.Plan) []store.Plan {
	out := []store.Plan{}
	for _, p := range all {
		if s.Sellable(p) {
			out = append(out, p)
		}
	}
	return out
}

func (s *Service) drained(i store.Inbound) bool {
	if i.NodeID == 0 {
		return false
	}
	n, err := s.St.Node(i.NodeID)
	return err == nil && n.Drain
}

func (s *Service) locations(p store.Plan, selling bool) ([]store.Inbound, error) {
	if len(p.InboundIDs) == 0 {
		id, err := s.pickInbound(selling)
		if err != nil {
			return nil, err
		}
		i, err := s.St.Inbound(id)
		return []store.Inbound{i}, err
	}
	var out []store.Inbound
	seen := map[int64]bool{}
	for _, id := range p.InboundIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		i, err := s.St.Inbound(id)
		if err != nil {
			return nil, fmt.Errorf("a location of this plan no longer exists (inbound %d): edit the plan", id)
		}
		if !i.Enable || !s.nodeUsable(i) {
			return nil, fmt.Errorf("a location of this plan is switched off (%s): switch it on or edit the plan", i.Remark)
		}
		if selling && s.drained(i) {
			return nil, fmt.Errorf("a location of this plan is being taken out of sales (%s)", i.Remark)
		}
		out = append(out, i)
	}
	return out, nil
}

// DefaultInboundForTest exposes the inbound a new purchase would go to.
func (s *Service) DefaultInboundForTest() (int64, error) { return s.defaultInbound() }

func (s *Service) defaultInbound() (int64, error) { return s.pickInbound(false) }

// pickInbound chooses the inbound for a plan without locations: the configured one, else the first usable one.
// Drained nodes come last, and not at all when something is being offered for sale.
func (s *Service) pickInbound(selling bool) (int64, error) {
	inbs, err := s.St.Inbounds()
	if err != nil {
		return 0, err
	}
	if id := int64(s.St.SettingInt("default_inbound_id", 0)); id > 0 {
		for k, i := range inbs {
			if i.ID == id {
				inbs = append([]store.Inbound{inbs[k]}, inbs...)
				break
			}
		}
	}
	for _, takeDrained := range []bool{false, true} {
		if takeDrained && selling {
			break
		}
		for _, i := range inbs {
			if i.Enable && s.nodeUsable(i) && (takeDrained || !s.drained(i)) {
				return i.ID, nil
			}
		}
	}
	return 0, errors.New("no enabled inbound exists; create one in the panel first")
}

// DeliveredMessage is the HTML message sent to the buyer after approval.
func (s *Service) DeliveredMessage(c store.Client, planName string, renewed bool) string {
	title := "✅ سرویس شما آماده شد"
	if renewed {
		title = "✅ سرویس شما تمدید شد"
	}
	exp := "نامحدود"
	if c.Expiry > 0 {
		exp = time.Unix(c.Expiry, 0).Format("2006-01-02")
	}
	vol := "نامحدود"
	if c.TotalBytes > 0 {
		vol = fmt.Sprintf("%.0f گیگابایت", float64(c.TotalBytes)/(1<<30))
	}
	if c.Shared && c.GroupSize > 1 {
		vol += fmt.Sprintf(" (مشترک بین %d لوکیشن)", c.GroupSize)
	}
	return fmt.Sprintf("%s\n\nپلن: %s\nحجم: %s\nانقضا: %s\n\nلینک اشتراک (کپی و در برنامه اضافه کنید):\n<code>%s</code>\n\nبرنامه‌های پیشنهادی: v2rayNG، Hiddify، Streisand",
		title, html.EscapeString(planName), vol, exp, html.EscapeString(s.SubURL(c.SubID)))
}

// ApproveOrder delivers (or renews) the service for an order. It is idempotent: only one caller wins.
func (s *Service) ApproveOrder(id int64) (store.Client, error) {
	var zero store.Client
	o, err := s.St.Order(id)
	if err != nil {
		return zero, err
	}
	ok, err := s.St.Transition(id, []string{"pending", "review"}, "processing")
	if err != nil {
		return zero, err
	}
	if !ok {
		return zero, ErrNotPending
	}
	revert := func(e error) (store.Client, error) {
		_, _ = s.St.Transition(id, []string{"processing"}, "review")
		return zero, e
	}
	plan, err := s.St.Plan(o.PlanID)
	if err != nil {
		return revert(errors.New("plan no longer exists"))
	}

	var c store.Client
	renewed := o.ClientID != 0
	var expiry int64
	if plan.Days > 0 {
		expiry = time.Now().AddDate(0, 0, plan.Days).Unix()
	}
	if renewed {
		s.rows.Lock()
		defer s.rows.Unlock()
		c, err = s.St.Client(o.ClientID)
		if err != nil {
			return revert(errors.New("client to renew not found"))
		}
		// A renewal covers the rows the customer already has (all rows of a shared group), not the plan's current
		// locations: adding a location to a plan later does not reach customers who bought before.
		rows := append(s.Siblings(c), c)
		for _, g := range rows {
			g.Up, g.Down = 0, 0
			g.TotalBytes = plan.TotalGB << 30
			g.Expiry = expiry
			wasEnabled := g.Enable
			g.Enable = true
			s.St.ClearNotices(g.ID) // a renewed service gets its expiry and quota warnings again
			if err := s.St.SaveClient(g); err != nil {
				return revert(err)
			}
			if g.ID == c.ID {
				c = g
			}
			inb, ierr := s.St.Inbound(g.InboundID)
			if ierr == nil && inb.NodeID == 0 && inb.Enable && !wasEnabled {
				if err := s.X.AddUser(inb, g); err != nil {
					if err := s.X.Restart(); err != nil {
						log.Printf("xray sync after renew failed: %v", err)
					}
				}
			}
		}
		if c, err = s.St.Client(c.ID); err != nil {
			return revert(err)
		}
	} else {
		locs, err := s.Locations(plan)
		if err != nil {
			return revert(err)
		}
		name := s.buyerName(o.TgUsername) // may ask Telegram, so not under the lock
		s.rows.Lock()                     // two orders of one person approved together must not reach for the same name
		defer s.rows.Unlock()
		names, err := s.freeNames(name, len(locs))
		if err != nil {
			return revert(err)
		}
		var made []store.Client
		for n, inb := range locs {
			g := store.Client{
				InboundID: inb.ID, Email: names[n], Enable: true, TgUserID: o.TgUserID, Note: o.TgUsername,
				TotalBytes: plan.TotalGB << 30, Expiry: expiry, IPLimit: s.St.SettingInt("default_ip_limit", 0),
				Shared: len(locs) > 1,
			}
			if n > 0 {
				g.SubID = made[0].SubID // one subscription lists every location
			}
			if err := s.CreateClient(&g); err != nil {
				for _, m := range made { // a purchase is all or nothing
					if derr := s.DeleteClient(m.ID); derr != nil {
						log.Printf("order %d: undo of client %d failed: %v", id, m.ID, derr)
					}
				}
				return revert(err)
			}
			made = append(made, g)
		}
		if c, err = s.St.Client(made[0].ID); err != nil {
			return revert(err)
		}
	}
	if err := s.finishOrder(o, plan, c.ID); err != nil {
		log.Printf("order %d delivered but status update failed: %v", id, err)
	}
	if s.Notify != nil && o.TgUserID != 0 {
		s.Notify(o.TgUserID, s.DeliveredMessage(c, o.PlanName, renewed))
	}
	if s.NotifyPhoto != nil && o.TgUserID != 0 {
		if png, err := s.SubQR(c.SubID); err == nil {
			s.NotifyPhoto(o.TgUserID, png, "QR کد اشتراک — با برنامه اسکن کنید")
		}
	}
	return c, nil
}

func (s *Service) RejectOrder(id int64) error {
	o, err := s.St.Order(id)
	if err != nil {
		return err
	}
	ok, err := s.St.Transition(id, []string{"pending", "review"}, "rejected")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotPending
	}
	if s.Notify != nil && o.TgUserID != 0 {
		s.Notify(o.TgUserID, "❌ پرداخت شما تأیید نشد. اگر اشتباهی رخ داده با پشتیبانی تماس بگیرید.")
	}
	return nil
}

// NoteChange reports a manager's change to the customer (and, if switched on, to the admins). It never blocks.
func (s *Service) NoteChange(before, after store.Client, usageReset bool) {
	if s.Changed != nil {
		go s.Changed(before, after, usageReset)
	}
}

// NoteRemoved reports a deleted service. It never blocks.
func (s *Service) NoteRemoved(c store.Client) {
	if s.Removed != nil {
		go s.Removed(c)
	}
}

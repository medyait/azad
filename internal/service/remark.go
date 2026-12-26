// Azad — MedyaIT · designed by Saeed

package service

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"azad/internal/store"
	"azad/internal/xray"
)

// Limits and defaults of the subscription settings.
const (
	MaxTemplate     = 200
	MaxSubTitle     = 25  // what Happ and INCY show
	MaxAnnounce     = 200 // the same
	DefaultInterval = 12  // hours between two updates by the app
	DefaultSubRPM   = 60

	// U+200E keeps a number that follows Persian text in one piece
	DefaultInfoTpl     = "📊 {{TRAFFIC_LEFT}}|⏳ {{DAYS_LEFT}} روز"
	DefaultExpiredTpl  = "⛔️ زمان سرویس تمام شد|\u200e{{EXPIRE_DATE}}"
	DefaultDepletedTpl = "🚫 حجم سرویس تمام شد|\u200e{{TRAFFIC_USED}}/{{TRAFFIC_TOTAL}}"
	offText            = "⛔️ سرویس غیرفعال است"
)

// Usage is what a subscription as a whole has used and may use.
type Usage struct{ Used, Total, Expiry int64 }

// UsageOf adds up a subscription's rows. A shared quota is one number, not one per location.
func UsageOf(cs []store.Client) Usage {
	var u Usage
	for _, c := range cs {
		u.Used += c.Up + c.Down
		if !c.Shared || c.Lead {
			u.Total += c.TotalBytes
		}
		if c.Expiry > 0 && (u.Expiry == 0 || c.Expiry < u.Expiry) {
			u.Expiry = c.Expiry
		}
	}
	return u
}

var tplToken = regexp.MustCompile(`\{\{[^{}]*\}\}`)

var tplKnown = map[string]bool{"INBOUND": true, "NODE": true, "FLAG": true, "EMAIL": true, "TRAFFIC_LEFT": true, "TRAFFIC_USED": true,
	"TRAFFIC_TOTAL": true, "DAYS_LEFT": true, "EXPIRE_DATE": true}

// CheckTemplate validates a config name template.
func CheckTemplate(v string) error {
	if utf8.RuneCountInString(v) > MaxTemplate {
		return fmt.Errorf("a config name template can have at most %d characters", MaxTemplate)
	}
	if hasControl(v) {
		return errors.New("a config name template must be one line of plain text")
	}
	for _, t := range tplToken.FindAllString(v, -1) {
		if !tplKnown[strings.Trim(t, "{}")] {
			return fmt.Errorf("unknown token %s", t)
		}
	}
	if rest := tplToken.ReplaceAllString(v, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return errors.New("a token is not closed: write it as {{NAME}}")
	}
	return nil
}

func hasControl(v string) bool {
	return strings.IndexFunc(v, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u202a' || r == '\u202b' || r == '\u202d' || r == '\u202e'
	}) >= 0
}

// expand fills a template. The parts between "|" stand on their own: a part with a token that has nothing to say
// is left out as a whole, so "Germany|📊{{TRAFFIC_LEFT}}" becomes "Germany" where usage is not shown.
func expand(tpl string, v map[string]string) string {
	var out []string
	for _, part := range strings.Split(tpl, "|") {
		drop := false
		p := tplToken.ReplaceAllStringFunc(part, func(t string) string {
			x := v[strings.Trim(t, "{}")]
			drop = drop || x == ""
			return x
		})
		if !drop && strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.TrimSpace(strings.Join(out, "|"))
}

func sizeText(b int64) string {
	if b < 1<<30 {
		return strconv.FormatFloat(float64(b)/(1<<20), 'f', 0, 64) + "MB"
	}
	return strconv.FormatFloat(float64(b)/(1<<30), 'f', 2, 64) + "GB"
}

func (u Usage) tokens(now int64) map[string]string {
	v := map[string]string{"TRAFFIC_USED": sizeText(u.Used), "TRAFFIC_LEFT": "∞", "TRAFFIC_TOTAL": "∞", "DAYS_LEFT": "∞", "EXPIRE_DATE": "∞"}
	if u.Total > 0 {
		v["TRAFFIC_LEFT"], v["TRAFFIC_TOTAL"] = sizeText(max(u.Total-u.Used, 0)), sizeText(u.Total)
	}
	if u.Expiry > 0 {
		v["DAYS_LEFT"] = strconv.Itoa(int(math.Ceil(float64(max(u.Expiry-now, 0)) / 86400)))
		v["EXPIRE_DATE"] = time.Unix(u.Expiry, 0).Format("2006-01-02")
	}
	return v
}

// showsName reports whether config names may carry the account name. For accounts made by the bot that is the
// customer's Telegram username (or, before 2.19.0, their Telegram number), and a config's name is what everybody
// sees in a screenshot. So it takes the owner's word.
func (s *Service) showsName() bool { return s.St.Setting("sub_show_id") == "1" }

// remark is a config's name in the customer's app. u is nil for a config that stands alone: its name is written
// once, so numbers that change have no place in it.
func (s *Service) remark(inb store.Inbound, c store.Client, u *Usage, now int64) string {
	node, country := "", inb.Country
	if inb.NodeID != 0 {
		if n, err := s.St.Node(inb.NodeID); err == nil {
			node = n.Name
			if country == "" {
				country = n.Country
			}
		}
	}
	flag, tpl := FlagOf(country), s.St.Setting("sub_remark")
	place := inb.Remark
	if node != "" {
		place = node + "-" + place
	}
	name := ""
	if tpl == "" {
		name = place
		if s.showsName() || c.TgUserID == 0 {
			name += "-" + c.Email
		}
	} else {
		v := map[string]string{}
		if u != nil {
			v = u.tokens(now)
		}
		v["INBOUND"], v["NODE"], v["FLAG"] = inb.Remark, node, flag
		if s.showsName() {
			v["EMAIL"] = c.Email
		}
		if name = expand(tpl, v); name == "" {
			name = place
		}
	}
	if flag != "" && !strings.Contains(tpl, "{{FLAG}}") {
		name = flag + " " + name
	}
	return name
}

// infoLink is a line in the app's server list that only says something. It points at a closed port of the phone
// itself, so somebody who picks it has no connection rather than an unprotected one.
func infoLink(text string) string {
	return "vless://00000000-0000-0000-0000-000000000000@127.0.0.1:1?encryption=none&security=none&type=tcp#" + url.PathEscape(text)
}

func (s *Service) tpl(key, def string) string {
	if v := s.St.Setting(key); v != "" {
		return v
	}
	return def
}

// SubLines is the content of a subscription: one config per location that works right now. With the info line
// switched on, the first entry shows what is left, and a finished service shows why it is finished instead of an
// empty list. hostOf gives the address for inbounds on this server.
func (s *Service) SubLines(cs []store.Client, host string, now int64) []string {
	u := UsageOf(cs)
	info := s.St.Setting("sub_info") == "1"
	var lines []string
	for _, c := range cs {
		if !xray.Eligible(c, now) {
			continue
		}
		inb, err := s.St.Inbound(c.InboundID)
		if err != nil || !s.Served(inb) {
			continue
		}
		use := &u
		if info || len(lines) > 0 { // usage is said once
			use = nil
		}
		lines = append(lines, s.link(inb, c, host, use, now))
	}
	if !info || len(cs) == 0 {
		return lines
	}
	v := u.tokens(now)
	if s.showsName() {
		v["EMAIL"] = cs[0].Email
	}
	text := ""
	switch {
	case u.Expiry > 0 && u.Expiry <= now:
		text = expand(s.tpl("sub_tpl_expired", DefaultExpiredTpl), v)
	case u.Total > 0 && u.Used >= u.Total:
		text = expand(s.tpl("sub_tpl_depleted", DefaultDepletedTpl), v)
	case len(lines) == 0:
		if text = offText; xray.Eligible(cs[0], now) {
			text = "🟠 فعلاً سروری در دسترس نیست"
		}
	default:
		text = expand(DefaultInfoTpl, v)
	}
	if text == "" {
		text = offText
	}
	return append([]string{infoLink(text)}, lines...)
}

// CheckSubURL accepts an address the customer's app will open: https, or a Telegram link.
func CheckSubURL(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if strings.HasPrefix(v, "@") && tgName.MatchString(v[1:]) {
		return "https://t.me/" + v[1:], nil
	}
	for _, p := range []string{"http://t.me/", "t.me/"} {
		if strings.HasPrefix(strings.ToLower(v), p) {
			v = "https://t.me/" + v[len(p):]
		}
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(v) > 300 ||
		strings.IndexFunc(v, func(r rune) bool { return r <= ' ' || r > '~' || strings.ContainsRune(`"'<>\`, r) }) >= 0 {
		return "", errors.New("the address must start with https:// (or be a Telegram name such as @support)")
	}
	return v, nil
}

// CheckLine validates a short text for customers. Line breaks are allowed only where lines says so.
func CheckLine(what, v string, limit int, lines bool) error {
	if utf8.RuneCountInString(v) > limit {
		return fmt.Errorf("%s can have at most %d characters", what, limit)
	}
	t := v
	if lines {
		t = strings.NewReplacer("\r", "", "\n", "").Replace(v)
	}
	if hasControl(t) {
		return fmt.Errorf("%s must be plain text", what)
	}
	return nil
}

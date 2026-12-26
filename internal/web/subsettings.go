// Azad — MedyaIT · designed by Saeed

package web

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"azad/internal/notify"
	"azad/internal/service"
	"azad/internal/store"
)

// What the subscription says about itself, how accounts of buyers are named, and what is reported to the bot.
var subKeys = []string{"sub_encode", "sub_remark", "sub_show_id", "sub_info", "sub_tpl_expired", "sub_tpl_depleted", "sub_interval", "sub_limit_on", "sub_limit_rpm",
	"sub_title", "sub_support_url", "sub_page", "sub_page_url", "sub_announce", "happ_provider", "happ_hide", "happ_nolimit", "tg_name_on", "tg_name_suffix"}

func init() {
	editable = append(append(editable, subKeys...), notify.Keys...)
	// Every customer's app shows these as buttons or as a message from the shop.
	for _, k := range []string{"sub_support_url", "sub_page_url", "sub_announce", "happ_provider"} {
		sudoSettings[k] = true
	}
}

var providerOK = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// checkStyle validates and normalizes the settings of this file in place.
func checkStyle(in map[string]string) error {
	for k, v := range in {
		v = strings.TrimSpace(v)
		var err error
		switch k {
		case "sub_encode", "sub_show_id", "sub_info", "sub_limit_on", "happ_hide", "happ_nolimit", "tg_name_on":
			if v != "1" {
				v = "0"
			}
		case "sub_remark", "sub_tpl_expired", "sub_tpl_depleted":
			err = service.CheckTemplate(v)
		case "sub_interval":
			v, err = between(v, "the update interval", 1, 168, service.DefaultInterval)
		case "sub_limit_rpm":
			v, err = between(v, "requests per minute", 5, 600, service.DefaultSubRPM)
		case "sub_title":
			err = service.CheckLine("the subscription title", v, service.MaxSubTitle, false)
		case "sub_announce":
			v = strings.ReplaceAll(v, "\r", "")
			err = service.CheckLine("the announcement", v, service.MaxAnnounce, true)
		case "sub_support_url", "sub_page_url":
			v, err = service.CheckSubURL(v)
		case "sub_page":
			if v != "" && v != "sub" && v != "custom" {
				err = errors.New("the profile page must be none, sub or custom")
			}
		case "happ_provider":
			if v != "" && !providerOK.MatchString(v) {
				err = errors.New("the Happ provider ID may have letters, digits, - and _ only")
			}
		case "tg_name_suffix":
			v, err = service.CheckNameSuffix(v)
		default:
			if !notify.Known(k) {
				continue
			}
			v, err = notify.Check(k, v)
		}
		if err != nil {
			return err
		}
		in[k] = v
	}
	return nil
}

func between(v, what string, lo, hi, def int) (string, error) {
	if v == "" {
		return strconv.Itoa(def), nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return "", fmt.Errorf("%s must be a number from %d to %d", what, lo, hi)
	}
	return strconv.Itoa(n), nil
}

// styleDefaults fills in what is in force where nothing was saved.
func styleDefaults(st *store.Store, out map[string]string) {
	def := func(k, v string) {
		if out[k] == "" {
			out[k] = v
		}
	}
	for _, k := range []string{"sub_encode", "tg_name_on"} {
		def(k, "1")
	}
	for _, k := range []string{"sub_show_id", "sub_info", "sub_limit_on", "happ_hide", "happ_nolimit"} {
		def(k, "0")
	}
	def("sub_interval", strconv.Itoa(service.DefaultInterval))
	def("sub_limit_rpm", strconv.Itoa(service.DefaultSubRPM))
	for k, v := range notify.Current(st) {
		out[k] = v
	}
	out["sub_tpl_expired_default"], out["sub_tpl_depleted_default"] = service.DefaultExpiredTpl, service.DefaultDepletedTpl
	out["bot_name"] = st.Setting("bot_name")
	now := time.Now()
	out["server_time"] = now.Format("15:04 MST")
}

// maySub applies the optional limit on downloads per address. It is asked only about subscriptions that exist: an
// unknown address keeps getting the plain 404.
func (s *Server) maySub(w http.ResponseWriter, r *http.Request) bool {
	if s.St.Setting("sub_limit_on") != "1" {
		return true
	}
	if s.subLim.take(ipKey(s.clientIP(r)), time.Minute, s.St.SettingInt("sub_limit_rpm", service.DefaultSubRPM)) {
		return true
	}
	w.Header().Set("Retry-After", "60")
	http.Error(w, "too many requests", http.StatusTooManyRequests)
	return false
}

func b64(v string) string { return "base64:" + base64.StdEncoding.EncodeToString([]byte(v)) }

// subHeaders tells the app how to show the subscription. Apps ignore the ones they do not know.
func (s *Server) subHeaders(w http.ResponseWriter, r *http.Request, id string) {
	h, get := w.Header(), s.St.Setting
	h.Set("Profile-Update-Interval", strconv.Itoa(s.St.SettingInt("sub_interval", service.DefaultInterval)))
	if v := get("sub_title"); v != "" {
		h.Set("Profile-Title", b64(v))
	}
	if v := get("sub_support_url"); v != "" {
		h.Set("Support-Url", v)
	}
	switch get("sub_page") {
	case "sub":
		h.Set("Profile-Web-Page-Url", s.absSub(r, id))
	case "custom":
		if v := get("sub_page_url"); v != "" {
			h.Set("Profile-Web-Page-Url", v)
		}
	}
	if v := get("sub_announce"); v != "" {
		h.Set("Announce", b64(v))
	}
	if l := s.routingLink(); l != "" {
		h.Set("Routing", l) // read by Happ and INCY; other apps ignore it
	}
	// Happ takes these only with a provider ID, which it gives to registered providers.
	if p := get("happ_provider"); p != "" && strings.Contains(strings.ToLower(r.UserAgent()), "happ") {
		h.Set("Providerid", p)
		if get("happ_hide") == "1" {
			h.Set("Hide-Settings", "1")
		}
		if get("happ_nolimit") == "1" {
			h.Set("No-Limit-Enabled", "1")
		}
	}
}

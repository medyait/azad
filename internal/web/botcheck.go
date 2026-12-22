// Azad — medyait · designed by Saeed

package web

import (
	"net/http"
	"strings"
)

type adminProbe struct {
	ID    int64  `json:"id"`
	OK    bool   `json:"ok"`
	Code  string `json:"code,omitempty"`  // notStarted, blocked, deactivated, token, network, other
	Error string `json:"error,omitempty"` // Telegram's own text
}

// probeCode sorts Telegram's error text into something the panel can explain.
func probeCode(err error) string {
	e := strings.ToLower(err.Error())
	switch {
	case strings.Contains(e, "chat not found"):
		return "notStarted" // the person never pressed Start on this bot, or the id is wrong
	case strings.Contains(e, "blocked"):
		return "blocked"
	case strings.Contains(e, "deactivated"):
		return "deactivated"
	case strings.Contains(e, "unauthorized") || strings.Contains(e, "not found"):
		return "token"
	case !strings.HasPrefix(e, "telegram "):
		return "network"
	}
	return "other"
}

// testBot checks the bot token and sends a short message to every admin, so a wrong id, a missing
// "Start" or a blocked bot shows up here instead of as silence.
func (s *Server) testBot(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"pending": s.Svc.AdminNames(), "admins": []adminProbe{}}
	if strings.TrimSpace(s.St.Setting("bot_token")) == "" {
		out["tokenCode"] = "noToken"
		writeJSON(w, 200, out)
		return
	}
	if s.Svc.BotName == nil || s.Svc.Probe == nil {
		out["tokenCode"] = "noBot"
		writeJSON(w, 200, out)
		return
	}
	name, err := s.Svc.BotName()
	if err != nil {
		out["tokenCode"] = probeCode(err)
		out["tokenError"] = err.Error()
		writeJSON(w, 200, out)
		return
	}
	out["bot"] = name
	res := []adminProbe{}
	for _, id := range s.Svc.AdminIDs() {
		p := adminProbe{ID: id, OK: true}
		if err := s.Svc.Probe(id, "✅ اتصال ادمین Azad برقرار است. سفارش‌ها، هشدارها و بکاپ به همین چت می‌آیند."); err != nil {
			p.OK, p.Code, p.Error = false, probeCode(err), err.Error()
		}
		res = append(res, p)
	}
	out["admins"] = res
	writeJSON(w, 200, out)
}

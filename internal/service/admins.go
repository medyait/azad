// Azad — MedyaIT · designed by Saeed

package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// AdminEntry is one item of the bot_admin_ids setting: a numeric Telegram id, or a @username that has
// not been matched to an id yet.
type AdminEntry struct {
	ID   int64
	Name string // lower-case, without "@"; set only while ID is 0
}

func (e AdminEntry) String() string {
	if e.ID != 0 {
		return strconv.FormatInt(e.ID, 10)
	}
	return "@" + e.Name
}

var (
	linkRe = regexp.MustCompile(`(?i)(?:https?://)?(?:t|telegram)\.me/`)
	nameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)
	idRe   = regexp.MustCompile(`^[0-9]{1,18}$`)
)

// asciiDigits turns Persian and Arabic-Indic digits into 0-9, so an id typed on a Persian keyboard works.
func asciiDigits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		}
		return r
	}, s)
}

// ParseAdmins reads the bot_admin_ids setting. Items may be separated by commas (also the Persian one),
// semicolons, spaces, tabs or new lines. An item is a positive number or a username (with or without @,
// or as a t.me link). Items that are neither are returned in bad, so the panel can say what is wrong
// instead of silently ignoring them.
func ParseAdmins(raw string) (list []AdminEntry, bad []string) {
	raw = linkRe.ReplaceAllString(asciiDigits(raw), "@")
	seen := map[string]bool{}
	for _, tok := range strings.FieldsFunc(raw, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '@' || r == '-')
	}) {
		var e AdminEntry
		name := strings.TrimPrefix(tok, "@")
		switch {
		case idRe.MatchString(tok):
			n, err := strconv.ParseInt(tok, 10, 64)
			if err != nil || n <= 0 {
				bad = append(bad, tok)
				continue
			}
			e.ID = n
		case nameRe.MatchString(name):
			e.Name = strings.ToLower(name)
		default:
			bad = append(bad, tok)
			continue
		}
		if k := e.String(); !seen[k] {
			seen[k] = true
			list = append(list, e)
		}
	}
	return list, bad
}

// NormalizeAdmins is the canonical text of a parsed list.
func NormalizeAdmins(list []AdminEntry) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = e.String()
	}
	return strings.Join(parts, ", ")
}

// AdminIDs returns the numeric Telegram ids in bot_admin_ids.
func (s *Service) AdminIDs() []int64 {
	list, _ := ParseAdmins(s.St.Setting("bot_admin_ids"))
	var out []int64
	for _, e := range list {
		if e.ID != 0 {
			out = append(out, e.ID)
		}
	}
	return out
}

// AdminNames returns the @usernames in bot_admin_ids that have not been matched to a numeric id yet.
func (s *Service) AdminNames() []string {
	list, _ := ParseAdmins(s.St.Setting("bot_admin_ids"))
	var out []string
	for _, e := range list {
		if e.ID == 0 {
			out = append(out, e.Name)
		}
	}
	return out
}

// BindAdmin is called with the id and username of someone who just talked to the bot (or opened the mini
// app). When that username is listed in bot_admin_ids, the entry is replaced by the numeric id, so later
// a changed or re-registered username cannot take the place of the admin. It reports whether it bound one.
func (s *Service) BindAdmin(id int64, username string) bool {
	username = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	if id <= 0 || username == "" {
		return false
	}
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	list, _ := ParseAdmins(s.St.Setting("bot_admin_ids"))
	hit := false
	for i, e := range list {
		if e.ID == 0 && e.Name == username {
			list[i] = AdminEntry{ID: id}
			hit = true
		}
	}
	if !hit {
		return false
	}
	// the same person may already be listed by number
	var out []AdminEntry
	seen := map[int64]bool{}
	for _, e := range list {
		if e.ID != 0 {
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
		}
		out = append(out, e)
	}
	if err := s.St.SetSetting("bot_admin_ids", NormalizeAdmins(out)); err != nil {
		return false
	}
	return true
}

// CheckAdminSetting validates a value typed in the panel and returns its canonical form.
func CheckAdminSetting(raw string) (string, error) {
	list, bad := ParseAdmins(raw)
	if len(bad) > 0 {
		return "", fmt.Errorf("invalid admin entry %q: use the numeric Telegram id (send /id to the bot) or a @username", strings.Join(bad, ", "))
	}
	return NormalizeAdmins(list), nil
}

// Azad — MedyaIT · designed by Saeed

package service

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"azad/internal/auth"
)

var (
	tgName   = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)
	suffixOK = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,24}$`)
)

// CheckNameSuffix validates what is put after the "+" of a buyer's account name. Empty means the bot's own name.
func CheckNameSuffix(v string) (string, error) {
	v = strings.TrimLeft(strings.TrimSpace(v), "@+")
	if v != "" && !suffixOK.MatchString(v) {
		return "", errors.New("the text after + may have 1 to 24 English letters, digits and . _ - only")
	}
	return v, nil
}

// buyerName is the account name of someone who buys in the bot: their Telegram username, a plus sign and the
// shop's name, for example reza+ZagrosNet_bot. It is a label for the panel. The configs customers carry around do
// not show it (see remark), and nodes never get it (see node.Build).
//
// The number Telegram gives a user is never part of a name: with it anyone can open that person's profile.
func (s *Service) buyerName(username string) string {
	u := strings.TrimPrefix(strings.TrimSpace(username), "@")
	if s.St.Setting("tg_name_on") == "0" || !tgName.MatchString(u) {
		return "user-" + strings.ToLower(auth.RandString(8))
	}
	suffix, err := CheckNameSuffix(s.St.Setting("tg_name_suffix"))
	if err != nil || suffix == "" {
		suffix = s.shopName()
	}
	return u + "+" + suffix
}

// shopName is the bot's username. The last answer is kept, so an order can be approved while Telegram is away.
func (s *Service) shopName() string {
	if s.BotName != nil {
		if n, err := s.BotName(); err == nil && suffixOK.MatchString(n) {
			if s.St.Setting("bot_name") != n {
				_ = s.St.SetSetting("bot_name", n)
			}
			return n
		}
	}
	if n := s.St.Setting("bot_name"); suffixOK.MatchString(n) {
		return n
	}
	return "bot"
}

// freeNames returns n names that no account has: base, base-2, base-3 and so on, skipping what is taken (a second
// purchase by the same person). Upper and lower case count as the same, as they do for the core.
func (s *Service) freeNames(base string, n int) ([]string, error) {
	taken, err := s.St.EmailsTaken()
	if err != nil {
		return nil, err
	}
	var out []string
	for k := 1; len(out) < n; k++ {
		name := base
		if k > 1 {
			name += "-" + strconv.Itoa(k)
		}
		if !taken[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out, nil
}

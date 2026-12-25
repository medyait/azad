// Azad — MedyaIT · designed by Saeed

package xray

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"azad/internal/store"
)

var uuidOK = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// CheckUser says whether the core can take a client and count its traffic. The counters are named
// "user>>>EMAIL>>>traffic>>>uplink", so a name with ">" in it could never be read back: free, unlimited traffic.
func CheckUser(protocol, email, secret string) error {
	if email == "" || !utf8.ValidString(email) || utf8.RuneCountInString(email) > 64 {
		return errors.New("name: 1 to 64 characters")
	}
	for _, r := range email {
		if !(unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || strings.ContainsRune("._@+-", r)) {
			return errors.New("name: only letters, digits and . _ @ + - are allowed")
		}
	}
	if protocol == "trojan" {
		if len(secret) < 8 || len(secret) > 128 || strings.IndexFunc(secret, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
			return errors.New("password: 8 to 128 printable characters without spaces")
		}
		return nil
	}
	if !uuidOK.MatchString(secret) {
		return errors.New("the id must be a UUID")
	}
	return nil
}

// The core itself is laxer than CheckUser: it takes names with spaces and turns any id of 1 to 30 characters into a
// UUID. Clients made before the check existed may rely on that, so only what really breaks is left out.
var coreUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12}$`)

func coreRefuses(protocol, email, secret string) error {
	switch {
	case strings.Contains(email, ">>>"):
		return errors.New("its traffic cannot be counted with this name")
	case secret == "":
		return errors.New("it has no id")
	case protocol != "trojan" && len(secret) > 30 && !coreUUID.MatchString(secret):
		return errors.New("its id is not a UUID")
	}
	return nil
}

// usable drops the clients the core would refuse, so one bad row (from an older version, or edited by hand) costs one
// customer the connection instead of keeping the core from starting for all of them.
func usable(inbs []store.Inbound, cs []store.Client) []store.Client {
	proto := map[int64]string{}
	for _, i := range inbs {
		proto[i.ID] = i.Protocol
	}
	seen := map[string]bool{}
	out := make([]store.Client, 0, len(cs))
	for _, c := range cs {
		if c.InboundID == 0 { // on no location: nothing to leave out and nothing to report
			continue
		}
		err := coreRefuses(proto[c.InboundID], c.Email, c.UUID)
		if key := strings.ToLower(c.Email); err == nil && seen[key] {
			err = errors.New("another client has the same name")
		} else if err == nil {
			seen[key] = true
		}
		if err != nil {
			log.Printf("xray: client %d is left out: %v", c.ID, err)
			continue
		}
		out = append(out, c)
	}
	return out
}

// ---------- the core's log ----------

const maxLog = 10 << 20

func (m *Manager) logPath() string { return filepath.Join(m.Dir, "xray.log") }

// TrimLog empties xray.log when it grows too large, and once when it still holds access lines: versions before 2.8.0
// let the core write who connected, from where and to which site. The core appends, so this is safe while it runs.
func (m *Manager) TrimLog() {
	st, err := os.Stat(m.logPath())
	if err != nil {
		return
	}
	drop := st.Size() > maxLog
	if !m.logSeen.Swap(true) && !drop {
		if b, err := os.ReadFile(m.logPath()); err == nil {
			drop = strings.Contains(string(b), " accepted tcp:") || strings.Contains(string(b), " accepted udp:")
		}
	}
	if drop {
		_ = os.Truncate(m.logPath(), 0)
	}
}

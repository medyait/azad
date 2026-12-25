// Azad — MedyaIT · designed by Saeed

package bot

import (
	"strings"
	"testing"
	"unicode/utf8"

	"azad/internal/service"
)

// Every guide must fit one Telegram message and have a button, and the Hiddify ones send people to the
// publisher's own pages only.
func TestEveryGuideIsSendable(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range service.Tutorials {
		if seen[g.Key] || len("tut:"+g.Key) > 64 || utf8.RuneCountInString(g.Text) > service.MaxTutorial || g.Title == "" {
			t.Fatalf("guide %q cannot be shown", g.Key)
		}
		seen[g.Key] = true
		if strings.HasPrefix(g.Key, "hiddify_") {
			for _, line := range strings.Split(g.Text, "\n") {
				if strings.Contains(line, "github.com/") && !strings.HasPrefix(line, "github.com/hiddify/hiddify-app/") {
					t.Fatalf("%s: unexpected download address %q", g.Key, line)
				}
			}
		}
	}
	for _, k := range []string{"hiddify_android", "hiddify_ios", "hiddify_windows"} {
		if !seen[k] {
			t.Fatalf("missing %s", k)
		}
	}
}

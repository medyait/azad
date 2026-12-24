package job

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azad/internal/notify"
	"azad/internal/store"
)

// One message when a node stays away, one when it is back, none for a short gap or right after a panel start.
func TestNodeWatchTellsOncePerOutage(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var told []string
	nt := &notify.Notifier{St: st, Admins: func() []int64 { return []int64{1} },
		Out: notify.Sender{Send: func(chat int64, text string) { told = append(told, text) }}}
	n := &store.Node{Name: "<Berlin>", Host: "h", Enable: true}
	if err := st.InsertNode(n, strings.Repeat("a", 40)); err != nil {
		t.Fatal(err)
	}
	t0 := time.Unix(2_000_000_000, 0)
	started := t0.Add(-time.Hour)
	at := func(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }
	seen := func(sec int, running bool) { st.NoteNodeHealth(n.ID, running, "", "", "", "", at(sec).Unix()) }

	watchNodes(st, nt, started, at(0)) // never connected: not an outage
	seen(0, true)
	watchNodes(st, nt, started, at(100)) // quiet, but not for long enough
	if len(told) != 0 {
		t.Fatalf("told too early: %v", told)
	}
	watchNodes(st, nt, started, at(200))
	watchNodes(st, nt, started, at(215))
	if len(told) != 1 || !strings.Contains(told[0], "&lt;Berlin&gt;") {
		t.Fatalf("one escaped message for the outage: %v", told)
	}
	watchNodes(st, nt, at(5000), at(5001)) // the panel restarted: nothing is repeated
	seen(5010, true)
	watchNodes(st, nt, at(5000), at(5012))
	watchNodes(st, nt, at(5000), at(5027))
	if len(told) != 2 || !strings.Contains(told[1], "دوباره") {
		t.Fatalf("one message for the return: %v", told)
	}
	// right after a panel start a silent node gets time to come back
	watchNodes(st, nt, at(9000), at(9060))
	if len(told) != 2 {
		t.Fatalf("told during the grace after a start: %v", told)
	}
	// a node that was switched off is nobody's emergency
	n.Enable = false
	if err := st.SaveNode(*n); err != nil {
		t.Fatal(err)
	}
	watchNodes(st, nt, started, at(20000))
	if got, _ := st.Node(n.ID); got.DownSince != 0 || len(told) != 2 {
		t.Fatalf("switched off: %+v %v", got, told)
	}
}

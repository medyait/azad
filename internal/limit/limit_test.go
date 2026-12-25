// Azad — MedyaIT · designed by Saeed

package limit

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"azad/internal/xray"
)

type fake struct {
	online map[string][]xray.OnlineIP
	pid    int
	rules  map[xray.SrcBan]bool
	adds   int
	cut    []string
	fail   error
	noCut  error
}

func newFake() *fake {
	return &fake{online: map[string][]xray.OnlineIP{}, pid: 1, rules: map[xray.SrcBan]bool{}}
}
func (f *fake) OnlineIPs() (map[string][]xray.OnlineIP, error) { return f.online, f.fail }
func (f *fake) Pid() int                                       { return f.pid }
func (f *fake) SetBans(b []xray.SrcBan) error {
	old := f.rules
	f.rules = map[xray.SrcBan]bool{}
	for _, x := range b {
		if !old[x] {
			f.adds++
		}
		f.rules[x] = true
	}
	return nil
}
func (f *fake) CutSources(s []string) (int, error) {
	f.cut = append(f.cut, s...)
	return len(s), f.noCut
}
func (f *fake) set(email string, ips ...string) {
	var l []xray.OnlineIP
	for _, ip := range ips {
		l = append(l, xray.OnlineIP{IP: ip})
	}
	f.online[email] = l
}

var two = map[string]int{"a@x": 2}

func TestThirdDeviceIsBlockedAndFirstTwoKeepWorking(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1")
	l.Tick(100, two)
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	l.Tick(110, two)
	if len(f.rules) != 0 {
		t.Fatalf("two devices fit a limit of two: %v", f.rules)
	}
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(120, two)
	if !f.rules[xray.SrcBan{Email: "a@x", Source: "3.3.3.3"}] || len(f.rules) != 1 {
		t.Fatalf("only the newcomer must be blocked: %v", f.rules)
	}
	in := l.Snapshot()["a@x"]
	if in.Limit != 2 || !reflect.DeepEqual(in.Devices, []string{"1.1.1.1", "2.2.2.2"}) || !reflect.DeepEqual(in.Blocked, []string{"3.3.3.3"}) {
		t.Fatalf("snapshot: %+v", in)
	}
	// nothing changes while the situation stays the same, and the rule is not added twice
	l.Tick(130, two)
	l.Tick(140, two)
	if f.adds != 1 {
		t.Fatalf("rule must be installed once, was %d times", f.adds)
	}
}

func TestBlockedAddressGetsInWhenASlotFrees(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	l.Tick(100, two)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(110, two)
	// device 2 leaves; its slot is kept for the grace period, so 3.3.3.3 stays blocked
	f.set("a@x", "1.1.1.1", "3.3.3.3")
	l.Tick(120, two)
	if !f.rules[xray.SrcBan{Email: "a@x", Source: "3.3.3.3"}] {
		t.Fatalf("slot of 2.2.2.2 is still held: %v", f.rules)
	}
	// after the grace the slot is free: the block is lifted, then the address is admitted
	f.set("a@x", "1.1.1.1", "3.3.3.3")
	l.Tick(100+slotGrace+30, two)
	if len(f.rules) != 0 {
		t.Fatalf("block should be lifted once a slot is free: %v", f.rules)
	}
	l.Tick(100+slotGrace+40, two)
	in := l.Snapshot()["a@x"]
	if !reflect.DeepEqual(in.Devices, []string{"1.1.1.1", "3.3.3.3"}) || len(in.Blocked) != 0 || len(f.rules) != 0 {
		t.Fatalf("3.3.3.3 should hold a slot now: %+v rules=%v", in, f.rules)
	}
}

func TestIPv6PrivacyAddressesCountAsOneDevice(t *testing.T) {
	if Key("2001:db8:1:2:aaaa:bbbb:cccc:dddd") != Key("2001:db8:1:2:1111:2222:3333:4444") {
		t.Fatal("addresses inside one /64 are one device")
	}
	if Key("2001:db8:1:3::1") == Key("2001:db8:1:2::1") {
		t.Fatal("different /64 are different devices")
	}
	if Key("::ffff:1.2.3.4") != "1.2.3.4" {
		t.Fatalf("v4-mapped must fold to v4: %s", Key("::ffff:1.2.3.4"))
	}
	f := newFake()
	l := New(f)
	one := map[string]int{"a@x": 1}
	f.set("a@x", "2001:db8:1:2:aaaa::1", "2001:db8:1:2:bbbb::2")
	l.Tick(100, one)
	if len(f.rules) != 0 {
		t.Fatalf("two privacy addresses of one phone must not trip a limit of 1: %v", f.rules)
	}
}

func TestRestartedCoreGetsItsRulesBack(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(100, two)
	if len(f.rules) != 1 {
		t.Fatalf("setup: %v", f.rules)
	}
	f.rules = map[xray.SrcBan]bool{} // the core restarted and forgot every rule
	f.pid = 2
	l.Tick(110, two)
	if len(f.rules) != 1 {
		t.Fatalf("rules must be re-installed after a restart: %v", f.rules)
	}
}

func TestRemovingTheLimitLiftsEveryBlock(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(100, two)
	l.Tick(110, map[string]int{}) // limit removed (or client disabled)
	if len(f.rules) != 0 || len(l.Snapshot()) != 0 {
		t.Fatalf("all blocks must go: %v %v", f.rules, l.Snapshot())
	}
}

func TestLoweringTheLimitEvictsTheNewestDevice(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1")
	l.Tick(100, map[string]int{"a@x": 3})
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	l.Tick(110, map[string]int{"a@x": 3})
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	l.Tick(120, map[string]int{"a@x": 1})
	if !f.rules[xray.SrcBan{Email: "a@x", Source: "2.2.2.2"}] || f.rules[xray.SrcBan{Email: "a@x", Source: "1.1.1.1"}] {
		t.Fatalf("the later device must lose its slot: %v", f.rules)
	}
}

func TestUnlimitedClientsAreNeverTouched(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4")
	l.Tick(100, map[string]int{"a@x": 0})
	if len(f.rules) != 0 || f.adds != 0 {
		t.Fatalf("limit 0 means unlimited: %v", f.rules)
	}
}

func TestStaleBlockExpires(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(100, two)
	// 3.3.3.3 never comes back, the others keep both slots: the rule must not live forever
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	for ts := int64(110); ts < 100+banTTL+60; ts += 10 {
		l.Tick(ts, two)
	}
	if len(f.rules) != 0 {
		t.Fatalf("a block nobody triggers must expire: %v", f.rules)
	}
}

func TestOnBlockIsCalledOncePerNewBlock(t *testing.T) {
	f := newFake()
	l := New(f)
	got := make(chan string, 8)
	l.OnBlock = func(email string) { got <- email }
	f.set("a@x", "1.1.1.1", "2.2.2.2")
	l.Tick(100, two)
	select {
	case e := <-got:
		t.Fatalf("no block yet, but OnBlock(%q) was called", e)
	default:
	}
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4") // two extra devices appear in one round
	l.Tick(110, two)
	if e := <-got; e != "a@x" {
		t.Fatalf("OnBlock(%q)", e)
	}
	l.Tick(120, two) // same situation: already blocked, nobody is told again
	select {
	case e := <-got:
		t.Fatalf("second call for the same blocks: %q", e)
	default:
	}
}

// Only the connections of a newly blocked address are closed, once; a core that cannot say who is connected is
// reported instead of looking like a limit that is being enforced.
func TestCutsOnlyNewBlocksAndSaysWhenItCannotEnforce(t *testing.T) {
	f := newFake()
	l := New(f)
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3")
	l.Tick(100, two)
	l.Tick(110, two)
	if !reflect.DeepEqual(f.cut, []string{"3.3.3.3"}) {
		t.Fatalf("cut: %v", f.cut)
	}
	f.fail = errors.New("unknown command -all")
	l.Tick(120, two)
	if !strings.Contains(l.Problem(), "no device limit is enforced") {
		t.Fatalf("problem: %q", l.Problem())
	}
	f.fail = nil
	l.Tick(130, two)
	if l.Problem() != "" {
		t.Fatalf("problem stayed: %q", l.Problem())
	}
	// a new block whose open connections cannot be closed is said out loud too
	f.noCut = errors.New("operation not permitted")
	f.set("a@x", "1.1.1.1", "2.2.2.2", "3.3.3.3", "4.4.4.4")
	l.Tick(140, two)
	if !strings.Contains(l.Problem(), "open ones cannot be closed") {
		t.Fatalf("problem: %q", l.Problem())
	}
}

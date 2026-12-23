// Azad — MedyaIT · designed by Saeed

package live

import "testing"

func TestParsers(t *testing.T) {
	tot, idle, ok := parseCPU("cpu  100 10 50 800 40 5 5 0 0 0")
	if !ok || tot != 1010 || idle != 840 {
		t.Fatalf("cpu: %d %d %v", tot, idle, ok)
	}
	mt, mu := parseMeminfo("MemTotal:  1000 kB\nMemFree: 100 kB\nMemAvailable:  400 kB\n")
	if mt != 1000*1024 || mu != 600*1024 {
		t.Fatalf("mem: %d %d", mt, mu)
	}
	rx, tx := parseNetDev(`Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 999 1 0 0 0 0 0 0 999 1 0 0 0 0 0 0
  eth0: 1000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0
 docker0: 5000 1 0 0 0 0 0 0 5000 1 0 0 0 0 0 0
  ens5: 10 1 0 0 0 0 0 0 20 1 0 0 0 0 0 0
`)
	if rx != 1010 || tx != 2020 {
		t.Fatalf("net: %d %d", rx, tx)
	}
	a, b, c := parseLoad("0.52 0.40 0.30 1/200 1234")
	if a != 0.52 || b != 0.40 || c != 0.30 {
		t.Fatal("load")
	}
	if parseRSS("Name:\txray\nVmRSS:\t  2048 kB\n") != 2048*1024 {
		t.Fatal("rss")
	}
}

// Smoke test against the real /proc of the machine running the tests.
func TestRealProc(t *testing.T) {
	if _, _, ok := parseCPU(readFirstLine("/proc/stat")); !ok {
		t.Skip("no /proc/stat")
	}
	mt, mu := parseMeminfo(readFile("/proc/meminfo"))
	if mt == 0 || mu == 0 || mu > mt {
		t.Fatalf("implausible memory: %d/%d", mu, mt)
	}
	dt, du := diskUsage("/")
	if dt == 0 || du > dt {
		t.Fatalf("implausible disk: %d/%d", du, dt)
	}
}

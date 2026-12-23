// Azad — MedyaIT · designed by Saeed

// Package live samples server health and per-user realtime traffic.
package live

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// Sys is a point-in-time view of the server's health.
type Sys struct {
	CPU       float64 `json:"cpu"` // percent, 0..100
	Cores     int     `json:"cores"`
	MemTotal  uint64  `json:"memTotal"`
	MemUsed   uint64  `json:"memUsed"`
	DiskTotal uint64  `json:"diskTotal"`
	DiskUsed  uint64  `json:"diskUsed"`
	Load1     float64 `json:"load1"`
	Load5     float64 `json:"load5"`
	Load15    float64 `json:"load15"`
	Uptime    int64   `json:"uptime"`  // seconds
	NicRx     int64   `json:"nicRx"`   // bytes/s, all physical NICs
	NicTx     int64   `json:"nicTx"`   // bytes/s
	XrayRSS   uint64  `json:"xrayRss"` // bytes
}

// cpuTimes parses the first line of /proc/stat into (busy+idle total, idle).
func parseCPU(line string) (total, idle uint64, ok bool) {
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	var v []uint64
	for _, s := range f[1:] {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		v = append(v, n)
	}
	// user nice system idle iowait irq softirq steal [guest guest_nice — already inside user/nice]
	n := len(v)
	if n > 8 {
		n = 8
	}
	for _, x := range v[:n] {
		total += x
	}
	idle = v[3]
	if len(v) > 4 {
		idle += v[4]
	}
	return total, idle, true
}

func readFirstLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if sc.Scan() {
		return sc.Text()
	}
	return ""
}

// parseMeminfo returns total and used (total - available) in bytes.
func parseMeminfo(data string) (total, used uint64) {
	var avail, free, buffers, cached uint64
	var haveAvail bool
	for _, ln := range strings.Split(data, "\n") {
		f := strings.Fields(ln)
		if len(f) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(f[1], 10, 64)
		n *= 1024
		switch f[0] {
		case "MemTotal:":
			total = n
		case "MemAvailable:":
			avail, haveAvail = n, true
		case "MemFree:":
			free = n
		case "Buffers:":
			buffers = n
		case "Cached:":
			cached = n
		}
	}
	if !haveAvail {
		avail = free + buffers + cached
	}
	if avail > total {
		avail = total
	}
	return total, total - avail
}

// parseNetDev sums rx/tx bytes of real interfaces (skips loopback and container/virtual bridges).
func parseNetDev(data string) (rx, tx uint64) {
	for _, ln := range strings.Split(data, "\n") {
		i := strings.Index(ln, ":")
		if i < 0 {
			continue
		}
		name := strings.TrimSpace(ln[:i])
		if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") ||
			strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "virbr") || strings.HasPrefix(name, "cni") {
			continue
		}
		f := strings.Fields(ln[i+1:])
		if len(f) < 9 {
			continue
		}
		r, _ := strconv.ParseUint(f[0], 10, 64)
		t, _ := strconv.ParseUint(f[8], 10, 64)
		rx += r
		tx += t
	}
	return
}

func parseLoad(line string) (a, b, c float64) {
	f := strings.Fields(line)
	if len(f) >= 3 {
		a, _ = strconv.ParseFloat(f[0], 64)
		b, _ = strconv.ParseFloat(f[1], 64)
		c, _ = strconv.ParseFloat(f[2], 64)
	}
	return
}

func parseRSS(status string) uint64 {
	for _, ln := range strings.Split(status, "\n") {
		if strings.HasPrefix(ln, "VmRSS:") {
			f := strings.Fields(ln)
			if len(f) >= 2 {
				n, _ := strconv.ParseUint(f[1], 10, 64)
				return n * 1024
			}
		}
	}
	return 0
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func diskUsage(path string) (total, used uint64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	bs := uint64(st.Bsize)
	total = (st.Blocks - st.Bfree + st.Bavail) * bs // same definition as `df`
	used = (st.Blocks - st.Bfree) * bs
	return
}

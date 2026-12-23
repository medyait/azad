package node

import (
	"regexp"
	"strconv"
	"strings"
)

var versionRe = regexp.MustCompile(`^(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)

// ParseVersion reads a release number such as "2.5.0" (no leading "v"). Anything else, such as "dev", is not a
// release and gives ok=false.
func ParseVersion(s string) (v [3]int, ok bool) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return v, false
	}
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// CompareVersions returns -1, 0 or 1; ok is false when either side is not a release number.
func CompareVersions(a, b string) (c int, ok bool) {
	x, ok1 := ParseVersion(a)
	y, ok2 := ParseVersion(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

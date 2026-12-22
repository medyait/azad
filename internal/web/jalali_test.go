package web

import (
	"testing"
	"time"
)

func TestJalaliKnownDates(t *testing.T) {
	for _, c := range []struct{ gy, gm, gd, jy, jm, jd int }{
		{2024, 3, 20, 1403, 1, 1},   // Nowruz 1403
		{2025, 3, 21, 1404, 1, 1},   // Nowruz 1404
		{2026, 3, 21, 1405, 1, 1},   // Nowruz 1405
		{2026, 12, 22, 1405, 10, 1}, // 1 Dey 1405
		{2026, 12, 21, 1405, 9, 30}, // Yalda night is the last day of Azar
		{2027, 3, 20, 1405, 12, 29}, // last day of 1405
		{2000, 1, 1, 1378, 10, 11},
		{1979, 2, 11, 1357, 11, 22},
	} {
		if y, m, d := jalali(c.gy, c.gm, c.gd); y != c.jy || m != c.jm || d != c.jd {
			t.Errorf("%d-%02d-%02d: got %d/%d/%d, want %d/%d/%d", c.gy, c.gm, c.gd, y, m, d, c.jy, c.jm, c.jd)
		}
	}
	// 20:30 UTC is already the next day in Tehran
	if got := tehranStamp(time.Date(2026, 12, 21, 20, 45, 0, 0, time.UTC)); got != "1405/10/01 00:15" {
		t.Errorf("stamp = %q", got)
	}
}

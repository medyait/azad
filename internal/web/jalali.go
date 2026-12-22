package web

import (
	"fmt"
	"time"
)

// Iran has used a fixed UTC+03:30 since the end of daylight saving in 2022.
var tehran = time.FixedZone("IRST", 3*3600+30*60)

// jalali converts a Gregorian date to the Persian calendar.
func jalali(gy, gm, gd int) (int, int, int) {
	cum := [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	jy := 0
	if gy > 1600 {
		jy, gy = 979, gy-1600
	} else {
		gy -= 621
	}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 - 80 + gd + cum[gm-1]
	jy += 33 * (days / 12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	if days < 186 {
		return jy, 1 + days/31, 1 + days%31
	}
	return jy, 7 + (days-186)/30, 1 + (days-186)%30
}

// tehranStamp writes a time as "1405/10/01 18:24" in Tehran time, for messages to the owner.
func tehranStamp(t time.Time) string {
	t = t.In(tehran)
	jy, jm, jd := jalali(t.Year(), int(t.Month()), t.Day())
	return fmt.Sprintf("%04d/%02d/%02d %02d:%02d", jy, jm, jd, t.Hour(), t.Minute())
}

package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseAdmins(t *testing.T) {
	cases := []struct {
		in   string
		want string
		bad  int
	}{
		{"123456789", "123456789", 0},
		{"123, 456", "123, 456", 0},
		{"123،456؛ ۷۸۹", "123, 456, 789", 0},           // Persian comma, semicolon, Persian digits
		{"١٢٣٤٥", "12345", 0},                          // Arabic-Indic digits
		{"@Saeed_Nia\n42\r\n", "@saeed_nia, 42", 0},    // username, new lines, CRLF
		{"https://t.me/MyAdmin 77", "@myadmin, 77", 0}, // link
		{"t.me/abcde", "@abcde", 0},
		{"123 123 @abcde @ABCDE", "123, @abcde", 0}, // duplicates
		{"", "", 0},
		{"12ab", "", 1},    // neither a number nor a username
		{"-100123", "", 1}, // negative: not a user
		{"@ab", "", 1},     // too short for a username
		{"0", "", 1},
	}
	for _, c := range cases {
		l, bad := ParseAdmins(c.in)
		if got := NormalizeAdmins(l); got != c.want || len(bad) != c.bad {
			t.Errorf("%q: got %q bad=%v, want %q bad=%d", c.in, got, bad, c.want, c.bad)
		}
	}
}

func TestCheckAdminSetting(t *testing.T) {
	if v, err := CheckAdminSetting("۱۲۳،@Name_1"); err != nil || v != "123, @name_1" {
		t.Fatalf("%q %v", v, err)
	}
	if _, err := CheckAdminSetting("123, x!y"); err == nil || !strings.Contains(err.Error(), "x") {
		t.Fatalf("a bad item must be named: %v", err)
	}
	// the numbers are what the bot uses; names are kept for later
	l, _ := ParseAdmins("5, @later")
	if !reflect.DeepEqual(l, []AdminEntry{{ID: 5}, {Name: "later"}}) {
		t.Fatalf("%+v", l)
	}
}

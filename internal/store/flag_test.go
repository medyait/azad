package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestADatabaseWithoutTheCountryColumnGetsIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		if strings.Contains(err.Error(), "unknown driver") {
			t.Skip("no SQLite driver linked in this build")
		}
		t.Fatal(err)
	}
	in := Inbound{Remark: "old", Port: 20561, Protocol: "vmess", Network: "ws", Security: "none", Enable: true}
	if err := st.SaveInbound(&in); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec("ALTER TABLE inbounds DROP COLUMN country"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.Inbound(in.ID)
	if err != nil || got.Remark != "old" || got.Country != "" {
		t.Fatalf("%+v %v", got, err)
	}
	got.Country = "SE"
	if err := st.SaveInbound(&got); err != nil {
		t.Fatal(err)
	}
	if got, _ = st.Inbound(in.ID); got.Country != "SE" {
		t.Fatalf("%+v", got)
	}
}

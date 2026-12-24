package node

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func xrayServer(t *testing.T, ver, reports string, corrupt bool) string {
	t.Helper()
	asset, err := xrayAsset()
	if err != nil {
		t.Skip(err)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("xray")
	fmt.Fprintf(w, "#!/bin/sh\necho 'Xray %s (test)'\n", reports)
	_ = z.Close()
	sum := fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
	if corrupt {
		sum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v"+ver+"/"+asset, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(buf.Bytes()) })
	mux.HandleFunc("/v"+ver+"/"+asset+".dgst", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "MD5= x\nSHA2-256= %s\nSHA2-512= y\n", sum)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestFetchXrayChecksWhatItDownloads(t *testing.T) {
	bin := installed(t)
	get := func(base, ver string) error {
		_, tmp, err := fetchXray(context.Background(), http.DefaultClient, base, ver, bin)
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
		return err
	}
	if err := get(xrayServer(t, "9.9.9", "9.9.9", false), "9.9.9"); err != nil {
		t.Fatalf("a good release: %v", err)
	}
	for name, err := range map[string]error{
		"damaged download": get(xrayServer(t, "9.9.9", "9.9.9", true), "9.9.9"),
		"another version":  get(xrayServer(t, "9.9.9", "1.0.0", false), "9.9.9"),
		"not a number":     get(xrayServer(t, "9.9.9", "9.9.9", false), "../../x"),
		"missing release":  get(xrayServer(t, "9.9.9", "9.9.9", false), "8.8.8"),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if !strings.Contains(content(t, bin), "2.4.1") {
		t.Fatal("fetching touched the running binary")
	}
	if XrayNumber("Xray 26.11.9 (Xray, Penetrates Everything.)") != "26.11.9" || XrayNumber("v2ray 5") != "" {
		t.Fatal("XrayNumber")
	}
}

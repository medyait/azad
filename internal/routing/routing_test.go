// Azad — MedyaIT · designed by Saeed

package routing

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func decode(t *testing.T, link string) map[string]any {
	t.Helper()
	const pre = "happ://routing/onadd/"
	if !strings.HasPrefix(link, pre) {
		t.Fatalf("link prefix: %.40s", link)
	}
	raw, err := base64.StdEncoding.DecodeString(link[len(pre):])
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func list(m map[string]any, k string) []string {
	var out []string
	for _, v := range m[k].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func TestProfileDefaultsAreTheDocumentedShape(t *testing.T) {
	l, err := Options{IranDirect: true, BlockAds: true, BlockMalware: true, Rev: 1766000000}.Link()
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, l)
	for _, k := range []string{"Name", "GlobalProxy", "RemoteDNSType", "RemoteDNSIP", "DomesticDNSType", "DomesticDNSIP", "Geoipurl", "Geositeurl",
		"LastUpdated", "DnsHosts", "DirectSites", "DirectIp", "ProxySites", "ProxyIp", "BlockSites", "BlockIp", "DomainStrategy", "FakeDNS"} {
		if _, ok := m[k]; !ok {
			t.Errorf("field %s missing", k)
		}
	}
	if m["Name"] != "Azad" || m["GlobalProxy"] != "true" || m["LastUpdated"] != "1766000000" {
		t.Errorf("basics: %v %v %v", m["Name"], m["GlobalProxy"], m["LastUpdated"])
	}
	if !reflect.DeepEqual(list(m, "DirectSites"), []string{"geosite:ir"}) || !reflect.DeepEqual(list(m, "DirectIp"), []string{"geoip:ir", "geoip:private"}) {
		t.Errorf("direct: %v %v", m["DirectSites"], m["DirectIp"])
	}
	if !reflect.DeepEqual(list(m, "BlockSites"), []string{"geosite:category-ads-all", "geosite:malware", "geosite:phishing", "geosite:cryptominers"}) ||
		!reflect.DeepEqual(list(m, "BlockIp"), []string{"geoip:malware", "geoip:phishing"}) {
		t.Errorf("block: %v %v", m["BlockSites"], m["BlockIp"])
	}
	if !strings.HasPrefix(m["Geoipurl"].(string), "https://") || m["DomesticDNSIP"] != DefaultHomeDNS {
		t.Errorf("defaults: %v %v", m["Geoipurl"], m["DomesticDNSIP"])
	}
}

func TestSwitchesAndCustomLists(t *testing.T) {
	o := Options{BlockAds: true, Direct: []string{"domain:shaparak.ir", "geosite:ir"}, Proxy: []string{"domain:example.org"}, Block: []string{"domain:ads.example.net"}}
	l, err := o.Link()
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, l)
	if got := list(m, "DirectIp"); len(got) != 0 {
		t.Errorf("Iran switch off but DirectIp=%v", got)
	}
	if !reflect.DeepEqual(list(m, "DirectSites"), []string{"domain:shaparak.ir", "geosite:ir"}) {
		t.Errorf("DirectSites=%v", m["DirectSites"])
	}
	if !reflect.DeepEqual(list(m, "ProxySites"), []string{"domain:example.org"}) {
		t.Errorf("ProxySites=%v", m["ProxySites"])
	}
	if !reflect.DeepEqual(list(m, "BlockSites"), []string{"geosite:category-ads-all", "domain:ads.example.net"}) {
		t.Errorf("BlockSites=%v", m["BlockSites"])
	}
	if (Options{}).Empty() == false || o.Empty() {
		t.Error("Empty")
	}
}

func TestParseSites(t *testing.T) {
	got, err := ParseSites("Example.COM, domain:a.ir\nfull:www.b.ir geosite:category-ir\nexample.com")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"domain:example.com", "domain:a.ir", "full:www.b.ir", "geosite:category-ir"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	for _, bad := range []string{"nodot", "geosite:", "geosite:A B", "domain:", "http://x.ir", "a.ir/path", "\"x.ir\"", "domain:-bad.ir", "x..", "geosite:x\\y"} {
		if _, err := ParseSites(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	var many []string
	for i := 0; i <= MaxEntries; i++ {
		many = append(many, "d"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))+".ir")
	}
	if _, err := ParseSites(strings.Join(many, "\n")); err == nil {
		t.Error("list over the limit accepted")
	}
	if s, _ := Normalize("a.ir b.ir"); s != "domain:a.ir\ndomain:b.ir" {
		t.Errorf("Normalize=%q", s)
	}
	if !reflect.DeepEqual(Lines("domain:a.ir\n\n domain:b.ir "), []string{"domain:a.ir", "domain:b.ir"}) {
		t.Error("Lines")
	}
}

func TestLinkSizeLimit(t *testing.T) {
	var b []string
	for i := 0; i < MaxEntries; i++ {
		b = append(b, "domain:"+strings.Repeat("a", 60)+string(rune('a'+i%26))+string(rune('a'+i/26))+".example.com")
	}
	if _, err := (Options{Direct: b, Proxy: b, Block: b}).Link(); err == nil {
		t.Error("oversized profile accepted")
	}
}

func TestChecks(t *testing.T) {
	for _, ok := range []string{"", "https://example.com/geoip.dat"} {
		if CheckURL(ok) != nil {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"http://example.com/a.dat", "ftp://x/y", "https://u:p@example.com/a", "https://", "https://a b.com", "javascript:alert(1)"} {
		if CheckURL(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if CheckDNS("") != nil || CheckDNS("1.1.1.1") != nil || CheckDNS("2606:4700::1111") != nil || CheckDNS("dns.example.com") == nil || CheckDNS("1.1.1.1; rm") == nil {
		t.Error("CheckDNS")
	}
}

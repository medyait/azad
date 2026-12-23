// Azad — MedyaIT · designed by Saeed

package web

import (
	"strconv"
	"strings"
	"time"

	"azad/internal/routing"
)

var routingSwitches = []string{"routing_on", "routing_ir", "routing_ads", "routing_malware"}
var routingLists = []string{"routing_direct", "routing_proxy", "routing_block"}

// routingOpts builds the routing profile options from the saved settings. Never saved means the default:
// the whole feature is off, and its three switches are on once it is turned on.
func (s *Server) routingOpts() (routing.Options, bool) {
	return routingFrom(s.St.Setting), s.St.Setting("routing_on") == "1"
}

func routingFrom(get func(string) string) routing.Options {
	on := func(k string) bool { return get(k) != "0" }
	rev, _ := strconv.ParseInt(get("routing_rev"), 10, 64)
	return routing.Options{
		IranDirect: on("routing_ir"), BlockAds: on("routing_ads"), BlockMalware: on("routing_malware"),
		Direct: routing.Lines(get("routing_direct")), Proxy: routing.Lines(get("routing_proxy")), Block: routing.Lines(get("routing_block")),
		GeoIPURL: get("routing_geoip"), GeoSiteURL: get("routing_geosite"), HomeDNS: get("routing_dns"), Rev: rev,
	}
}

// checkRouting validates and normalises the routing keys of a settings request in place, and checks that the
// profile the new values produce still fits in a response header. It returns whether any routing key is present.
func (s *Server) checkRouting(in map[string]string) (bool, error) {
	touched := false
	for k := range in {
		if strings.HasPrefix(k, "routing_") {
			touched = true
		}
	}
	if !touched {
		return false, nil
	}
	for _, k := range routingSwitches {
		if v, ok := in[k]; ok {
			if strings.TrimSpace(v) != "1" {
				v = "0"
			}
			in[k] = strings.TrimSpace(v)
		}
	}
	for _, k := range routingLists {
		if v, ok := in[k]; ok {
			n, err := routing.Normalize(v)
			if err != nil {
				return true, err
			}
			in[k] = n
		}
	}
	for _, k := range []string{"routing_geoip", "routing_geosite"} {
		if v, ok := in[k]; ok {
			v = strings.TrimSpace(v)
			if err := routing.CheckURL(v); err != nil {
				return true, err
			}
			in[k] = v
		}
	}
	if v, ok := in["routing_dns"]; ok {
		v = strings.TrimSpace(v)
		if err := routing.CheckDNS(v); err != nil {
			return true, err
		}
		in["routing_dns"] = v
	}
	merged := func(k string) string {
		if v, ok := in[k]; ok {
			return strings.TrimSpace(v)
		}
		return s.St.Setting(k)
	}
	if _, err := routingFrom(merged).Link(); err != nil {
		return true, err
	}
	return true, nil
}

// bumpRouting marks the profile as changed. Apps compare this number to decide that the profile they hold is old.
func (s *Server) bumpRouting() {
	n := time.Now().Unix()
	if old, _ := strconv.ParseInt(s.St.Setting("routing_rev"), 10, 64); old >= n {
		n = old + 1 // two changes in one second must still be told apart
	}
	_ = s.St.SetSetting("routing_rev", strconv.FormatInt(n, 10))
}

// routingLink is the happ:// link for the current settings, or "" when the feature is off or the profile is unusable.
func (s *Server) routingLink() string {
	o, on := s.routingOpts()
	if !on || o.Empty() {
		return ""
	}
	l, err := o.Link()
	if err != nil {
		return ""
	}
	return l
}

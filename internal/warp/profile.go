// Package warp parses Cloudflare WARP WireGuard profiles for Xray and system WireGuard.
package warp

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Profile struct {
	PrivateKey string
	Addresses  []string
	DNS        []string
	PublicKey  string
	Endpoint   string
	AllowedIPs []string
	Keepalive  int
	Reserved   []int
	MTU        int
}

func Parse(data []byte) (Profile, error) {
	var p Profile
	section := ""
	s := bufio.NewScanner(strings.NewReader(string(data)))
	for s.Scan() {
		raw := strings.TrimSpace(s.Text())
		if strings.HasPrefix(strings.ToLower(raw), "# reserved") {
			if kv := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "#"), "#")), "=", 2); len(kv) == 2 {
				for _, x := range split(kv[1]) {
					if n, e := strconv.Atoi(x); e == nil {
						p.Reserved = append(p.Reserved, n)
					}
				}
			}
		}
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, v := strings.ToLower(strings.TrimSpace(kv[0])), strings.TrimSpace(kv[1])
		vals := split(v)
		switch section {
		case "interface":
			switch k {
			case "privatekey":
				p.PrivateKey = v
			case "address":
				p.Addresses = append(p.Addresses, vals...)
			case "dns":
				p.DNS = append(p.DNS, vals...)
			case "mtu":
				p.MTU, _ = strconv.Atoi(v)
			}
		case "peer":
			switch k {
			case "publickey":
				p.PublicKey = v
			case "endpoint":
				p.Endpoint = v
			case "allowedips":
				p.AllowedIPs = append(p.AllowedIPs, vals...)
			case "persistentkeepalive":
				p.Keepalive, _ = strconv.Atoi(v)
			case "reserved":
				for _, x := range vals {
					n, e := strconv.Atoi(x)
					if e == nil {
						p.Reserved = append(p.Reserved, n)
					}
				}
			}
		}
	}
	if err := s.Err(); err != nil {
		return p, err
	}
	if p.PrivateKey == "" || p.PublicKey == "" || p.Endpoint == "" || len(p.Addresses) == 0 {
		return p, errors.New("WARP profile is incomplete: need PrivateKey, Address, PublicKey and Endpoint")
	}
	if _, _, err := net.SplitHostPort(p.Endpoint); err != nil {
		return p, fmt.Errorf("invalid WARP endpoint %q: %w", p.Endpoint, err)
	}
	if len(p.Reserved) != 0 && len(p.Reserved) != 3 {
		return p, errors.New("reserved must contain exactly 3 integers")
	}
	for _, n := range p.Reserved {
		if n < 0 || n > 255 {
			return p, errors.New("reserved values must be between 0 and 255")
		}
	}
	if len(p.AllowedIPs) == 0 {
		p.AllowedIPs = []string{"0.0.0.0/0", "::/0"}
	}
	if p.MTU == 0 {
		p.MTU = 1280
	}
	return p, nil
}

func split(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		x = strings.TrimSpace(x)
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func Load(path string) (Profile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	return Parse(b)
}

// LoadWithAccount reads a wgcf profile and derives the three Cloudflare WARP
// reserved bytes from the registered account client_id. Standard wg-quick
// intentionally does not support this proprietary packet field; Xray does.
func LoadWithAccount(profilePath, accountPath string) (Profile, error) {
	p, err := Load(profilePath)
	if err != nil {
		return p, err
	}
	if len(p.Reserved) == 0 {
		raw, err := os.ReadFile(accountPath)
		if err != nil {
			return p, fmt.Errorf("read WARP account metadata: %w", err)
		}
		clientID := ""
		sc := bufio.NewScanner(strings.NewReader(string(raw)))
		for sc.Scan() {
			line := strings.TrimSpace(strings.SplitN(sc.Text(), "#", 2)[0])
			kv := strings.SplitN(line, "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "client_id") {
				clientID = strings.Trim(strings.TrimSpace(kv[1]), "\"'")
				break
			}
		}
		if err := sc.Err(); err != nil {
			return p, err
		}
		if clientID == "" {
			return p, errors.New("WARP account metadata has no client_id; regenerate the account/profile")
		}
		decoded, err := base64.StdEncoding.DecodeString(clientID)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(clientID)
		}
		if err != nil {
			decoded, err = base64.RawURLEncoding.DecodeString(clientID)
		}
		if err != nil || len(decoded) < 3 {
			return p, errors.New("WARP account client_id is not valid base64 data")
		}
		p.Reserved = []int{int(decoded[0]), int(decoded[1]), int(decoded[2])}
	}
	return p, nil
}

func (p Profile) XrayOutbound(tag string) map[string]any {
	peer := map[string]any{"endpoint": p.Endpoint, "publicKey": p.PublicKey, "allowedIPs": p.AllowedIPs}
	if p.Keepalive > 0 {
		peer["keepAlive"] = p.Keepalive
	}
	dns := p.DNS
	if len(dns) == 0 {
		dns = []string{"1.1.1.1", "1.0.0.1", "2606:4700:4700::1111", "2606:4700:4700::1001"}
	}
	settings := map[string]any{"secretKey": p.PrivateKey, "address": p.Addresses, "peers": []any{peer}, "mtu": p.MTU, "remoteDNS": dns, "noKernelTun": true}
	if len(p.Reserved) == 3 {
		settings["reserved"] = p.Reserved
	}
	return map[string]any{"tag": tag, "protocol": "wireguard", "settings": settings}
}

// NormalizeRoutes validates explicit host/system routes. Default routes are rejected
// so the WARP interface cannot silently replace the server's management route.
func NormalizeRoutes(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("invalid WARP route %q: expected CIDR", item)
		}
		ones, _ := network.Mask.Size()
		if ones == 0 {
			return nil, errors.New("default routes (0.0.0.0/0 and ::/0) are disabled for system WARP to protect server access")
		}
		ip := network.IP
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return nil, fmt.Errorf("unsafe local or special-purpose WARP route: %s", network.String())
		}
		value := network.String()
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out, nil
}

// SystemConfig creates an isolated wg-quick profile. Table=off prevents wg-quick
// from replacing the host's default route; administrators can add explicit routes later.
func (p Profile) SystemConfig() string {
	var b strings.Builder
	fmt.Fprintf(&b, "[Interface]\nPrivateKey = %s\nAddress = %s\n", p.PrivateKey, strings.Join(p.Addresses, ", "))
	fmt.Fprintf(&b, "MTU = %d\nTable = off\n\n[Peer]\nPublicKey = %s\nAllowedIPs = %s\nEndpoint = %s\n", p.MTU, p.PublicKey, strings.Join(p.AllowedIPs, ", "), p.Endpoint)
	if p.Keepalive > 0 {
		fmt.Fprintf(&b, "PersistentKeepalive = %d\n", p.Keepalive)
	}
	return b.String()
}

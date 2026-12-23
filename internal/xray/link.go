// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"

	"azad/internal/store"
)

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

// Link builds a share link (vless://, vmess://, trojan://) for a client.
func Link(i store.Inbound, c store.Client, host, remark string) string {
	q := url.Values{}
	q.Set("type", i.Network)
	switch i.Network {
	case "ws":
		q.Set("path", i.Path)
		if i.Host != "" {
			q.Set("host", i.Host)
		}
	case "grpc":
		q.Set("serviceName", i.Path)
		q.Set("mode", "gun")
	}
	switch i.Security {
	case "reality":
		q.Set("security", "reality")
		q.Set("pbk", i.RealityPub)
		q.Set("fp", firstNonEmpty(i.Fingerprint, "chrome"))
		q.Set("sni", i.RealitySNI)
		q.Set("sid", i.RealitySID)
		if i.Protocol == "vless" && i.Network == "tcp" {
			q.Set("flow", "xtls-rprx-vision")
		}
	case "tls":
		q.Set("security", "tls")
		q.Set("sni", firstNonEmpty(i.Host, host))
		q.Set("fp", firstNonEmpty(i.Fingerprint, "chrome"))
	default:
		q.Set("security", "none")
	}
	frag := url.PathEscape(remark)
	switch i.Protocol {
	case "vless":
		q.Set("encryption", "none")
		return fmt.Sprintf("vless://%s@%s:%d?%s#%s", c.UUID, host, i.Port, q.Encode(), frag)
	case "trojan":
		return fmt.Sprintf("trojan://%s@%s:%d?%s#%s", url.PathEscape(c.UUID), host, i.Port, q.Encode(), frag)
	case "vmess":
		tls := ""
		if i.Security == "tls" {
			tls = "tls"
		}
		j, _ := json.Marshal(map[string]any{
			"v": "2", "ps": remark, "add": host, "port": i.Port, "id": c.UUID, "aid": 0, "scy": "auto",
			"net": i.Network, "type": "none", "host": i.Host, "path": i.Path, "tls": tls,
			"sni": firstNonEmpty(i.Host, host),
		})
		return "vmess://" + base64.StdEncoding.EncodeToString(j)
	}
	return ""
}

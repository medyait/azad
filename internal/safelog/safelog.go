// Azad — MedyaIT · designed by Saeed

// Package safelog keeps customers' addresses out of the system journal. People paste the journal into chats when
// something breaks, and Go's own HTTP server writes the address of everyone whose TLS handshake fails.
package safelog

import (
	"io"
	"net/netip"
	"regexp"
	"strings"
)

// Mask is written in place of an address.
const Mask = "[ip]"

var addrLike = regexp.MustCompile(`[0-9A-Fa-f:.]{3,}`)

// Clean replaces every public IPv4 and IPv6 address. Private, loopback and unspecified ones stay: they say
// nothing about a customer and are needed to read a "listening on" line.
func Clean(s string) string {
	return addrLike.ReplaceAllStringFunc(s, func(t string) string {
		core := strings.TrimRight(t, ".:")
		tail := t[len(core):]
		if a, err := netip.ParseAddr(core); err == nil {
			if public(a) {
				return Mask + tail
			}
			return t
		}
		if ap, err := netip.ParseAddrPort(core); err == nil && public(ap.Addr()) {
			return Mask + core[strings.LastIndexByte(core, ':'):] + tail
		}
		return t
	})
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	return !(a.IsUnspecified() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast())
}

type writer struct{ w io.Writer }

// New wraps the destination of the standard logger.
func New(w io.Writer) io.Writer { return writer{w} }

func (w writer) Write(p []byte) (int, error) {
	if _, err := io.WriteString(w.w, Clean(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil // the logger only wants to know that its line was taken
}

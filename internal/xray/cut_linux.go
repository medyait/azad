// Azad — MedyaIT · designed by Saeed

package xray

import (
	"encoding/binary"
	"fmt"
	"net"
	"syscall"
)

// The kernel's socket diagnostics interface (the one `ss -K` uses). It needs root, which the panel has, and a
// kernel built with CONFIG_INET_DIAG_DESTROY, which the usual server distributions are.
const (
	netlinkSockDiag = 4
	sockDiagByFam   = 20
	sockDestroy     = 21
	sockIDLen       = 48 // struct inet_diag_sockid
	tcpEstablished  = 1
	tcpCloseWait    = 8
)

// cutSockets closes every TCP connection from one of the sources to one of the local ports.
func cutSockets(ports []int, sources []string) (int, error) {
	if len(ports) == 0 || len(sources) == 0 {
		return 0, nil
	}
	local := map[int]bool{}
	for _, p := range ports {
		local[p] = true
	}
	var nets []*net.IPNet
	for _, s := range sources {
		if _, n, err := net.ParseCIDR(s); err == nil {
			nets = append(nets, n)
		} else if ip := net.ParseIP(s); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				nets = append(nets, &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)})
			} else {
				nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
			}
		}
	}
	if len(nets) == 0 {
		return 0, nil
	}
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, netlinkSockDiag)
	if err != nil {
		return 0, fmt.Errorf("socket diagnostics: %w", err)
	}
	defer syscall.Close(fd)
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: 2})

	type found struct {
		family byte
		id     [sockIDLen]byte
	}
	var hit []found
	// 0.0.0.0 listeners are dual stack in the core, so IPv4 customers appear in the IPv6 table as well
	for _, fam := range []byte{syscall.AF_INET, syscall.AF_INET6} {
		states := uint32(1<<tcpEstablished | 1<<tcpCloseWait)
		err := diag(fd, sockDiagByFam, syscall.NLM_F_REQUEST|syscall.NLM_F_DUMP, fam, states, nil, func(m []byte) {
			if len(m) < 4+sockIDLen {
				return
			}
			id := m[4 : 4+sockIDLen]
			if !local[int(binary.BigEndian.Uint16(id[0:2]))] {
				return
			}
			n := 4
			if m[0] == syscall.AF_INET6 {
				n = 16
			}
			remote := net.IP(append([]byte(nil), id[20:20+n]...))
			if v4 := remote.To4(); v4 != nil {
				remote = v4
			}
			for _, nw := range nets {
				if nw.Contains(remote) {
					f := found{family: m[0]}
					copy(f.id[:], id)
					hit = append(hit, f)
					return
				}
			}
		})
		if err != nil {
			return 0, fmt.Errorf("list connections: %w", err)
		}
	}
	cut := 0
	for _, f := range hit {
		err := diag(fd, sockDestroy, syscall.NLM_F_REQUEST|syscall.NLM_F_ACK, f.family, 0xffffffff, f.id[:], nil)
		switch err {
		case nil:
			cut++
		case syscall.ENOENT: // closed by itself in the meantime
		default:
			return cut, fmt.Errorf("close connection: %w", err)
		}
	}
	return cut, nil
}

// diag sends one inet_diag request and reads the answer: each listed socket goes to each, and the call ends at
// the end of a dump or at the kernel's acknowledgement.
func diag(fd int, typ uint16, flags uint16, family byte, states uint32, id []byte, each func([]byte)) error {
	req := make([]byte, syscall.NLMSG_HDRLEN+8+sockIDLen)
	ne := binary.NativeEndian
	ne.PutUint32(req[0:], uint32(len(req)))
	ne.PutUint16(req[4:], typ)
	ne.PutUint16(req[6:], flags)
	body := req[syscall.NLMSG_HDRLEN:]
	body[0], body[1] = family, syscall.IPPROTO_TCP
	ne.PutUint32(body[4:], states)
	copy(body[8:], id)
	if err := syscall.Sendto(fd, req, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	for {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil {
			return err
		}
		msgs, err := syscall.ParseNetlinkMessage(buf[:n])
		if err != nil {
			return err
		}
		for _, m := range msgs {
			switch m.Header.Type {
			case syscall.NLMSG_DONE:
				return nil
			case syscall.NLMSG_ERROR:
				if len(m.Data) >= 4 {
					if code := int32(ne.Uint32(m.Data)); code != 0 {
						return syscall.Errno(-code)
					}
				}
				return nil
			default:
				if each != nil {
					each(m.Data)
				}
			}
		}
	}
}

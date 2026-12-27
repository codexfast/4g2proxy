package proxy

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"strconv"
	"time"
)

func (s *Server) handleSOCKS5(c net.Conn, br *bufio.Reader) {
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(br, hdr); err != nil || hdr[0] != 5 {
		return
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	want := byte(0x00)
	if s.authEnabled() {
		want = 0x02
	}
	if !bytes.Contains(methods, []byte{want}) {
		_, _ = c.Write([]byte{5, 0xff})
		return
	}
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := c.Write([]byte{5, want}); err != nil {
		return
	}
	if want == 0x02 && !s.socksAuth(c, br) {
		return
	}

	// pedido: ver, cmd, rsv, atyp
	req := make([]byte, 4)
	if _, err := io.ReadFull(br, req); err != nil || req[0] != 5 {
		return
	}
	if req[1] != 1 { // só CONNECT
		_ = writeSocksReply(c, 0x07)
		return
	}
	var host string
	switch req[3] {
	case 1:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(br, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 3:
		n, err := br.ReadByte()
		if err != nil {
			return
		}
		dom := make([]byte, int(n))
		if _, err := io.ReadFull(br, dom); err != nil {
			return
		}
		host = string(dom)
	case 4:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(br, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	default:
		return
	}
	portb := make([]byte, 2)
	if _, err := io.ReadFull(br, portb); err != nil {
		return
	}
	port := int(portb[0])<<8 | int(portb[1])
	_ = c.SetDeadline(time.Time{})

	target := net.JoinHostPort(host, strconv.Itoa(port))
	remote, err := s.Dialer.Dial("tcp", target)
	if err != nil {
		code := byte(0x01)
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			code = 0x06
		}
		_ = writeSocksReply(c, code)
		return
	}
	if err := writeSocksReply(c, 0x00); err != nil {
		_ = remote.Close()
		return
	}
	relayClient(c, br, remote)
}

func (s *Server) socksAuth(c net.Conn, br *bufio.Reader) bool {
	// ver, ulen, user, plen, pass (RFC 1929)
	ver, err := br.ReadByte()
	if err != nil || ver != 1 {
		return false
	}
	ulen, err := br.ReadByte()
	if err != nil {
		return false
	}
	user := make([]byte, int(ulen))
	if _, err := io.ReadFull(br, user); err != nil {
		return false
	}
	plen, err := br.ReadByte()
	if err != nil {
		return false
	}
	pass := make([]byte, int(plen))
	if _, err := io.ReadFull(br, pass); err != nil {
		return false
	}
	if sameSecret(string(user), s.User) && sameSecret(string(pass), s.Pass) {
		_, _ = c.Write([]byte{1, 0})
		return true
	}
	_, _ = c.Write([]byte{1, 1})
	return false
}

func writeSocksReply(c net.Conn, code byte) error {
	_, err := c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}

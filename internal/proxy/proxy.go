package proxy

import (
	"bufio"
	"crypto/subtle"
	"io"
	"log"
	"net"
	"time"
)

// Server expõe SOCKS5 e HTTP proxy na mesma porta.
type Server struct {
	Addr   string
	User   string
	Pass   string
	Dialer *net.Dialer
}

func New(addr, user, pass string) *Server {
	return &Server{
		Addr: addr,
		User: user,
		Pass: pass,
		Dialer: &net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		},
	}
}

func (s *Server) authEnabled() bool { return s.User != "" || s.Pass != "" }

func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	log.Printf("[proxy] SOCKS5/HTTP ouvindo em %s (auth=%v)", ln.Addr(), s.authEnabled())
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.serve(c)
	}
}

func (s *Server) serve(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	first, err := br.Peek(1)
	if err != nil {
		return
	}
	if first[0] == 0x05 {
		s.handleSOCKS5(c, br)
	} else {
		s.handleHTTP(c, br)
	}
}

func sameSecret(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// relayClient copia clientReader -> remote e remote -> c até um dos lados fechar.
func relayClient(c net.Conn, clientReader io.Reader, remote net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(remote, clientReader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(c, remote)
		done <- struct{}{}
	}()
	<-done
	_ = remote.Close()
	_ = c.Close()
	<-done
}

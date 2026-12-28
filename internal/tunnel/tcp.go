// Package tunnel carries destination TCP connections over the phone's yamux
// session. Proxy authentication and parsing remain on the VPS.
package tunnel

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/yamux"
)

const Version = 2
const DialPrefix = "\x00DIAL "

func validAddress(address string) bool {
	if strings.ContainsAny(address, "\r\n\x00") {
		return false
	}
	host, port, err := net.SplitHostPort(address)
	n, parseErr := strconv.Atoi(port)
	return err == nil && parseErr == nil && host != "" && n > 0 && n <= 65535
}

func Open(session *yamux.Session, address string) (net.Conn, error) {
	if !validAddress(address) {
		return nil, errors.New("destino TCP inválido")
	}
	stream, err := session.OpenStream()
	if err != nil {
		return nil, err
	}
	_ = stream.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err = io.WriteString(stream, DialPrefix+address+"\n"); err == nil {
		var reply [1]byte
		_, err = io.ReadFull(stream, reply[:])
		if err == nil && reply[0] != 0 {
			err = errors.New("celular não conseguiu conectar ao destino")
		}
	}
	if err != nil {
		_ = stream.Close()
		return nil, err
	}
	_ = stream.SetDeadline(time.Time{})
	return stream, nil
}

// Serve handles a destination supplied by the authenticated VPS. The caller
// has consumed DialPrefix+address+"\n"; reader may already contain payload.
func Serve(stream net.Conn, reader *bufio.Reader, address string) {
	defer stream.Close()
	if !validAddress(address) {
		_, _ = stream.Write([]byte{1})
		return
	}
	remote, err := net.DialTimeout("tcp", address, 15*time.Second)
	if err != nil {
		_, _ = stream.Write([]byte{1})
		return
	}
	defer remote.Close()
	if _, err := stream.Write([]byte{0}); err != nil {
		return
	}
	_ = stream.SetDeadline(time.Time{})
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(remote, reader); done <- struct{}{} }()
	go func() { _, _ = io.Copy(stream, remote); done <- struct{}{} }()
	<-done
	_ = stream.Close()
	_ = remote.Close()
	<-done
}

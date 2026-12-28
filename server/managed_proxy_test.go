package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"4g2proxy/internal/tunnel"
	"github.com/hashicorp/yamux"
)

// Real proxy parsing + real yamux + loopback destinations, without a phone/VPS.
func testManagedPhone(t *testing.T) (*Server, *Phone, *atomic.Int32) {
	t.Helper()
	a, b := net.Pipe()
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	serverSession, err := yamux.Server(a, cfg)
	if err != nil {
		t.Fatal(err)
	}
	phoneSession, err := yamux.Client(b, cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := &Phone{cfg: PhoneConfig{Name: "phone1", Token: "test-token", ProxyListen: "127.0.0.1:10801",
		ProxyUser: "demo", ProxyPass: "old-test-password"}, session: serverSession, online: true}
	s := &Server{cfgPath: filepath.Join(t.TempDir(), "config.json"), phones: map[string]*Phone{"phone1": p}}
	var dials atomic.Int32
	t.Cleanup(func() { p.close(); _ = phoneSession.Close() })
	go func() {
		for {
			st, err := phoneSession.AcceptStream()
			if err != nil {
				return
			}
			go func() {
				reader := bufio.NewReader(st)
				line, err := reader.ReadString('\n')
				if err != nil || !strings.HasPrefix(line, tunnel.DialPrefix) {
					_ = st.Close()
					return
				}
				dials.Add(1)
				tunnel.Serve(st, reader, strings.TrimSuffix(strings.TrimPrefix(line, tunnel.DialPrefix), "\n"))
			}()
		}
	}()
	return s, p, &dials
}

func testProxyConn(t *testing.T, s *Server, p *Phone) net.Conn {
	t.Helper()
	client, server := net.Pipe()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() { _ = client.Close() })
	go s.handleProxyClient(p, server)
	return client
}

func TestVPSAuthenticatesHTTPAndUpdatesCredentialsWithoutRepairing(t *testing.T) {
	s, p, dials := testManagedPhone(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("proxy credentials leaked to destination")
		}
		_, _ = io.WriteString(w, "through-phone")
	}))
	defer origin.Close()
	request := func(pass string, expected int) {
		t.Helper()
		conn := testProxyConn(t, s, p)
		defer conn.Close()
		auth := base64.StdEncoding.EncodeToString([]byte("demo:" + pass))
		_, err := fmt.Fprintf(conn, "GET %s/ HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\nConnection: close\r\n\r\n",
			origin.URL, strings.TrimPrefix(origin.URL, "http://"), auth)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != expected {
			t.Fatalf("status=%d err=%v", resp.StatusCode, err)
		}
		if expected == 200 && string(body) != "through-phone" {
			t.Fatal("relay payload mismatch")
		}
	}
	request("wrong", 407)
	if dials.Load() != 0 {
		t.Fatal("authentication must happen before opening a phone destination")
	}
	request("old-test-password", 200)
	originalSession := p.getSession()
	body := strings.NewReader(`{"proxy_pass":"new-test-password"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/phone/phone1", body)
	rec := httptest.NewRecorder()
	s.adminHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status=%d", rec.Code)
	}
	if p.getSession() != originalSession || p.config().Token != "test-token" {
		t.Fatal("editing proxy must preserve pairing and session")
	}
	request("old-test-password", 407)
	request("new-test-password", 200)
	if dials.Load() != 2 {
		t.Fatal("unexpected number of destination streams")
	}
}

func TestVPSConnectAndSOCKS5UsePhoneTCPRelay(t *testing.T) {
	s, p, dials := testManagedPhone(t)
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	checkPayload := func(c net.Conn, reader io.Reader) {
		t.Helper()
		if _, err := c.Write([]byte("payload")); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, 7)
		if _, err := io.ReadFull(reader, data); err != nil || string(data) != "payload" {
			t.Fatalf("relay failed: %v", err)
		}
	}
	t.Run("HTTP CONNECT", func(t *testing.T) {
		c := testProxyConn(t, s, p)
		defer c.Close()
		auth := base64.StdEncoding.EncodeToString([]byte("demo:old-test-password"))
		_, _ = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\n\r\n", echo.Addr(), echo.Addr(), auth)
		reader := bufio.NewReader(c)
		resp, err := http.ReadResponse(reader, nil)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("CONNECT failed: %v", err)
		}
		checkPayload(c, reader)
	})
	t.Run("SOCKS5", func(t *testing.T) {
		c := testProxyConn(t, s, p)
		defer c.Close()
		_, _ = c.Write([]byte{5, 1, 2})
		reply := make([]byte, 2)
		if _, err := io.ReadFull(c, reply); err != nil || reply[1] != 2 {
			t.Fatal("expected password authentication")
		}
		auth := append([]byte{1, 4}, []byte("demo")...)
		auth = append(auth, byte(len("old-test-password")))
		auth = append(auth, []byte("old-test-password")...)
		_, _ = c.Write(auth)
		if _, err := io.ReadFull(c, reply); err != nil || reply[1] != 0 {
			t.Fatal("SOCKS authentication failed")
		}
		port := echo.Addr().(*net.TCPAddr).Port
		_, _ = c.Write([]byte{5, 1, 0, 1, 127, 0, 0, 1, byte(port >> 8), byte(port)})
		connectReply := make([]byte, 10)
		if _, err := io.ReadFull(c, connectReply); err != nil || connectReply[1] != 0 {
			t.Fatal("SOCKS destination failed")
		}
		checkPayload(c, c)
	})
	if dials.Load() != 2 {
		t.Fatal("expected exactly two phone TCP destinations")
	}
}

func TestProxyEditRollbackAndPortReplacement(t *testing.T) {
	s, p, _ := testManagedPhone(t)
	old, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.ln = old
	p.cfg.ProxyListen = old.Addr().String()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	_ = free.Close()
	initial := p.config()
	goodPath := s.cfgPath
	s.cfgPath = filepath.Join(t.TempDir(), "missing", "config.json")
	password := "new-test-password"
	update := updatePhoneReq{ProxyPass: &password, ProxyPort: &port}
	if s.updatePhone("phone1", update) == nil {
		t.Fatal("expected persistence failure")
	}
	if p.config() != initial || p.ln != old {
		t.Fatal("failed save changed active configuration")
	}
	s.cfgPath = goodPath
	if err := s.updatePhone("phone1", update); err != nil {
		t.Fatal(err)
	}
	if p.ln == old || p.config().ProxyPass != password {
		t.Fatal("new listener/config not applied")
	}
	if _, err := old.Accept(); err == nil {
		t.Fatal("old listener remains open")
	}
}

func TestLegacyTunnelCannotBypassVPSAuthentication(t *testing.T) {
	s := &Server{phones: map[string]*Phone{"phone1": {cfg: PhoneConfig{Name: "phone1", Token: "test-token"}}}}
	client, server := net.Pipe()
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	go s.handleTunnel(server)
	_ = json.NewEncoder(client).Encode(handshakeReq{Name: "phone1", Token: "test-token"})
	var reply handshakeResp
	if err := json.NewDecoder(client).Decode(&reply); err != nil {
		t.Fatal(err)
	}
	if reply.OK || !strings.Contains(reply.Error, "atualize") {
		t.Fatal("legacy tunnel was not rejected")
	}
}

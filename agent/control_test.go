package main

import (
	"bufio"
	"net"
	"testing"
	"time"
)

func TestControlJavaAuthenticatesBeforeSendingRotation(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("FOURGTWOPROXY_CTL", ln.Addr().String())
	t.Setenv("FOURGTWOPROXY_CTL_TOKEN", "test-only-control-token")
	got := make(chan [2]string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(time.Second))
		r := bufio.NewReader(c)
		token, _ := r.ReadString('\n')
		cmd, _ := r.ReadString('\n')
		got <- [2]string{token, cmd}
		_, _ = c.Write([]byte("rotação iniciada via Shizuku\n"))
	}()
	if result := controlJava("rotate"); result != "rotação iniciada via Shizuku" {
		t.Fatalf("unexpected response: %q", result)
	}
	select {
	case lines := <-got:
		if lines != [2]string{"test-only-control-token\n", "rotate\n"} {
			t.Fatal("control authentication framing mismatch")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no control request received")
	}
	t.Setenv("FOURGTWOPROXY_CTL_TOKEN", "")
	if result := controlJava("rotate"); result != "erro: controle indisponível (sem AgentService)" {
		t.Fatal("missing token must fail before connecting")
	}
}

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestRotationAPI(t *testing.T) {
	for _, tc := range []struct {
		name, path, method, reply, code string
		want                            int
		authorized, online              bool
	}{
		{"accepted", "phone1/rotate", "POST", "rotação iniciada via Shizuku", "", 202, true, true},
		{"legacy", "phone1/airplane", "POST", "rotação iniciada", "", 200, true, true},
		{"rejected", "phone1/rotate", "POST", "erro: falta autorizar Shizuku", "rotation_rejected", 409, true, true},
		{"busy", "phone1/rotate", "POST", "erro: rotação já em andamento", "rotation_rejected", 409, true, true},
		{"disconnect", "phone1/rotate", "POST", "", "delivery_unknown", 502, true, true},
		{"unexpected", "phone1/rotate", "POST", "unknown", "delivery_unknown", 502, true, true},
		{"offline", "phone1/rotate", "POST", "", "device_offline", 503, true, false},
		{"missing", "missing/rotate", "POST", "", "device_not_found", 404, true, false},
		{"method", "phone1/rotate", "GET", "", "method_not_allowed", 405, true, false},
		{"auth", "phone1/rotate", "POST", "", "", 401, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Phone{cfg: PhoneConfig{Name: "phone1"}}
			s := &Server{cfg: Config{AdminUser: "test-admin", AdminPass: "test-only"}, phones: map[string]*Phone{"phone1": p}}
			commands := make(chan string, 1)
			if tc.online {
				a, b := net.Pipe()
				cfg := yamux.DefaultConfig()
				cfg.LogOutput = io.Discard
				server, err := yamux.Server(a, cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer server.Close()
				client, err := yamux.Client(b, cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				p.session = server
				go func() {
					st, err := client.AcceptStream()
					if err != nil {
						return
					}
					defer st.Close()
					_ = st.SetDeadline(time.Now().Add(2 * time.Second))
					line, _ := bufio.NewReader(st).ReadString('\n')
					commands <- line
					if tc.reply != "" {
						_, _ = io.WriteString(st, tc.reply+"\n")
					}
				}()
			}
			req := httptest.NewRequest(tc.method, "/api/phone/"+tc.path, nil)
			if tc.authorized {
				req.SetBasicAuth("test-admin", "test-only")
			}
			rec := httptest.NewRecorder()
			s.adminHandler().ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
			if tc.want == 401 {
				return
			}
			var body struct {
				OK     bool   `json:"ok"`
				Status string `json:"status"`
				Code   string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != tc.code {
				t.Fatalf("code=%s", body.Code)
			}
			if body.OK != (tc.want < 300) {
				t.Fatal("incorrect success flag")
			}
			if body.OK && body.Status != "accepted" {
				t.Fatal("must acknowledge acceptance, not completion")
			}
			if tc.online {
				select {
				case cmd := <-commands:
					if cmd != "\x00CTRL rotate\n" {
						t.Fatal("wrong tunnel command")
					}
				case <-time.After(2 * time.Second):
					t.Fatal("no tunnel command")
				}
			}
		})
	}
}

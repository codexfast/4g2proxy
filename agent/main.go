package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"4g2proxy/internal/proxy"

	"github.com/hashicorp/yamux"
)

type config struct {
	Server      string
	Token       string
	Name        string
	TLS         bool
	Insecure    bool
	CA          string
	Fingerprint string
	Listen      string
	User        string
	Pass        string
	RotateEvery time.Duration
	RotateCmd   string
	DNS         string
}

type handshakeReq struct {
	Token string `json:"token"`
	Name  string `json:"name"`
}

type handshakeResp struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func main() {
	var cfg config
	var rotateEveryMin int
	flag.StringVar(&cfg.Server, "server", "", "endereço host:porta do servidor de túnel")
	flag.StringVar(&cfg.Token, "token", "", "token do celular")
	flag.StringVar(&cfg.Name, "name", "", "nome do celular (definido no servidor)")
	flag.BoolVar(&cfg.TLS, "tls", false, "usar TLS no túnel")
	flag.BoolVar(&cfg.Insecure, "insecure", false, "não validar certificado TLS do servidor")
	flag.StringVar(&cfg.CA, "ca", "", "caminho do certificado do servidor para validar TLS")
	flag.StringVar(&cfg.Fingerprint, "fp", "", "fingerprint SHA-256 do certificado do servidor (pin)")
	flag.StringVar(&cfg.Listen, "listen", "127.0.0.1:1080", "endereço local do proxy SOCKS5/HTTP")
	flag.StringVar(&cfg.User, "user", "", "usuário do proxy (opcional)")
	flag.StringVar(&cfg.Pass, "pass", "", "senha do proxy (opcional)")
	flag.IntVar(&rotateEveryMin, "rotate-every", 0, "trocar IP a cada N minutos (0 desliga)")
	flag.StringVar(&cfg.RotateCmd, "rotate-cmd", "", "comando shell para trocar o IP (ex.: su -c 'svc data disable && sleep 2 && svc data enable')")
	flag.StringVar(&cfg.DNS, "dns", "", "servidores DNS host:porta separados por vírgula (padrão: do sistema; no Android sem /etc/resolv.conf usa 1.1.1.1:53,8.8.8.8:53)")
	flag.Parse()

	if cfg.Server == "" || cfg.Token == "" || cfg.Name == "" {
		fmt.Fprintln(os.Stderr, "uso: 4g2proxy-agent --server host:porta --name phone1 --token TOKEN [--tls --insecure]")
		os.Exit(2)
	}
	cfg.RotateEvery = time.Duration(rotateEveryMin) * time.Minute
	configureDNS(cfg.DNS)

	// Proxy local (SOCKS5 + HTTP na mesma porta).
	ps := proxy.New(cfg.Listen, cfg.User, cfg.Pass)
	go func() {
		if err := ps.ListenAndServe(); err != nil {
			log.Fatalf("[proxy] %v", err)
		}
	}()
	localProxy := dialAddr(cfg.Listen)
	// pequena espera para o listener subir
	time.Sleep(200 * time.Millisecond)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.RotateEvery > 0 && cfg.RotateCmd != "" {
		go rotateLoop(ctx, cfg.RotateEvery, cfg.RotateCmd)
	}

	backoff := time.Second
	for {
		start := time.Now()
		err := runTunnel(ctx, &cfg, localProxy)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		log.Printf("[tunnel] %v; reconectando em %s", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 15*time.Second {
			backoff = 15 * time.Second
		}
	}
}

// configureDNS permite usar DNS público no Android, onde binários Go sem cgo
// não têm /etc/resolv.conf para resolver nomes.
func configureDNS(flagValue string) {
	var servers []string
	for _, s := range strings.Split(flagValue, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			if !strings.Contains(s, ":") {
				s += ":53"
			}
			servers = append(servers, s)
		}
	}
	if len(servers) == 0 && runtime.GOOS != "windows" {
		data, err := os.ReadFile("/etc/resolv.conf")
		if err != nil || !strings.Contains(string(data), "nameserver") {
			servers = []string{"1.1.1.1:53", "8.8.8.8:53"}
		}
	}
	if len(servers) == 0 {
		return
	}
	var mu sync.Mutex
	next := 0
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			mu.Lock()
			srv := servers[next%len(servers)]
			next++
			mu.Unlock()
			if network != "tcp" {
				network = "udp"
			}
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, network, srv)
		},
	}
	log.Printf("[dns] resolvedores: %s", strings.Join(servers, ","))
}

func dialAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func rotateLoop(ctx context.Context, every time.Duration, cmd string) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
			out, err := exec.CommandContext(cctx, "sh", "-c", cmd).CombinedOutput()
			cancel()
			log.Printf("[rotate] comando executado (err=%v): %s", err, strings.TrimSpace(string(out)))
		}
	}
}

func runTunnel(ctx context.Context, cfg *config, localProxy string) error {
	d := net.Dialer{Timeout: 10 * time.Second}
	raw, err := d.DialContext(ctx, "tcp", cfg.Server)
	if err != nil {
		return err
	}
	var conn net.Conn = raw
	if cfg.TLS {
		host, _, _ := net.SplitHostPort(cfg.Server)
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
		if cfg.Fingerprint != "" {
			want := strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(cfg.Fingerprint))
			tlsCfg.InsecureSkipVerify = true // validação feita abaixo pelo pin
			tlsCfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("servidor sem certificado")
				}
				sum := sha256.Sum256(rawCerts[0])
				if hex.EncodeToString(sum[:]) != want {
					return fmt.Errorf("fingerprint TLS não confere")
				}
				return nil
			}
		} else if cfg.Insecure {
			tlsCfg.InsecureSkipVerify = true
		} else if cfg.CA != "" {
			pemData, err := os.ReadFile(cfg.CA)
			if err != nil {
				_ = raw.Close()
				return fmt.Errorf("ler CA: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pemData) {
				_ = raw.Close()
				return errors.New("CA inválida")
			}
			tlsCfg.RootCAs = pool
		}
		tc := tls.Client(raw, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return fmt.Errorf("tls: %w", err)
		}
		conn = tc
	}
	defer conn.Close()

	br := bufio.NewReader(conn)
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := json.NewEncoder(conn).Encode(handshakeReq{Token: cfg.Token, Name: cfg.Name}); err != nil {
		return err
	}
	line, err := br.ReadBytes('\n')
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Time{})
	var resp handshakeResp
	if err := json.Unmarshal(line, &resp); err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("servidor recusou: %s", resp.Error)
	}

	yc := yamux.DefaultConfig()
	yc.EnableKeepAlive = true
	yc.KeepAliveInterval = 20 * time.Second
	yc.ConnectionWriteTimeout = 10 * time.Second
	yc.LogOutput = io.Discard

	sess, err := yamux.Client(&bufferedConn{Conn: conn, r: br}, yc)
	if err != nil {
		return err
	}
	defer sess.Close()
	log.Printf("[tunnel] conectado em %s como %s", cfg.Server, cfg.Name)

	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			return err
		}
		go func(st *yamux.Stream) {
			defer st.Close()
			br := bufio.NewReader(st)
			first, err := br.Peek(1)
			if err != nil {
				return
			}
			// Stream de controle começa com NUL; SOCKS5 começa com 0x05 e HTTP com letra.
			if first[0] == 0x00 {
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				cmd := strings.TrimSpace(strings.TrimPrefix(line, "\x00CTRL "))
				resp := handleControl(cmd)
				_, _ = io.WriteString(st, resp+"\n")
				return
			}
			up, err := net.DialTimeout("tcp", localProxy, 5*time.Second)
			if err != nil {
				return
			}
			defer up.Close()
			relayBuffered(st, br, up)
		}(stream)
	}
}

var (
	egressMu sync.Mutex
	egressIP string
	egressAt time.Time
)

func fetchEgressIP() string {
	egressMu.Lock()
	if egressIP != "" && time.Since(egressAt) < 20*time.Second {
		ip := egressIP
		egressMu.Unlock()
		return ip
	}
	egressMu.Unlock()
	// HTTP simples: no Android sem cgo o pool de CAs do sistema não é lido,
	// então HTTPS para serviços externos falharia na validação do certificado.
	client := &http.Client{Timeout: 5 * time.Second}
	var lastErr string
	for _, u := range []string{"http://api.ipify.org", "http://ipv4.icanhazip.com", "http://ifconfig.me/ip"} {
		resp, err := client.Get(u)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		if err != nil {
			lastErr = err.Error()
			continue
		}
		ip := strings.TrimSpace(string(b))
		if net.ParseIP(ip) == nil {
			lastErr = "resposta inválida: " + ip
			continue
		}
		egressMu.Lock()
		egressIP = ip
		egressAt = time.Now()
		egressMu.Unlock()
		return ip
	}
	if lastErr == "" {
		lastErr = "sem resposta"
	}
	return "erro: " + lastErr
}

func handleControl(cmd string) string {
	switch cmd {
	case "rotate":
		return controlJava("rotate")
	case "egress_ip":
		return fetchEgressIP()
	default:
		return "erro: comando desconhecido"
	}
}

// controlJava fala com o servidor de controle local do AgentService (Java),
// que executa o modo avião usando APIs Android (sem os/exec no binário Go,
// que esbarra no seccomp de Androids antigos).
func controlJava(cmd string) string {
	addr := os.Getenv("FOURGTWOPROXY_CTL")
	if addr == "" {
		return "erro: controle indisponível (sem AgentService)"
	}
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return "erro: " + err.Error()
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, cmd+"\n"); err != nil {
		return "erro: " + err.Error()
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "erro: " + err.Error()
	}
	return strings.TrimSpace(line)
}

func relayBuffered(stream net.Conn, streamReader io.Reader, up net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(up, streamReader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(stream, up)
		done <- struct{}{}
	}()
	<-done
	_ = stream.Close()
	_ = up.Close()
	<-done
}

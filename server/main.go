package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"4g2proxy/internal/proxy"
	"4g2proxy/internal/tunnel"
	"github.com/hashicorp/yamux"
	qrcode "github.com/skip2/go-qrcode"
)

// ---------- configuração ----------

type Config struct {
	TunnelListen string        `json:"tunnel_listen"`
	PublicAddr   string        `json:"public_addr"` // host:porta que o celular usa para conectar (vai no QR)
	AdminListen  string        `json:"admin_listen"`
	AdminUser    string        `json:"admin_user"` // login do painel/admin (opcional; vazio = sem auth)
	AdminPass    string        `json:"admin_pass"`
	TLS          TLSConfig     `json:"tls"`
	Phones       []PhoneConfig `json:"phones"`
}

type TLSConfig struct {
	Enabled bool   `json:"enabled"`
	Cert    string `json:"cert"`
	Key     string `json:"key"`
}

type PhoneConfig struct {
	Name        string `json:"name"`
	Token       string `json:"token"`
	ProxyListen string `json:"proxy_listen"`
	ProxyUser   string `json:"proxy_user,omitempty"`
	ProxyPass   string `json:"proxy_pass,omitempty"`
}

// ---------- handshake do túnel ----------

type handshakeReq struct {
	Token   string `json:"token"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

type handshakeResp struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Version int    `json:"version"`
}

// ---------- estado em memória ----------

type Phone struct {
	cfg   PhoneConfig
	cfgMu sync.RWMutex

	mu        sync.Mutex
	session   *yamux.Session
	online    bool
	connAt    time.Time
	upBytes   atomic.Int64 // cliente -> celular
	downBytes atomic.Int64 // celular -> cliente
	ln        net.Listener

	egressMu   sync.Mutex
	egressIP   string
	egressAt   time.Time
	egressBusy bool
}

func (p *Phone) config() PhoneConfig {
	p.cfgMu.RLock()
	defer p.cfgMu.RUnlock()
	return p.cfg
}

func (p *Phone) close() {
	p.mu.Lock()
	ln := p.ln
	p.ln = nil
	p.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	p.setSession(nil)
}

func (p *Phone) resetEgress() {
	p.egressMu.Lock()
	p.egressIP = ""
	p.egressAt = time.Time{}
	p.egressMu.Unlock()
}

func (p *Phone) currentEgress() string {
	p.egressMu.Lock()
	ip, at, busy := p.egressIP, p.egressAt, p.egressBusy
	stale := ip == "" || time.Since(at) > 25*time.Second
	if stale && !busy && p.getSession() != nil {
		p.egressBusy = true
		go func() {
			resp, err := p.SendControl("egress_ip")
			p.egressMu.Lock()
			p.egressBusy = false
			if err == nil && resp != "" && !strings.HasPrefix(resp, "erro") {
				p.egressIP = resp
			}
			p.egressAt = time.Now()
			p.egressMu.Unlock()
		}()
	}
	p.egressMu.Unlock()
	return ip
}

func (p *Phone) getSession() *yamux.Session {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session
}

// SendControl abre um stream no túnel e envia um comando de controle ao celular.
func (p *Phone) SendControl(cmd string) (string, error) {
	sess := p.getSession()
	if sess == nil {
		return "", errors.New("celular offline")
	}
	st, err := sess.OpenStream()
	if err != nil {
		return "", err
	}
	defer st.Close()
	_ = st.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := fmt.Fprintf(st, "\x00CTRL %s\n", cmd); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(st).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (p *Phone) setSession(s *yamux.Session) {
	p.mu.Lock()
	old := p.session
	p.session = s
	if s != nil {
		p.online = true
		p.connAt = time.Now()
	} else {
		p.online = false
	}
	p.mu.Unlock()
	p.resetEgress()
	if old != nil && old != s {
		_ = old.Close()
	}
}

type Server struct {
	mu      sync.RWMutex
	cfg     Config
	cfgPath string
	tlsFP   string
	phones  map[string]*Phone
	logBuf  *logBuffer
}

func (s *Server) getPhone(name string) *Phone {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.phones[name]
}

func (s *Server) findPhone(token string) *Phone {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.phones {
		if p.config().Token == token {
			return p
		}
	}
	return nil
}

func (s *Server) startPhoneListener(p *Phone) error {
	cfg := p.config()
	ln, err := net.Listen("tcp", cfg.ProxyListen)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.ln = ln
	p.mu.Unlock()
	s.servePhoneListener(p, ln)
	return nil
}

func (s *Server) servePhoneListener(p *Phone, ln net.Listener) {
	cfg := p.config()
	log.Printf("[proxy] %s -> %s", cfg.Name, cfg.ProxyListen)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handleProxyClient(p, c)
		}
	}()
}

const randomChars = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func randomString(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("x", n)
	}
	for i := range buf {
		buf[i] = randomChars[int(buf[i])%len(randomChars)]
	}
	return string(buf)
}

func validName(name string) bool {
	if len(name) < 2 || len(name) > 32 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) phonesSliceLocked() []PhoneConfig {
	out := make([]PhoneConfig, 0, len(s.phones))
	for _, p := range s.phones {
		out = append(out, p.config())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Server) saveConfigLocked() error {
	return s.savePhonesLocked(s.phonesSliceLocked())
}

func (s *Server) savePhonesLocked(phones []PhoneConfig) error {
	cfg := s.cfg
	cfg.Phones = phones
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.cfgPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.cfgPath); err != nil {
		return err
	}
	s.cfg.Phones = phones
	return nil
}

type addPhoneReq struct {
	Name      string `json:"name"`
	ProxyUser string `json:"proxy_user"`
	ProxyPass string `json:"proxy_pass"`
	ProxyPort int    `json:"proxy_port"`
}

func (s *Server) portInUseLocked(port int) bool {
	for _, p := range s.phones {
		_, pp, err := net.SplitHostPort(p.config().ProxyListen)
		if err == nil && pp == fmt.Sprintf("%d", port) {
			return true
		}
	}
	return false
}

func (s *Server) addPhone(req addPhoneReq) (PhoneConfig, error) {
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !validName(name) {
		return PhoneConfig{}, errors.New("nome inválido (use letras minúsculas, números, - ou _, 2 a 32 caracteres)")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.phones[name]; exists {
		return PhoneConfig{}, errors.New("já existe um dispositivo com esse nome")
	}
	port := req.ProxyPort
	if port == 0 {
		for p := 10801; p <= 10900; p++ {
			if !s.portInUseLocked(p) {
				port = p
				break
			}
		}
	}
	if port < 1024 || port > 65535 {
		return PhoneConfig{}, errors.New("porta inválida (use 1024-65535)")
	}
	if s.portInUseLocked(port) {
		return PhoneConfig{}, fmt.Errorf("porta %d já está em uso por outro dispositivo", port)
	}
	user := strings.TrimSpace(req.ProxyUser)
	if user == "" {
		user = "usuario"
	}
	pass := strings.TrimSpace(req.ProxyPass)
	if pass == "" {
		pass = randomString(16)
	}
	if err := validateProxyAuth(user, pass); err != nil {
		return PhoneConfig{}, err
	}
	pc := PhoneConfig{
		Name:        name,
		Token:       "4g2-" + randomString(28),
		ProxyListen: fmt.Sprintf("0.0.0.0:%d", port),
		ProxyUser:   user,
		ProxyPass:   pass,
	}
	p := &Phone{cfg: pc}
	if err := s.startPhoneListener(p); err != nil {
		return PhoneConfig{}, fmt.Errorf("não foi possível abrir a porta %d: %w", port, err)
	}
	s.phones[name] = p
	if err := s.saveConfigLocked(); err != nil {
		delete(s.phones, name)
		p.close()
		return PhoneConfig{}, fmt.Errorf("não foi possível salvar config.json: %w", err)
	}
	log.Printf("[phones] %s adicionado em %s", name, pc.ProxyListen)
	return pc, nil
}

func validateProxyAuth(user, pass string) error {
	if (user == "") != (pass == "") || len(user) > 255 || len(pass) > 255 || strings.Contains(user, ":") {
		return errors.New("informe usuário e senha juntos (até 255 bytes); usuário não pode conter ':'")
	}
	return nil
}

type updatePhoneReq struct {
	ProxyUser *string `json:"proxy_user"`
	ProxyPass *string `json:"proxy_pass"`
	ProxyPort *int    `json:"proxy_port"`
}

// Persist first; failed saves must not change credentials or the active port.
func (s *Server) updatePhone(name string, req updatePhoneReq) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.phones[name]
	if p == nil {
		return errors.New("dispositivo não encontrado")
	}
	if req.ProxyUser == nil && req.ProxyPass == nil && req.ProxyPort == nil {
		return errors.New("nenhuma alteração informada")
	}
	cfg := p.config()
	if req.ProxyUser != nil {
		cfg.ProxyUser = strings.TrimSpace(*req.ProxyUser)
	}
	if req.ProxyPass != nil {
		cfg.ProxyPass = *req.ProxyPass
	}
	if err := validateProxyAuth(cfg.ProxyUser, cfg.ProxyPass); err != nil {
		return err
	}
	var replacement net.Listener
	if req.ProxyPort != nil {
		port := *req.ProxyPort
		if port < 1024 || port > 65535 {
			return errors.New("porta inválida (1024–65535)")
		}
		host, oldPort, err := net.SplitHostPort(cfg.ProxyListen)
		if err != nil {
			return errors.New("porta atual inválida")
		}
		if oldPort != fmt.Sprint(port) {
			if s.portInUseLocked(port) {
				return errors.New("porta já usada por outro dispositivo")
			}
			cfg.ProxyListen = net.JoinHostPort(host, fmt.Sprint(port))
			replacement, err = net.Listen("tcp", cfg.ProxyListen)
			if err != nil {
				return errors.New("não foi possível abrir a nova porta")
			}
		}
	}
	phones := s.phonesSliceLocked()
	for i := range phones {
		if phones[i].Name == name {
			phones[i] = cfg
		}
	}
	if err := s.savePhonesLocked(phones); err != nil {
		if replacement != nil {
			_ = replacement.Close()
		}
		return errors.New("não foi possível salvar config.json; alterações não aplicadas")
	}
	p.cfgMu.Lock()
	p.cfg = cfg
	p.cfgMu.Unlock()
	if replacement != nil {
		p.mu.Lock()
		old := p.ln
		p.ln = replacement
		p.mu.Unlock()
		s.servePhoneListener(p, replacement)
		if old != nil {
			_ = old.Close()
		}
	}
	return nil
}

func (s *Server) removePhone(name string) bool {
	s.mu.Lock()
	p, ok := s.phones[name]
	if !ok {
		s.mu.Unlock()
		return false
	}
	delete(s.phones, name)
	err := s.saveConfigLocked()
	s.mu.Unlock()
	if p != nil {
		p.close()
	}
	if err != nil {
		log.Printf("[phones] erro ao salvar config após remover %s: %v", name, err)
	}
	log.Printf("[phones] %s removido", name)
	return true
}

func (s *Server) handleTunnel(raw net.Conn) {
	defer raw.Close()

	br := bufio.NewReader(raw)
	_ = raw.SetReadDeadline(time.Now().Add(15 * time.Second))
	line, err := br.ReadBytes('\n')
	if err != nil {
		return
	}
	_ = raw.SetReadDeadline(time.Time{})

	var req handshakeReq
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	phone := s.findPhone(req.Token)
	if phone == nil || phone.config().Name != req.Name {
		_ = json.NewEncoder(raw).Encode(handshakeResp{OK: false, Error: "token/name inválido"})
		return
	}
	if req.Version != tunnel.Version {
		_ = json.NewEncoder(raw).Encode(handshakeResp{OK: false, Error: "atualize o APK/agente para a versão 1.3 ou superior"})
		return
	}
	if err := json.NewEncoder(raw).Encode(handshakeResp{OK: true, Version: tunnel.Version}); err != nil {
		return
	}

	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.LogOutput = io.Discard

	sess, err := yamux.Server(&bufferedTunnelConn{Conn: raw, reader: br}, cfg)
	if err != nil {
		log.Printf("[tunnel] %s: yamux: %v", req.Name, err)
		return
	}
	phone.setSession(sess)
	log.Printf("[tunnel] %s conectado (%s)", req.Name, raw.RemoteAddr())

	<-sess.CloseChan()

	phone.mu.Lock()
	if phone.session == sess {
		phone.session = nil
		phone.online = false
	}
	phone.mu.Unlock()
	log.Printf("[tunnel] %s desconectado", req.Name)
}

type bufferedTunnelConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedTunnelConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

func (s *Server) handleProxyClient(phone *Phone, client net.Conn) {
	defer client.Close()
	sess := phone.getSession()
	if sess == nil {
		return
	}
	cfg := phone.config()
	ps := proxy.New("", cfg.ProxyUser, cfg.ProxyPass)
	ps.Dial = func(network, address string) (net.Conn, error) {
		if network != "tcp" {
			return nil, errors.New("somente TCP")
		}
		conn, err := tunnel.Open(sess, address)
		if err != nil {
			return nil, err
		}
		return &countedConn{Conn: conn, up: &phone.upBytes, down: &phone.downBytes}, nil
	}
	ps.ServeConn(client)
}

type countedConn struct {
	net.Conn
	up, down *atomic.Int64
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.up.Add(int64(n))
	return n, err
}
func (c *countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.down.Add(int64(n))
	return n, err
}

// ---------- admin ----------

type phoneStatus struct {
	Name        string `json:"name"`
	Online      bool   `json:"online"`
	ProxyListen string `json:"proxy_listen"`
	ProxyAddr   string `json:"proxy_addr,omitempty"`
	ProxyUser   string `json:"proxy_user,omitempty"`
	ProxyPass   string `json:"proxy_pass,omitempty"`
	HasAuth     bool   `json:"has_auth"`
	EgressIP    string `json:"egress_ip,omitempty"`
	ConnectedAt string `json:"connected_at,omitempty"`
	UpBytes     int64  `json:"up_bytes"`
	DownBytes   int64  `json:"down_bytes"`
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AdminUser == "" && s.cfg.AdminPass == "" {
			next(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(u), []byte(s.cfg.AdminUser)) != 1 ||
			subtle.ConstantTimeCompare([]byte(p), []byte(s.cfg.AdminPass)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="4g2proxy"`)
			http.Error(w, "autenticação necessária", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) proxyAddr(listen string) string {
	host, _, err := net.SplitHostPort(s.cfg.PublicAddr)
	if err != nil || host == "" {
		host = "IP_DA_VPS"
	}
	_, pport, err := net.SplitHostPort(listen)
	if err != nil {
		return ""
	}
	return net.JoinHostPort(host, pport)
}

func (s *Server) phoneStatuses() []phoneStatus {
	s.mu.RLock()
	list := make([]*Phone, 0, len(s.phones))
	for _, p := range s.phones {
		list = append(list, p)
	}
	s.mu.RUnlock()
	sort.Slice(list, func(i, j int) bool { return list[i].config().Name < list[j].config().Name })

	out := make([]phoneStatus, 0, len(list))
	for _, p := range list {
		cfg := p.config()
		p.mu.Lock()
		online := p.online
		connAt := p.connAt
		p.mu.Unlock()
		st := phoneStatus{
			Name:        cfg.Name,
			Online:      online,
			ProxyListen: cfg.ProxyListen,
			ProxyAddr:   s.proxyAddr(cfg.ProxyListen),
			ProxyUser:   cfg.ProxyUser,
			ProxyPass:   cfg.ProxyPass,
			HasAuth:     cfg.ProxyUser != "" || cfg.ProxyPass != "",
			UpBytes:     p.upBytes.Load(),
			DownBytes:   p.downBytes.Load(),
		}
		if online {
			st.ConnectedAt = connAt.Format(time.RFC3339)
			st.EgressIP = p.currentEgress()
		}
		out = append(out, st)
	}
	return out
}

func (s *Server) adminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/assets/", s.auth(http.FileServer(http.FS(panelAssets)).ServeHTTP))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", s.auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(panelHTML))
	}))
	mux.HandleFunc("/api/status", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"public_addr": s.cfg.PublicAddr,
			"tls":         s.cfg.TLS.Enabled,
			"phones":      s.phoneStatuses(),
		})
	}))
	mux.HandleFunc("/api/logs", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		lines := []string{}
		if s.logBuf != nil {
			lines = s.logBuf.Lines()
		}
		_ = json.NewEncoder(w).Encode(lines)
	}))
	mux.HandleFunc("/status", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(s.phoneStatuses())
	}))
	// POST /api/phones -> adiciona dispositivo (salva config.json e abre a porta)
	mux.HandleFunc("/api/phones", s.auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
		var req addPhoneReq
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "JSON inválido", http.StatusBadRequest)
			return
		}
		pc, err := s.addPhone(req)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"phone": map[string]any{
				"name":       pc.Name,
				"proxy_addr": s.proxyAddr(pc.ProxyListen),
				"proxy_user": pc.ProxyUser,
				"proxy_pass": pc.ProxyPass,
				"qr":         "/qr/" + pc.Name + ".png",
			},
		})
	}))
	// DELETE /api/phone/<nome> -> remove dispositivo
	// POST   /api/phone/<nome>/rotate -> inicia ciclo de modo avião (5s)
	// POST   /api/phone/<nome>/airplane -> alias legado
	mux.HandleFunc("/api/phone/", s.auth(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/phone/")
		parts := strings.Split(rest, "/")
		name := parts[0]
		if len(parts) == 1 && r.Method == http.MethodPatch {
			var req updatePhoneReq
			dec := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				http.Error(w, "JSON inválido", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := s.updatePhone(name, req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			return
		}
		if len(parts) == 1 && r.Method == http.MethodDelete {
			if !s.removePhone(name) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			return
		}
		if len(parts) != 2 || (parts[1] != "airplane" && parts[1] != "rotate") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "method_not_allowed", "error": "use POST"})
			return
		}
		phone := s.getPhone(name)
		if phone == nil {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "device_not_found", "error": "dispositivo não encontrado"})
			return
		}
		if phone.getSession() == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "device_offline", "error": "celular offline"})
			return
		}
		resp, err := phone.SendControl("rotate")
		if err != nil {
			log.Printf("[control] %s rotate: %v", name, err)
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "delivery_unknown",
				"error": "não foi possível confirmar a rotação; confira o celular antes de repetir"})
			return
		}
		if strings.HasPrefix(resp, "erro:") {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "rotation_rejected",
				"error": strings.TrimSpace(strings.TrimPrefix(resp, "erro:"))})
			return
		}
		if !strings.HasPrefix(resp, "rotação iniciada") {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "code": "delivery_unknown",
				"error": "resposta inesperada; confira o celular antes de repetir"})
			return
		}
		log.Printf("[control] %s rotate -> %s", name, resp)
		if parts[1] == "rotate" {
			w.WriteHeader(http.StatusAccepted)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "accepted", "device": name, "result": resp})
	}))
	// GET /qr/<nome>.png -> QR com o token de pareamento (sem senha do proxy).
	mux.HandleFunc("/qr/", s.auth(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/qr/")
		name = strings.TrimSuffix(name, ".png")
		p := s.getPhone(name)
		if p == nil {
			http.NotFound(w, r)
			return
		}
		cfg := p.config()
		serverAddr := s.cfg.PublicAddr
		if serverAddr == "" {
			serverAddr = r.Host
		}
		payload := struct {
			Server  string `json:"server"`
			Name    string `json:"name"`
			Token   string `json:"token"`
			TLS     bool   `json:"tls"`
			FP      string `json:"fp,omitempty"`
			Version int    `json:"version"`
		}{
			Server:  serverAddr,
			Name:    cfg.Name,
			Token:   cfg.Token,
			TLS:     s.cfg.TLS.Enabled,
			FP:      s.tlsFP,
			Version: tunnel.Version,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			http.Error(w, "erro", http.StatusInternalServerError)
			return
		}
		png, err := qrcode.Encode(string(data), qrcode.Medium, 640)
		if err != nil {
			http.Error(w, "erro", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(png)
	}))
	return mux
}

// ---------- TLS ----------

func loadOrCreateTLS(certPath, keyPath string) (tls.Certificate, error) {
	if certPath == "" {
		certPath = "tls-cert.pem"
	}
	if keyPath == "" {
		keyPath = "tls-key.pem"
	}
	if _, err := os.Stat(certPath); err == nil {
		if _, err2 := os.Stat(keyPath); err2 == nil {
			return tls.LoadX509KeyPair(certPath, keyPath)
		}
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "4g2proxy tunnel"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	fp := sha256.Sum256(der)
	log.Printf("[tls] certificado autoassinado criado: %s / %s (sha256=%s)", certPath, keyPath, hex.EncodeToString(fp[:]))
	return tls.X509KeyPair(certPEM, keyPEM)
}

// ---------- main ----------

func main() {
	cfgPath := flag.String("config", "config.json", "caminho do config.json")
	flag.Parse()

	rawCfg, err := os.ReadFile(*cfgPath)
	if err != nil {
		log.Fatalf("ler config: %v", err)
	}
	var cfg Config
	if err := json.Unmarshal(rawCfg, &cfg); err != nil {
		log.Fatalf("interpretar config: %v", err)
	}
	if cfg.TunnelListen == "" {
		cfg.TunnelListen = "0.0.0.0:7443"
	}
	logBuf := newLogBuffer(300)
	log.SetOutput(io.MultiWriter(os.Stderr, logBuf))

	srv := &Server{cfg: cfg, cfgPath: *cfgPath, phones: make(map[string]*Phone), logBuf: logBuf}
	for _, pc := range cfg.Phones {
		if pc.Name == "" || pc.Token == "" || pc.ProxyListen == "" {
			log.Fatalf("phone inválido: %+v", pc)
		}
		if _, dup := srv.phones[pc.Name]; dup {
			log.Fatalf("phone duplicado: %s", pc.Name)
		}
		srv.phones[pc.Name] = &Phone{cfg: pc}
	}

	var tlsCfg *tls.Config
	if cfg.TLS.Enabled {
		cert, err := loadOrCreateTLS(cfg.TLS.Cert, cfg.TLS.Key)
		if err != nil {
			log.Fatalf("tls: %v", err)
		}
		tlsCfg = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		if len(cert.Certificate) > 0 {
			sum := sha256.Sum256(cert.Certificate[0])
			srv.tlsFP = hex.EncodeToString(sum[:])
		}
	}

	// túnel
	tunLn, err := net.Listen("tcp", cfg.TunnelListen)
	if err != nil {
		log.Fatalf("listen túnel %s: %v", cfg.TunnelListen, err)
	}
	log.Printf("[tunnel] ouvindo em %s (tls=%v)", cfg.TunnelListen, cfg.TLS.Enabled)
	go func() {
		for {
			conn, err := tunLn.Accept()
			if err != nil {
				return
			}
			if tlsCfg != nil {
				conn = tls.Server(conn, tlsCfg)
			}
			go srv.handleTunnel(conn)
		}
	}()

	// portas de proxy por celular
	for _, p := range srv.phones {
		if err := srv.startPhoneListener(p); err != nil {
			log.Fatalf("listen proxy %s (%s): %v", p.cfg.ProxyListen, p.cfg.Name, err)
		}
	}
	if len(srv.phones) == 0 {
		log.Printf("[phones] nenhum celular configurado; use o painel para adicionar")
	}

	// admin / painel
	if cfg.AdminListen != "" {
		if cfg.AdminUser == "" && cfg.AdminPass == "" {
			log.Printf("[admin] ATENÇÃO: admin_user/admin_pass vazios; painel/%s e QR sem autenticação", cfg.AdminListen)
		}
		go func() {
			log.Printf("[admin] painel em http://%s/ (auth=%v)", cfg.AdminListen, cfg.AdminUser != "" || cfg.AdminPass != "")
			if err := http.ListenAndServe(cfg.AdminListen, srv.adminHandler()); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("[admin] %v", err)
			}
		}()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	fmt.Println("encerrando")
	_ = tunLn.Close()
}

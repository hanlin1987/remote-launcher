// Command gateway 是跑在 iStoreOS（或其它 Linux 路由器 / 小主机）上的统一管理入口：
// 托管网页、保存所有 Windows 电脑的清单、把 /ping /state /cmd 反向代理到对应 PC。
// PC 服务端协议完全不变，浏览器只与网关同源通信。
package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

const tokenSalt = "remote-launcher-gateway-v1"

type Host struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Addr   string `json:"addr"`
	Remark string `json:"remark,omitempty"`
}

type Config struct {
	Listen   string `json:"listen"`
	Password string `json:"password,omitempty"`
	Hosts    []Host `json:"hosts"`
}

type Server struct {
	mu        sync.RWMutex
	cfg       Config
	cfgPath   string
	token     string
	client    *http.Client // 状态探测：短超时，离线时快速判定
	cmdClient *http.Client // 命令转发：长超时，启动/结束进程本来就慢
}

func defaultConfig() Config {
	return Config{Listen: ":17890", Hosts: []Host{}}
}

func loadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := defaultConfig()
		if err := writeConfig(path, c); err != nil {
			return c, err
		}
		return c, nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("配置文件解析失败: %w", err)
	}
	if c.Listen == "" {
		c.Listen = ":17890"
	}
	if c.Hosts == nil {
		c.Hosts = []Host{}
	}
	return c, nil
}

func writeConfig(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

func main() {
	cfgFlag := flag.String("config", "", "配置文件路径（默认与程序同目录的 gateway.json）")
	flag.Parse()

	path := *cfgFlag
	if path == "" {
		exe, err := os.Executable()
		if err == nil {
			path = filepath.Join(filepath.Dir(exe), "gateway.json")
		} else {
			path = "gateway.json"
		}
	}
	cfg, err := loadConfig(path)
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}

	s := &Server{
		cfg:     cfg,
		cfgPath: path,
		// /ping /state 要快：PC 离线时 2.5 秒就得出结果，别让首页一直转圈。
		client: &http.Client{Timeout: 2500 * time.Millisecond},
		// /cmd 不能共用上面的短超时：PC 端是同步执行「启动进程 / 结束进程树」，
		// 稍慢一点就会超过 2.5 秒。此时请求早已送达、命令会照常完成，
		// 旧版却误报「无法连接该电脑」，害用户重复点击导致重复启停。
		cmdClient: &http.Client{Timeout: 20 * time.Second},
	}
	s.refreshToken()

	sub, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.handleLogout)
	mux.HandleFunc("/api/hosts", s.auth(s.handleHosts))
	mux.HandleFunc("/api/status", s.auth(s.handleStatus))
	mux.HandleFunc("/api/cmd", s.auth(s.handleCmd))
	// 静态资源禁缓存：网页/JS 更新后手机重新打开就能拿到新版本，
	// 否则浏览器会一直用缓存里的旧 app.js。
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	}))

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("远程启动统一网关已启动: http://0.0.0.0%s  (配置: %s, 主机: %d 台, 口令: %v)",
		cfg.Listen, path, len(cfg.Hosts), s.password() != "")
	log.Fatal(srv.ListenAndServe())
}

// ---------------------------------------------------------------------------
// 配置 / 鉴权
// ---------------------------------------------------------------------------

func (s *Server) password() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Password
}

func (s *Server) refreshToken() {
	p := s.password()
	if p == "" {
		s.token = ""
		return
	}
	sum := sha256.Sum256([]byte(p + "|" + tokenSalt))
	s.token = hex.EncodeToString(sum[:])
}

func (s *Server) cookieOK(r *http.Request) bool {
	if s.token == "" {
		return true
	}
	c, err := r.Cookie("rl_token")
	return err == nil && c.Value == s.token
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.password() != "" && !s.cookieOK(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return writeConfig(s.cfgPath, s.cfg)
}

func (s *Server) hosts() []Host {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Host(nil), s.cfg.Hosts...)
}

func (s *Server) findHost(id string) (Host, bool) {
	for _, h := range s.hosts() {
		if h.ID == id {
			return h, true
		}
	}
	return Host{}, false
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad json"})
		return
	}
	if req.Password != s.password() || s.password() == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "口令不正确"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "rl_token",
		Value:    s.token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "rl_token", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// 首屏信息 / 主机清单管理
// ---------------------------------------------------------------------------

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	need := s.password() != ""
	authed := !need || s.cookieOK(r)
	out := []Host{}
	if authed {
		out = s.hosts()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authRequired": need,
		"authed":       authed,
		"hosts":        out,
		"version":      1,
	})
}

type hostsRequest struct {
	Action string   `json:"action"`
	ID     string   `json:"id,omitempty"`
	Host   *Host    `json:"host,omitempty"`
	IDs    []string `json:"ids,omitempty"`
}

func (s *Server) handleHosts(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"hosts": s.hosts()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req hostsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad json"})
		return
	}

	s.mu.Lock()
	switch req.Action {
	case "add":
		if req.Host == nil || strings.TrimSpace(req.Host.Name) == "" {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请填写名称"})
			return
		}
		addr := strings.TrimSpace(req.Host.Addr)
		if !validAddr(addr) {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "地址格式应为 IP:端口，例如 192.168.1.8:17890"})
			return
		}
		h := Host{
			ID:     fmt.Sprintf("pc_%d", time.Now().UnixNano()),
			Name:   strings.TrimSpace(req.Host.Name),
			Addr:   addr,
			Remark: strings.TrimSpace(req.Host.Remark),
		}
		s.cfg.Hosts = append(s.cfg.Hosts, h)

	case "update":
		if req.Host == nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少条目"})
			return
		}
		addr := strings.TrimSpace(req.Host.Addr)
		if !validAddr(addr) {
			s.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "地址格式应为 IP:端口"})
			return
		}
		found := false
		for i := range s.cfg.Hosts {
			if s.cfg.Hosts[i].ID == req.Host.ID {
				s.cfg.Hosts[i].Name = strings.TrimSpace(req.Host.Name)
				s.cfg.Hosts[i].Addr = addr
				s.cfg.Hosts[i].Remark = strings.TrimSpace(req.Host.Remark)
				found = true
				break
			}
		}
		if !found {
			s.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "电脑不存在"})
			return
		}

	case "delete":
		id := req.ID
		if req.Host != nil && req.Host.ID != "" {
			id = req.Host.ID
		}
		out := make([]Host, 0, len(s.cfg.Hosts))
		for _, h := range s.cfg.Hosts {
			if h.ID != id {
				out = append(out, h)
			}
		}
		s.cfg.Hosts = out

	case "reorder":
		byID := map[string]Host{}
		for _, h := range s.cfg.Hosts {
			byID[h.ID] = h
		}
		out := make([]Host, 0, len(s.cfg.Hosts))
		seen := map[string]bool{}
		for _, id := range req.IDs {
			if h, ok := byID[id]; ok && !seen[id] {
				out = append(out, h)
				seen[id] = true
			}
		}
		for _, h := range s.cfg.Hosts {
			if !seen[h.ID] {
				out = append(out, h)
			}
		}
		s.cfg.Hosts = out

	default:
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未知操作"})
		return
	}
	s.mu.Unlock()

	if err := s.save(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "保存配置失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hosts": s.hosts()})
}

func validAddr(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || port == "" {
		return false
	}
	if _, err := net.LookupPort("tcp", port); err != nil {
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// 反向代理：把请求转发到某台 PC 的服务端
// ---------------------------------------------------------------------------

func (s *Server) proxy(id, path, method string, body []byte) (int, []byte, error) {
	h, ok := s.findHost(id)
	if !ok {
		return 0, nil, errors.New("电脑不存在")
	}
	url := "http://" + h.Addr + path
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// 命令走长超时客户端，状态探测仍走短超时客户端。
	c := s.client
	if path == "/cmd" {
		c = s.cmdClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.StatusCode, b, err
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if _, ok := s.findHost(id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"online":   false,
			"deviceId": "",
			"states":   []map[string]any{},
			"error":    "电脑不存在",
		})
		return
	}

	// ping 与 state 并发调用，PC 离线时最多等一个超时周期。
	type result struct {
		deviceID   string
		states     []map[string]any
		brightness map[string]any
		err        error
	}
	ch := make(chan result, 2)
	go func() {
		code, b, err := s.proxy(id, "/ping", http.MethodGet, nil)
		var p struct {
			OK       bool   `json:"ok"`
			DeviceID string `json:"deviceId"`
		}
		if err == nil && code == 200 {
			_ = json.Unmarshal(b, &p)
		}
		if err != nil || !p.OK {
			ch <- result{err: fmt.Errorf("offline")}
			return
		}
		ch <- result{deviceID: p.DeviceID}
	}()
	go func() {
		code, b, err := s.proxy(id, "/state", http.MethodPost, []byte("{}"))
		if err != nil || code != 200 {
			ch <- result{err: fmt.Errorf("state failed")}
			return
		}
		var v struct {
			States     []map[string]any `json:"states"`
			Brightness map[string]any   `json:"brightness"`
		}
		if err := json.Unmarshal(b, &v); err != nil {
			ch <- result{err: err}
			return
		}
		ch <- result{states: v.States, brightness: v.Brightness}
	}()

	online := false
	deviceID := ""
	states := []map[string]any{}
	var brightness map[string]any
	errMsg := ""
	for i := 0; i < 2; i++ {
		res := <-ch
		if res.err != nil {
			continue
		}
		if res.deviceID != "" {
			online = true
			deviceID = res.deviceID
		}
		if res.states != nil {
			online = true
			states = res.states
			brightness = res.brightness
		}
	}
	if !online {
		errMsg = "电脑离线或地址不可达"
	}
	resp := map[string]any{
		"online":   online,
		"deviceId": deviceID,
		"states":   states,
		"error":    errMsg,
	}
	if brightness != nil {
		resp["brightness"] = brightness
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "读取请求失败"})
		return
	}
	// 关机是破坏性命令：网页弹窗确认后会带 confirm=true。
	// 这里拦一道，防止脚本 / 误触 / 旧前端直接打接口就关掉电脑。
	var probe struct {
		Type    string `json:"type"`
		Confirm bool   `json:"confirm"`
	}
	if json.Unmarshal(body, &probe) == nil && probe.Type == "shutdown" && !probe.Confirm {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "关机需要二次确认"})
		return
	}
	code, resp, err := s.proxy(id, "/cmd", http.MethodPost, body)
	if err != nil {
		// /cmd 超时 ≠ 电脑断连。PC 端是同步执行启动/结束进程的，请求送达后
		// 即使网关这边等到超时，PC 仍会把命令做完。旧版报「无法连接」是误报，
		// 用户会以为没点上而重复点，结果重复启停。
		// 这里改成「已送达、状态稍后刷新」，前端据此刷新一次并延迟复查。
		if isTimeout(err) {
			// 先用短超时客户端快速探活，区分两种情形：
			//   · PC 在线、只是启动/结束进程慢 → 命令大概率已执行，让前端刷新状态
			//   · PC 真的离线               → 明确报离线，别假装「已送达」
			pcode, pb, pingErr := s.proxy(id, "/ping", http.MethodGet, nil)
			var p struct {
				OK bool `json:"ok"`
			}
			if pingErr == nil && pcode == 200 {
				_ = json.Unmarshal(pb, &p)
			}
			if pingErr != nil || !p.OK {
				writeJSON(w, http.StatusBadGateway, map[string]any{"error": "电脑离线或地址不可达"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":       true,
				"accepted": true,
				"timeout":  true,
				"note":     "命令已送达，电脑响应较慢，状态正在刷新",
			})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "无法连接该电脑: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(resp)
}

// isTimeout 判断转发失败是否为「等待响应超时」而非「连不上」。
// Go 的 http.Client 超时错误会被包成 *url.Error，既实现 net.Error，
// 也带 "deadline exceeded / Timeout exceeded" 文案，这里做双保险。
func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return strings.Contains(err.Error(), "deadline exceeded") ||
		strings.Contains(err.Error(), "Timeout exceeded")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

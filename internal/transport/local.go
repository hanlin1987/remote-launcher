package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/local/remote-launcher/internal/model"
)

// Local 是局域网直连通道：托盘内置 HTTP 服务，
// 手机在同一 WiFi 下直接访问 电脑IP:端口。
// 局域网可信环境，不做鉴权（用户要求无密钥）。
type Local struct {
	addr       string
	deviceID   string
	server     *http.Server
	handler    Handler
	states     func() []model.StateEvent
	brightness func() map[string]any
	status     StatusFunc
}

func NewLocal(addr, deviceID string) *Local {
	if addr == "" {
		addr = "0.0.0.0:17890"
	}
	return &Local{addr: addr, deviceID: deviceID}
}

// SetStateSource 注入完整条目状态快照（含名称、类型、图标）。
func (l *Local) SetStateSource(f func() []model.StateEvent) { l.states = f }

// SetBrightnessSource 注入亮度状态快照（value/supported/mode/note）。
func (l *Local) SetBrightnessSource(f func() map[string]any) { l.brightness = f }

func (l *Local) Start(ctx context.Context, hostID string, handler Handler, onStatus StatusFunc) error {
	l.handler = handler
	l.status = onStatus
	if l.deviceID == "" {
		l.deviceID = hostID
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", l.handlePing)
	mux.HandleFunc("/state", l.handleState)
	mux.HandleFunc("/cmd", l.handleCmd)
	l.server = &http.Server{
		Addr:              l.addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	ln, err := net.Listen("tcp", l.addr)
	if err != nil {
		return err
	}
	if l.status != nil {
		l.status("online")
	}
	go func() {
		<-ctx.Done()
		_ = l.server.Close()
	}()
	go func() { _ = l.server.Serve(ln) }()
	return nil
}

func (l *Local) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"deviceId": l.deviceID,
		"version":  1,
	})
}

func (l *Local) stateMap() map[string]any {
	events := []model.StateEvent{}
	if l.states != nil {
		events = l.states()
	}
	m := map[string]any{"states": events}
	if l.brightness != nil {
		m["brightness"] = l.brightness()
	}
	return m
}

func (l *Local) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, l.stateMap())
}

func (l *Local) handleCmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var cmd model.Command
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if cmd.Type == "state" || cmd.Type == "query" {
		writeJSON(w, http.StatusOK, l.stateMap())
		return
	}
	if l.handler == nil {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	ev := l.handler(cmd)
	if ev == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (l *Local) PublishState(model.StateEvent) error { return nil }
func (l *Local) PublishStatus(string) error          { return nil }

func (l *Local) Close() error {
	if l.server == nil {
		return errors.New("local transport not started")
	}
	return l.server.Close()
}

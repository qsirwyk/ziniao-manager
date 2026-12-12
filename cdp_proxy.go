package main

import (
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

func (m *Manager) serveCDP(w http.ResponseWriter, r *http.Request) {
	if !websocket.IsWebSocketUpgrade(r) {
		http.Error(w, "WebSocket required", 426)
		return
	}
	m.mu.RLock()
	s := m.shops[r.PathValue("id")]
	if s == nil {
		m.mu.RUnlock()
		http.Error(w, "Unknown shop", 404)
		return
	}
	s.Lock()
	row := s.row
	path, err := m.check(s, &row)
	s.Unlock()
	m.mu.RUnlock()
	// Pin the connection to this session, not just a reusable TCP port.
	id, ok := strings.CutPrefix(path, "/devtools/browser/")
	if err != nil || row.Port == 0 || !ok || id == "" || strings.ContainsAny(id, "/\\?#") {
		http.Error(w, "CDP session unavailable", 409)
		return
	}
	target := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", row.Port), Path: path}
	proxy := httputil.ReverseProxy{Transport: local.Transport, Rewrite: func(p *httputil.ProxyRequest) {
		p.Out.URL = target
		p.Out.Host = target.Host
		p.Out.Header.Del("Authorization")
		p.Out.Header.Del("Cookie")
	}}
	proxy.ServeHTTP(w, r)
}

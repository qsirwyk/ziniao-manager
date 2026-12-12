package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"strings"
	"sync"
	"time"
)

type RequestInfo struct {
	ID                  int
	Time, Action, Error string
	Status              int
	Millis              int64
	Pending             bool
}
type RequestDetail struct{ Curl, Response string }
type requestEntry struct {
	RequestInfo
	RequestDetail
	started  time.Time
	original string
}
type requestLog struct {
	sync.Mutex
	seq    int
	groups map[string][]*requestEntry
}

var requests = requestLog{groups: make(map[string][]*requestEntry)}

func mask(v any) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			mask(item)
		}
	case map[string]any:
		for k, value := range x {
			key := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(k))
			if strings.Contains(key, "password") || key == "passwd" || key == "pwd" {
				x[k] = "***"
			} else {
				mask(value)
			}
		}
	}
}
func maskedJSON(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var value any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&value) != nil {
		return fmt.Sprintf("非 JSON 响应，已隐藏正文（%d 字节）", len(raw))
	}
	mask(value)
	b, _ := json.MarshalIndent(value, "", "  ")
	return string(b)
}
func command(url, body string) string {
	curl := "curl.exe '" + strings.ReplaceAll(url, "'", "''") + "'"
	if body == "" {
		return curl
	}
	return "& { $OutputEncoding = [System.Text.UTF8Encoding]::new(); '" + strings.ReplaceAll(body, "'", "''") + "' | " + curl + " -H 'Content-Type: application/json' --data-binary '@-' }"
}
func (l *requestLog) begin(group, action, url string, body []byte) *requestEntry {
	curl := command(url, maskedJSON(body))
	l.Lock()
	defer l.Unlock()
	l.seq++
	now := time.Now()
	r := &requestEntry{RequestInfo: RequestInfo{ID: l.seq, Action: action, Time: now.Format("15:04:05.000"), Pending: true}, RequestDetail: RequestDetail{Curl: curl}, started: now}
	r.original = command(url, string(body))
	items := l.groups[group]
	if len(items) >= 100 {
		items[0] = nil
		items = items[1:]
	}
	l.groups[group] = append(items, r)
	return r
}
func (l *requestLog) originalCommand(id int) (string, error) {
	l.Lock()
	defer l.Unlock()
	for _, items := range l.groups {
		for _, r := range items {
			if r.ID == id {
				return r.original, nil
			}
		}
	}
	return "", errors.New("记录已过期")
}
func (a *App) CopyRequest(id int) error {
	cmd, err := requests.originalCommand(id)
	if err != nil {
		return err
	}
	return runtime.ClipboardSetText(a.ctx, cmd)
}
func (l *requestLog) finish(r *requestEntry, status int, body []byte, err error) {
	ms := time.Since(r.started).Milliseconds()
	response := maskedJSON(body)
	l.Lock()
	defer l.Unlock()
	r.Status = status
	r.Response = response
	r.Pending = false
	r.Millis = ms
	if err != nil {
		r.Error = err.Error()
	}
}
func (a *App) Requests(group string) []RequestInfo {
	requests.Lock()
	defer requests.Unlock()
	items := requests.groups[group]
	out := make([]RequestInfo, len(items))
	for i, v := range items {
		out[len(items)-1-i] = v.RequestInfo
	}
	return out
}
func (a *App) RequestBody(id int) RequestDetail {
	requests.Lock()
	defer requests.Unlock()
	for _, items := range requests.groups {
		for _, v := range items {
			if v.ID == id {
				return v.RequestDetail
			}
		}
	}
	return RequestDetail{Response: "记录已过期"}
}

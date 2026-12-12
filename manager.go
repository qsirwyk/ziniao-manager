package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"io"
	"maps"
	_ "modernc.org/sqlite"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Auth struct{ Company, Username, Password, Client string }
type Manager struct {
	mu       sync.RWMutex
	auth     Auth
	shops    map[string]*shop
	db       *sql.DB
	endpoint string
	token    string
	summary  string
}
type Row struct {
	BrowserIP                 string `json:"browserIp,omitempty"`
	IsExpired                 bool   `json:"isExpired,omitempty"`
	IsDynamic                 bool   `json:"isDynamic,omitempty"`
	StoreUsername             string `json:"store_username,omitempty"`
	PlatformID                string `json:"platform_id,omitempty"`
	Tags                      []string
	ID, Name, Platform, State string
	Port                      int `json:"debuggingPort"`
}
type shop struct {
	sync.Mutex
	row              Row
	key              string
	username         string
	ip               string
	expired, dynamic bool
}
type reply struct {
	StatusCode                    any
	BrowserList                   []map[string]any
	DebuggingPort                 any
	IPDetectionPage, LauncherPage string
}

var local = &http.Client{Timeout: 120 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (m *Manager) call(action, id string) (r reply, err error) {
	a := m.auth
	data := map[string]any{"requestId": uuid.NewString(), "action": action, "company": a.Company, "username": a.Username, "password": a.Password}
	if id != "" {
		data["browserOauth"] = id
	}
	if action == "startBrowser" {
		for k, v := range map[string]any{"isHeadless": 0, "runMode": "1", "isWaitPluginUpdate": 0, "isWebDriverReadOnlyMode": 0, "cookieTypeLoad": 0, "cookieTypeSave": 0, "isLoadUserPlugin": false, "pluginIdType": 1, "privacyMode": 0} {
			data[k] = v
		}
	}
	if action == "stopBrowser" {
		data["duplicate"] = 0
	}
	b, _ := json.Marshal(data)
	entry := requests.begin("ziniao", action, m.endpoint, b)
	var status int
	var raw []byte
	defer func() { requests.finish(entry, status, raw, err) }()
	resp, e := local.Post(m.endpoint, "application/json", bytes.NewReader(b))
	if e != nil {
		return r, fmt.Errorf("紫鸟服务未响应，请检查 WebDriver 模式和端口 16851 (%w)", e)
	}
	defer resp.Body.Close()
	status = resp.StatusCode
	raw, e = io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if e != nil {
		return r, e
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if resp.StatusCode != 200 || d.Decode(&r) != nil {
		return r, errors.New("紫鸟接口响应异常")
	}
	code := fmt.Sprint(r.StatusCode)
	if code == "-10003" {
		return r, errors.New("紫鸟登录失败，请检查账号设置")
	}
	if code != "0" {
		n, _ := strconv.Atoi(code)
		return r, fmt.Errorf("紫鸟接口 %s 失败，状态码 %d", action, n)
	}
	return r, nil
}
func (m *Manager) refresh() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.auth.Password == "" {
		return errors.New("请先设置紫鸟账号")
	}
	r, e := m.call("getBrowserList", "")
	if e != nil {
		return e
	}
	shops := map[string]*shop{}
	fields := map[string]bool{}
	counts := map[string]int{}
	for _, v := range r.BrowserList {
		for k := range v {
			fields[k] = true
		}
		platform, _ := v["platform_name"].(string)
		if strings.TrimSpace(platform) == "" {
			platform, _ = v["platformName"].(string)
		}
		platform = strings.TrimSpace(platform)
		if platform == "" {
			counts["未返回平台名称"]++
		} else {
			counts[platform]++
		}
		key, _ := v["browserOauth"].(string)
		name, _ := v["browserName"].(string)
		if key == "" {
			continue
		}
		id := fmt.Sprint(v["browserId"])
		if id == "<nil>" || id == "" {
			id = key
		}
		tags := []string{}
		values, _ := v["tags"].([]any)
		for _, value := range values {
			if tag, ok := value.(string); ok {
				tag = strings.TrimSpace(tag)
				if tag != "" && !slices.Contains(tags, tag) {
					tags = append(tags, tag)
				}
			}
		}
		username, _ := v["store_username"].(string)
		var platformID string
		if v["platform_id"] != nil {
			platformID = strings.TrimSpace(fmt.Sprint(v["platform_id"]))
		}
		ip, _ := v["browserIp"].(string)
		expired, _ := v["isExpired"].(bool)
		dynamic, _ := v["isDynamic"].(bool)
		shops[id] = &shop{
			row: Row{ID: id, Name: name, Platform: platform, PlatformID: platformID, State: "未打开", Tags: tags},
			key: key, username: strings.TrimSpace(username),
			ip: strings.TrimSpace(ip), expired: expired, dynamic: dynamic,
		}
	}
	stats, _ := json.Marshal(counts)
	m.summary = fmt.Sprintf("getBrowserList 返回 %d 条，已加载 %d 家。店铺字段 %s。平台统计 %s", len(r.BrowserList), len(shops), strings.Join(slices.Sorted(maps.Keys(fields)), ", "), stats)
	m.shops = shops
	return nil
}
func (m *Manager) rows() []Row {
	return m.listRows(false)
}
func (m *Manager) listRows(desktop bool) []Row {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Row{}
	for _, s := range m.shops {
		row := s.row
		if desktop {
			row.StoreUsername = s.username
			row.BrowserIP, row.IsExpired, row.IsDynamic = s.ip, s.expired, s.dynamic
		}
		if s.TryLock() {
			_, _ = m.check(s, &row)
			s.Unlock()
		} else {
			row.State = "处理中"
		}
		out = append(out, row)
	}
	return out
}
func (m *Manager) check(s *shop, row *Row) (string, error) {
	var port int
	var ws string
	var ready bool
	e := m.db.QueryRow("SELECT port,ws,ready FROM sessions WHERE shop=?", s.key).Scan(&port, &ws, &ready)
	if e == sql.ErrNoRows {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	if ws == "" || version(port) != ws {
		row.State = "连接失效"
		return "", nil
	}
	if !ready {
		row.State = "检测未通过"
	} else {
		row.State = "已打开"
		row.Port = port
	}
	return ws, nil
}
func (m *Manager) act(id, op string) (Row, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.shops[id]
	if s == nil {
		return Row{}, errors.New("请刷新列表并核对店铺 ID")
	}
	s.Lock()
	defer s.Unlock()
	row := s.row
	ws, e := m.check(s, &row)
	if e != nil {
		return row, e
	}
	switch op {
	case "close":
		if ws == "" {
			return row, errors.New("店铺连接已失效")
		}
		var port int
		if e = m.db.QueryRow("SELECT port FROM sessions WHERE shop=?", s.key).Scan(&port); e != nil {
			return row, e
		}
		if e = m.stopShop(s.key, port, ws); e != nil {
			return row, e
		}
		_, e = m.db.Exec("DELETE FROM sessions WHERE shop=?", s.key)
		return s.row, e
	case "focus", "cdp":
		if row.Port == 0 {
			return row, errors.New("店铺尚未就绪")
		}
		if op == "focus" {
			pid, err := browserPID(row.Port, ws)
			if err != nil {
				return row, err
			}
			e = foregroundShop(pid)
		}
		return row, e
	case "open":
		if row.Port != 0 {
			return row, nil
		}
	default:
		return row, errors.New("未知操作")
	}
	r, e := m.call("startBrowser", s.key)
	if e != nil {
		return row, e
	}
	port, _ := strconv.Atoi(fmt.Sprint(r.DebuggingPort))
	if port < 1 || port > 65535 {
		return row, errors.New("紫鸟未返回有效调试端口")
	}
	for i := 0; i < 20; i++ {
		ws = version(port)
		if ws != "" {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if ws == "" {
		return row, errors.New("CDP 连接失败")
	}
	_, e = m.db.Exec("INSERT OR REPLACE INTO sessions VALUES(?,?,?,0)", s.key, port, ws)
	if e != nil {
		return row, e
	}
	if r.IPDetectionPage == "" || r.LauncherPage == "" {
		return row, errors.New("缺少 IP 检测页或店铺主页")
	}
	if e = pageAction(port, r.IPDetectionPage, r.LauncherPage); e != nil {
		return row, e
	}
	if version(port) != ws {
		return row, errors.New("浏览器会话已变化")
	}
	_, e = m.db.Exec("UPDATE sessions SET ready=1 WHERE shop=?", s.key)
	row.Port = port
	row.State = "已打开"
	return row, e
}

var probe = &http.Client{Timeout: time.Second, Transport: local.Transport, CheckRedirect: local.CheckRedirect}

func readCDP(port int, path string, out any) bool {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/%s", port, path)
	entry := requests.begin("cdp", fmt.Sprintf("GET :%d/json/%s", port, path), endpoint, nil)
	resp, e := probe.Get(endpoint)
	if e != nil {
		requests.finish(entry, 0, nil, e)
		return false
	}
	defer resp.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e == nil && resp.StatusCode == 200 {
		e = json.NewDecoder(bytes.NewReader(raw)).Decode(out)
	}
	requests.finish(entry, resp.StatusCode, raw, e)
	return resp.StatusCode == 200 && e == nil
}
func version(port int) string {
	var v struct{ WebSocketDebuggerUrl string }
	if readCDP(port, "version", &v) {
		u, e := url.Parse(v.WebSocketDebuggerUrl)
		if e == nil && strings.HasPrefix(u.Path, "/devtools/browser/") && len(u.Path) > 18 {
			return u.Path
		}
	}
	return ""
}
func pageAction(port int, check, home string) error {
	var pages []struct{ Type, WebSocketDebuggerUrl string }
	if !readCDP(port, "list", &pages) {
		return errors.New("无法读取标签页")
	}
	for _, p := range pages {
		u, e := url.Parse(p.WebSocketDebuggerUrl)
		if p.Type != "page" || e != nil || !strings.HasPrefix(u.Path, "/devtools/page/") {
			continue
		}
		c, _, e := (&websocket.Dialer{HandshakeTimeout: 3 * time.Second}).Dial(fmt.Sprintf("ws://127.0.0.1:%d%s", port, u.Path), nil)
		if e != nil {
			continue
		}
		defer c.Close()
		c.SetReadLimit(4 << 20)
		seq := 0
		send := func(method string, params map[string]string) bool {
			seq++
			until := time.Now().Add(5 * time.Second)
			c.SetReadDeadline(until)
			c.SetWriteDeadline(until)
			if c.WriteJSON(map[string]any{"id": seq, "method": method, "params": params}) != nil {
				return false
			}
			for {
				var msg struct {
					ID     int
					Error  any
					Result struct {
						ErrorText string
						Result    struct{ Value bool }
					}
				}
				if c.ReadJSON(&msg) != nil {
					return false
				}
				if msg.ID == seq {
					return msg.Error == nil && msg.Result.ErrorText == "" && (method != "Runtime.evaluate" || msg.Result.Result.Value)
				}
			}
		}
		if !send("Page.navigate", map[string]string{"url": check}) {
			return errors.New("IP 检测页加载失败")
		}
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
			time.Sleep(500 * time.Millisecond)
			if send("Runtime.evaluate", map[string]string{"expression": `!!document.querySelector('button[class*="styles_btn--success"]')`}) {
				if send("Page.navigate", map[string]string{"url": home}) {
					return nil
				}
				return errors.New("打开店铺主页失败")
			}
		}
		return errors.New("IP 检测超时，请检查紫鸟窗口")
	}
	return errors.New("没有可用的店铺标签页")
}

package main

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestExitClient(t *testing.T) {
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["action"] != "exit" {
			t.Error("expected exit")
		}
		fmt.Fprint(w, `{"statusCode":0}`)
	}))
	defer fake.Close()
	m := Manager{db: db, auth: Auth{Password: "test"}, endpoint: fake.URL, shops: map[string]*shop{"a": {}}}
	if err := m.exitClient(func() bool { return false }, 0); err == nil || len(m.shops) != 1 {
		t.Fatal("premature cleanup")
	}
	if err := m.exitClient(func() bool { return true }, 0); err != nil || len(m.shops) != 0 {
		t.Fatal("exit failed", err)
	}
}

func TestAccessIndependentOfSourceIP(t *testing.T) {
	api := (&Manager{token: "test"}).api()
	for _, tc := range []struct {
		ip, path, token string
		want            int
	}{
		{"100.64.0.0", "/shops", "test", 200},
		{"100.127.255.255", "/shops/123/cdp/ws", "test", 426},
		{"100.90.1.2", "/shops/123/cdp/ws", "", 401},
		{"203.0.113.5", "/shops", "test", 200},
		{"203.0.113.5", "/shops/123/cdp/ws", "test", 426},
		{"203.0.113.5", "/shops", "", 401},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.RemoteAddr = tc.ip + ":12345"
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s: got %d, want %d", tc.ip, tc.path, w.Code, tc.want)
		}
	}
}

func TestAccountTags(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"statusCode":0,"browserList":[{"browserOauth":"a","tags":["1688","shein","1688"]},{"browserOauth":"b","tags":[]},{"browserOauth":"c"}]}`)
	}))
	defer fake.Close()
	m := Manager{auth: Auth{Password: "test"}, endpoint: fake.URL}
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"a": `["1688","shein"]`, "b": "[]", "c": "[]"} {
		got, err := json.Marshal(m.shops[key].row.Tags)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %s", key, got)
		}
	}
}

func TestPlatformFields(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"statusCode":0,"browserList":[{"browserOauth":"secret1","browserIp":"192.0.2.1","isExpired":true,"isDynamic":true,"platform_id":"018","platform_name":"SHEIN","store_username":"demo-user"},{"browserOauth":"secret2","platformName":"TEMU","platform_id":42},{"browserOauth":"secret3"}]}`)
	}))
	defer fake.Close()
	m := Manager{auth: Auth{Password: "test"}, endpoint: fake.URL}
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
	if m.shops["secret1"].row.Platform != "SHEIN" || m.shops["secret2"].row.Platform != "TEMU" || !strings.Contains(m.summary, "browserIp") || strings.Contains(m.summary, "secret") || strings.Contains(m.summary, "192.0.2.1") {
		t.Fatal("unexpected platform or summary")
	}
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m.db = db
	desktop, _ := json.Marshal((&App{m: &m}).Rows())
	if !strings.Contains(string(desktop), `"platform_id":"018"`) || m.shops["secret2"].row.PlatformID != "42" || m.shops["secret3"].row.PlatformID != "" {
		t.Fatal("unexpected platform ID")
	}
	api, _ := json.Marshal(m.rows())
	for _, field := range []string{`"browserIp":"192.0.2.1"`, `"isExpired":true`, `"isDynamic":true`} {
		if !strings.Contains(string(desktop), field) || strings.Contains(string(api), field) {
			t.Fatal("unexpected desktop IP fields")
		}
	}
	if !strings.Contains(string(desktop), `"store_username":"demo-user"`) || strings.Contains(string(api), "store_username") {
		t.Fatal("expected store username only in desktop rows")
	}
}

func TestLifecycle(t *testing.T) {
	db, e := openDB(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var count, session atomic.Int32
	var port string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json/version":
			fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws://localhost/devtools/browser/browser-%d"}`, session.Load())
		case "/json/list":
			fmt.Fprint(w, `[{"type":"page","webSocketDebuggerUrl":"ws://localhost/devtools/page/test"}]`)
		case "/devtools/page/test":
			u := websocket.Upgrader{}
			c, e := u.Upgrade(w, r, nil)
			if e != nil {
				return
			}
			defer c.Close()
			for {
				var req struct{ ID int }
				if c.ReadJSON(&req) != nil {
					return
				}
				c.WriteJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": true}}})
			}
		default:
			var a struct{ Action string }
			json.NewDecoder(r.Body).Decode(&a)
			switch a.Action {
			case "getBrowserList":
				fmt.Fprint(w, `{"statusCode":"0","browserList":[{"browserId":123,"browserOauth":"secret","browserName":"Test"}]}`)
			case "startBrowser":
				count.Add(1)
				fmt.Fprintf(w, `{"statusCode":0,"debuggingPort":"%s","ipDetectionPage":"https://example.test/ip","launcherPage":"https://example.test/"}`, port)
			case "stopBrowser":
				fmt.Fprint(w, `{"statusCode":0}`)
			}
		}
	}))
	defer fake.Close()
	port = fake.URL[len("http://127.0.0.1:"):]
	m := Manager{auth: Auth{Password: "test"}, db: db, endpoint: fake.URL, token: "test"}
	if e = m.refresh(); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, e := m.act("123", "open"); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal("duplicate launches", count.Load())
	}
	for _, tc := range []struct {
		token string
		want  int
	}{{"", 401}, {"Bearer test", 200}} {
		req := httptest.NewRequest("GET", "/shops/123/cdp", nil)
		req.RemoteAddr = "192.168.1.8:12345"
		req.Header.Set("Authorization", tc.token)
		w := httptest.NewRecorder()
		m.api().ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
	}
	session.Add(1)
	if _, e = m.act("123", "cdp"); e == nil {
		t.Fatal("reused port")
	}
	if _, e = m.act("123", "close"); e == nil {
		t.Fatal("closed foreign session")
	}
	session.Add(-1)
	if _, e = m.act("123", "close"); e == nil || m.rows()[0].Port == 0 {
		t.Fatal("must retain session when browser PID cannot be verified")
	}
}

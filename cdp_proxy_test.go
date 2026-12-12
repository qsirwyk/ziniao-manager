package main

import (
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCDPProxy(t *testing.T) {
	const path = "/devtools/browser/test"
	browser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://localhost/devtools/browser/test"}`)
			return
		}
		if r.URL.Path != path || r.Header.Get("Authorization") != "" {
			t.Error("unexpected target or credentials")
			return
		}
		u := websocket.Upgrader{}
		c, err := u.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		kind, data, err := c.ReadMessage()
		if err == nil {
			c.WriteMessage(kind, data)
		}
	}))
	defer browser.Close()
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("INSERT INTO sessions VALUES('key',?,?,1)", strings.TrimPrefix(browser.URL, "http://127.0.0.1:"), path)
	if err != nil {
		t.Fatal(err)
	}
	m := Manager{db: db, token: "example", shops: map[string]*shop{"123": {key: "key"}}}
	srv := httptest.NewServer(m.api())
	defer srv.Close()
	endpoint := "ws" + srv.URL[4:] + "/shops/123/cdp/ws"
	d := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	if _, res, e := d.Dial(endpoint, nil); e == nil || res == nil || res.StatusCode != 401 {
		t.Fatal("missing auth check")
	}
	c, _, err := d.Dial(endpoint, http.Header{"Authorization": {"Bearer example"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	c.WriteMessage(websocket.TextMessage, []byte("hello"))
	_, data, e := c.ReadMessage()
	if e != nil || string(data) != "hello" {
		t.Fatal("proxy failed", e)
	}
}

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEdgeWindow(t *testing.T) {
	if os.Getenv("TEST_EDGE_WINDOW") != "1" {
		t.Skip("interactive desktop required")
	}
	dir := t.TempDir()
	cmd := exec.Command(`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, "--user-data-dir="+dir, "--no-first-run", "--disable-background-mode", "--no-default-browser-check", "--remote-debugging-port=0", "about:blank", "about:blank")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait(); time.Sleep(time.Second) }()
	var port int
	var ws string
	for range 100 {
		time.Sleep(150 * time.Millisecond)
		data, _ := os.ReadFile(filepath.Join(dir, "DevToolsActivePort"))
		if fields := strings.Fields(string(data)); len(fields) >= 2 {
			port, _ = strconv.Atoi(fields[0])
			ws = fields[1]
			break
		}
	}
	if port == 0 || ws == "" {
		t.Fatal("missing test endpoint")
	}
	pid, e := browserPID(port, ws)
	if e != nil || int(pid) != cmd.Process.Pid {
		t.Fatal(pid, e)
	}
	var h uintptr
	for range 50 {
		h = shopWindow(pid)
		if h != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if h == 0 {
		t.Fatal("no window")
	}
	showWindow.Call(h, 6)
	time.Sleep(time.Second)
	if min, _, _ := iconic.Call(h); min == 0 {
		t.Fatal("not minimized")
	}
	if err := foregroundShop(pid); err != nil {
		t.Fatal(err)
	}
	if min, _, _ := iconic.Call(h); min != 0 {
		t.Fatal("still minimized")
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"statusCode":0}`) }))
	defer fake.Close()
	m := Manager{endpoint: fake.URL}
	if err := m.stopShop("test", port, ws); err != nil {
		t.Fatal(err)
	}
}

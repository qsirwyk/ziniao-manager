package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"github.com/getlantern/systray"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	winopts "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed tray.ico
var icon []byte

const addr = "0.0.0.0:16852"

const cred = "ZiniaoManager/Account"

type App struct {
	m   *Manager
	ctx context.Context
}

func online() bool {
	c, e := net.DialTimeout("tcp", "127.0.0.1:16851", 400*time.Millisecond)
	if e != nil {
		return false
	}
	c.Close()
	return true
}
func (a *App) Status() map[string]any {
	a.m.mu.RLock()
	defer a.m.mu.RUnlock()
	return map[string]any{"online": online(), "company": a.m.auth.Company, "username": a.m.auth.Username, "client": a.m.auth.Client}
}
func (a *App) Save(v Auth) error {
	a.m.mu.Lock()
	defer a.m.mu.Unlock()
	if v.Password == "" && v.Username == a.m.auth.Username && v.Company == a.m.auth.Company {
		v.Password = a.m.auth.Password
	}
	if v.Company == "" || v.Username == "" || v.Password == "" {
		return errors.New("请完整填写登录信息")
	}
	v.Client = strings.Trim(strings.TrimSpace(v.Client), "\"")
	if v.Client != "" && !filepath.IsAbs(v.Client) {
		return errors.New("请填写紫鸟客户端的完整路径")
	}
	if e := a.m.saveLocal(v); e != nil {
		return e
	}
	a.m.auth = v
	a.m.shops = nil
	a.m.summary = ""
	return nil
}
func (a *App) Start() error {
	a.m.mu.Lock()
	defer a.m.mu.Unlock()
	if online() {
		return nil
	}
	cmd := exec.Command("tasklist.exe", "/fo", "csv", "/nh")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	if e != nil {
		return e
	}
	if strings.Contains(strings.ToLower(string(b)), "superbrowser.exe") {
		return errors.New("紫鸟正在运行，16851 未就绪。请稍后刷新，或保存工作后退出普通模式紫鸟")
	}
	path := a.m.auth.Client
	if path == "" {
		path = os.Getenv("ZINIAO_CLIENT")
	}
	if path == "" {
		path = `E:\SuperBrowser\starter.exe`
	}
	cmd = exec.Command(path, "--run_type=web_driver", "--ipc_type=http", "--port=16851")
	cmd.Dir = filepath.Dir(path)
	cmd.Env = clientEnvironment
	if e = cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	for i := 0; i < 40; i++ {
		time.Sleep(time.Second)
		if online() {
			return nil
		}
	}
	return errors.New("等待紫鸟服务超时")
}
func (a *App) Refresh() error { return a.m.refresh() }
func (a *App) Summary() string {
	a.m.mu.RLock()
	defer a.m.mu.RUnlock()
	return a.m.summary
}
func (a *App) Rows() []Row                { return a.m.listRows(true) }
func (a *App) Action(id, op string) error { _, e := a.m.act(id, op); return e }
func (a *App) CopyToken() error           { return runtime.ClipboardSetText(a.ctx, a.m.token) }
func (a *App) CopyPort(id string) error {
	row, e := a.m.act(id, "cdp")
	if e != nil {
		return e
	}
	return runtime.ClipboardSetText(a.ctx, strconv.Itoa(row.Port))
}
func (m *Manager) api() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /shops/{id}/cdp/ws", m.serveCDP)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]bool{"online": online()})
	})
	list := func(w http.ResponseWriter, r *http.Request) {
		rows := m.rows()
		if r.URL.Path == "/shops/running" {
			var running = []Row{}
			for _, row := range rows {
				if row.Port != 0 {
					running = append(running, row)
				}
			}
			rows = running
		}
		json.NewEncoder(w).Encode(rows)
	}
	mux.HandleFunc("GET /shops", list)
	mux.HandleFunc("GET /shops/running", list)
	for _, pattern := range []string{"GET /shops/{id}/cdp", "POST /shops/{id}/open", "POST /shops/{id}/close"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			row, e := m.act(r.PathValue("id"), filepath.Base(r.URL.Path))
			if e != nil {
				w.WriteHeader(409)
				json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
				return
			}
			json.NewEncoder(w).Encode(row)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.token == "" || r.Header.Get("Authorization") != "Bearer "+m.token || r.Header.Get("Origin") != "" {
			http.Error(w, "Unauthorized", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
	})
}
func openDB(path string) (*sql.DB, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec("CREATE TABLE IF NOT EXISTS sessions(shop TEXT PRIMARY KEY,port INTEGER,ws TEXT,ready INTEGER)")
	return db, e
}
func run() error {
	ln, e := net.Listen("tcp4", addr)
	if e != nil {
		return errors.New("16852 已占用，请检查管理器托盘图标")
	}
	defer ln.Close()
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	tmp := filepath.Join(dir, "temp")
	if e = os.MkdirAll(tmp, 0700); e != nil {
		return e
	}
	for _, k := range []string{"TMP", "TEMP", "TMPDIR"} {
		if e = os.Setenv(k, tmp); e != nil {
			return e
		}
	}
	db, e := openDB(filepath.Join(dir, "sessions.db"))
	if e != nil {
		return e
	}
	defer db.Close()
	m := &Manager{db: db, endpoint: "http://127.0.0.1:16851"}
	if e = m.loadLocal(len(os.Args) == 2 && os.Args[1] == "--import-legacy"); e != nil {
		return e
	}
	srv := http.Server{Handler: m.api(), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()
	a := &App{m: m}
	return wails.Run(&options.App{Title: "紫鸟店铺管理器", Width: 1280, Height: 740, MinWidth: 860, MinHeight: 530, HideWindowOnClose: true,
		Windows:     &winopts.Options{WindowClassName: managerClass, WebviewUserDataPath: filepath.Join(dir, "webview")},
		AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{a}, OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			go runTray(ctx, func() {
				systray.SetIcon(icon)
				systray.SetTooltip("紫鸟店铺管理器 · 双击显示或隐藏")
				show := systray.AddMenuItem("显示管理器", "")
				quit := systray.AddMenuItem("退出管理器", "")
				for {
					select {
					case <-show.ClickedCh:
						showManager(ctx)
					case <-quit.ClickedCh:
						systray.Quit()
						runtime.Quit(ctx)
						return
					}
				}
			})
		}})
}
func main() {
	if e := run(); e != nil {
		windows.MessageBox(0, windows.StringToUTF16Ptr(e.Error()), windows.StringToUTF16Ptr("紫鸟店铺管理器"), 16)
	}
}

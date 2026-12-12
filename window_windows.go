package main

import (
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"golang.org/x/sys/windows"
	"runtime"
	"time"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var getForeground = user32.NewProc("GetForegroundWindow")
var setForeground = user32.NewProc("SetForegroundWindow")
var getWindow = user32.NewProc("GetWindow")
var visible = user32.NewProc("IsWindowVisible")
var iconic = user32.NewProc("IsIconic")
var showWindow = user32.NewProc("ShowWindowAsync")
var threadPID = user32.NewProc("GetWindowThreadProcessId")
var attach = user32.NewProc("AttachThreadInput")

func shopWindow(pid uint32) uintptr {
	hwnd, _, _ := user32.NewProc("GetTopWindow").Call(0)
	for i := 0; hwnd != 0 && i < 10000; i++ {
		var ownerPID uint32
		threadPID.Call(hwnd, uintptr(unsafe.Pointer(&ownerPID)))
		if ownerPID == pid {
			shown, _, _ := visible.Call(hwnd)
			owner, _, _ := getWindow.Call(hwnd, 4) // GW_OWNER
			if shown != 0 && owner == 0 {
				return hwnd
			}
		}
		hwnd, _, _ = getWindow.Call(hwnd, 2) // GW_HWNDNEXT
	}
	return 0
}

func foregroundShop(pid uint32) error {
	h := shopWindow(pid)
	if h == 0 {
		return errors.New("没有找到该店铺的浏览器窗口")
	}
	if min, _, _ := iconic.Call(h); min != 0 {
		showWindow.Call(h, 9) // SW_RESTORE
		for i := 0; i < 40; i++ {
			if min, _, _ := iconic.Call(h); min == 0 {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for attempt := 0; attempt < 2; attempt++ {
		fg, _, _ := getForeground.Call()
		if fg == h {
			return nil
		}
		tid, _, _ := threadPID.Call(fg, 0)
		self := uintptr(windows.GetCurrentThreadId())
		var joined uintptr
		if attempt == 1 && tid != 0 && tid != self {
			joined, _, _ = attach.Call(self, tid, 1)
		}
		setForeground.Call(h)
		if joined != 0 {
			attach.Call(self, tid, 0)
		}
		for i := 0; i < 12; i++ {
			if current, _, _ := getForeground.Call(); current == h {
				return nil
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	return errors.New("Windows 未将店铺窗口切到前台，请再次点击切换")
}

func browserSocket(port int, ws string) (*websocket.Conn, error) {
	c, _, err := (&websocket.Dialer{HandshakeTimeout: 3 * time.Second}).Dial(fmt.Sprintf("ws://127.0.0.1:%d%s", port, ws), nil)
	if err != nil {
		return nil, errors.New("无法连接店铺浏览器")
	}
	c.SetReadDeadline(time.Now().Add(4 * time.Second))
	c.SetWriteDeadline(time.Now().Add(4 * time.Second))
	return c, nil
}

func browserPID(port int, ws string) (uint32, error) {
	c, e := browserSocket(port, ws)
	if e != nil {
		return 0, e
	}
	defer c.Close()
	if e = c.WriteJSON(map[string]any{"id": 1, "method": "SystemInfo.getProcessInfo"}); e != nil {
		return 0, e
	}
	var msg struct {
		Result struct {
			ProcessInfo []struct {
				Type string
				ID   uint32
			}
		}
	}
	if c.ReadJSON(&msg) == nil {
		for _, p := range msg.Result.ProcessInfo {
			if p.Type == "browser" && p.ID != 0 {
				return p.ID, nil
			}
		}
	}
	return 0, errors.New("无法确定店铺浏览器进程")
}

func (m *Manager) stopShop(key string, port int, ws string) error {
	pid, e := browserPID(port, ws)
	if e != nil {
		return e
	}
	proc, e := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(proc)
	if version(port) != ws {
		return errors.New("店铺会话已变化")
	}
	_, stopErr := m.call("stopBrowser", key)
	if state, _ := windows.WaitForSingleObject(proc, 3000); state == windows.WAIT_OBJECT_0 {
		return nil
	}
	// Retry only through the original browser-level endpoint.
	if version(port) == ws {
		if c, err := browserSocket(port, ws); err == nil {
			c.WriteJSON(map[string]any{"id": 1, "method": "Browser.close"})
			c.Close()
		}
	}
	if state, _ := windows.WaitForSingleObject(proc, 10000); state == windows.WAIT_OBJECT_0 {
		return nil
	}
	if stopErr != nil {
		return stopErr
	}
	return errors.New("店铺浏览器进程仍在运行，请检查窗口是否有待确认的提示")
}

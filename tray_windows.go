package main

import (
	"context"
	"runtime"
	"unsafe"

	"github.com/getlantern/systray"
	wails "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

const managerClass = "ZiniaoManagerMainWindow"

func ownWindow(class string) uintptr {
	find := user32.NewProc("FindWindowExW")
	name := windows.StringToUTF16Ptr(class)
	var h uintptr
	for {
		h, _, _ = find.Call(0, h, uintptr(unsafe.Pointer(name)), 0)
		if h == 0 {
			return 0
		}
		var pid uint32
		threadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == windows.GetCurrentProcessId() {
			return h
		}
	}
}

func showManager(ctx context.Context) {
	h := ownWindow(managerClass)
	wails.WindowShow(ctx)
	if min, _, _ := iconic.Call(h); min != 0 {
		wails.WindowUnminimise(ctx)
	}
	setForeground.Call(h)
}

func toggleManager(ctx context.Context) {
	h := ownWindow(managerClass)
	shown, _, _ := visible.Call(h)
	min, _, _ := iconic.Call(h)
	if shown != 0 && min == 0 {
		wails.WindowHide(ctx)
		return
	}
	showManager(ctx)
}

func runTray(ctx context.Context, ready func()) {
	// The tray window, its subclass and message loop must share a Windows thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	systray.Register(ready, nil)
	h := ownWindow("SystrayClass")
	if h == 0 {
		return
	}
	controls := windows.NewLazySystemDLL("comctl32.dll")
	next := controls.NewProc("DefSubclassProc")
	callback := windows.NewCallback(func(hwnd, msg, w, l, id, data uintptr) uintptr {
		const trayMessage = 0x0401 // WM_USER + 1 in getlantern/systray
		if msg == trayMessage {
			switch uint16(l) {
			case 0x0202: // WM_LBUTTONUP would open the menu on the first click.
				return 0
			case 0x0203: // WM_LBUTTONDBLCLK
				go toggleManager(ctx)
				return 0
			}
		}
		result, _, _ := next.Call(hwnd, msg, w, l)
		return result
	})
	controls.NewProc("SetWindowSubclass").Call(h, callback, 1, 0)
	get := user32.NewProc("GetMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	var msg struct {
		Hwnd           uintptr
		Message        uint32
		WParam, LParam uintptr
		Time           uint32
		X, Y           int32
		Private        uint32
	}
	for {
		n, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			return
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"strings"
	"time"
	"unsafe"
)

func clientStopped() bool {
	if online() {
		return false
	}
	handle, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(handle, &p); err == nil; err = windows.Process32Next(handle, &p) {
		name := windows.UTF16ToString(p.ExeFile[:])
		if strings.EqualFold(name, "SuperBrowser.exe") || strings.EqualFold(name, "ziniao.exe") {
			return false
		}
	}
	return errors.Is(err, windows.ERROR_NO_MORE_FILES)
}

func (a *App) ExitZiniao() error {
	return a.m.exitClient(clientStopped, 20*time.Second)
}

func (m *Manager) exitClient(stopped func() bool, timeout time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.auth.Password == "" {
		return errors.New("请先设置紫鸟账号")
	}
	// Some clients close the HTTP connection before replying.
	_, err := m.call("exit", "")
	until := time.Now().Add(timeout)
	for {
		if stopped() {
			m.shops = nil
			m.summary = ""
			_, e := m.db.Exec("DELETE FROM sessions")
			return e
		}
		if time.Now().After(until) {
			if err != nil {
				return err
			}
			return errors.New("仍有紫鸟进程或服务在运行，请检查紫鸟窗口和托盘提示")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/danieljoos/wincred"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

var clientEnvironment = os.Environ()

type profile struct {
	Account Auth
	Token   string
}

func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("空配置")
	}
	src := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var dst windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&src, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &dst)
	} else {
		err = windows.CryptUnprotectData(&src, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &dst)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(dst.Data)))
	return append([]byte(nil), unsafe.Slice(dst.Data, dst.Size)...), nil
}

func (m *Manager) saveLocal(a Auth) error {
	data, err := json.Marshal(profile{a, m.token})
	if err != nil {
		return err
	}
	cipher, err := protect(data, true)
	if err != nil {
		return err
	}
	_, err = m.db.Exec("INSERT OR REPLACE INTO settings(id,encrypted) VALUES(1,?)", cipher)
	return err
}

func (m *Manager) loadLocal(legacy bool) error {
	if _, err := m.db.Exec("CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY,encrypted BLOB NOT NULL)"); err != nil {
		return err
	}
	var cipher []byte
	err := m.db.QueryRow("SELECT encrypted FROM settings WHERE id=1").Scan(&cipher)
	if err == nil {
		data, e := protect(cipher, false)
		if e == nil {
			var p profile
			if json.Unmarshal(data, &p) != nil || p.Token == "" {
				return errors.New("本地配置损坏")
			}
			m.auth, m.token = p.Account, p.Token
			return nil
		}
		// Another Windows user cannot reuse this machine's sessions.
		if !errors.Is(e, windows.ERROR_INVALID_DATA) {
			return e
		}
		if _, e = m.db.Exec("DELETE FROM sessions"); e != nil {
			return e
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	m.token = uuid.NewString()
	if legacy {
		account, e := wincred.GetGenericCredential(cred)
		if e != nil {
			return e
		}
		if e = json.Unmarshal(account.CredentialBlob, &m.auth); e != nil {
			return e
		}
		token, e := wincred.GetGenericCredential("ZiniaoManager/API")
		if e != nil {
			return e
		}
		m.token = string(token.CredentialBlob)
	}
	return m.saveLocal(m.auth)
}

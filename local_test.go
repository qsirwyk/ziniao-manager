package main

import (
	"bytes"
	"testing"
)

func TestLocalProfile(t *testing.T) {
	db, e := openDB(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	m := &Manager{db: db}
	if e = m.loadLocal(false); e != nil {
		t.Fatal(e)
	}
	a := Auth{Username: "test", Company: "company", Password: "private-test-password"}
	if e = m.saveLocal(a); e != nil {
		t.Fatal(e)
	}
	var blob []byte
	if e = db.QueryRow("SELECT encrypted FROM settings").Scan(&blob); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(blob, []byte(a.Password)) || bytes.Contains(blob, []byte(m.token)) {
		t.Fatal("unencrypted profile")
	}
	next := &Manager{db: db}
	if e = next.loadLocal(false); e != nil || next.auth != a || next.token != m.token {
		t.Fatal("profile did not persist", e)
	}
}

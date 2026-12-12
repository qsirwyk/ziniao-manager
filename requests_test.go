package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"statusCode":-10003,"nested":[{"store_username":"hidden-user","access_token":"hidden-token"}]}`)
	}))
	defer srv.Close()
	m := Manager{endpoint: srv.URL, auth: Auth{Password: "hidden-password"}}
	if _, err := m.call("stopBrowser", "hidden-oauth"); err == nil {
		t.Fatal("expected error")
	}
	a := App{}
	info := a.Requests("ziniao")[0]
	detail := a.RequestBody(info.ID)
	cmd, err := requests.originalCommand(info.ID)
	if err != nil || !strings.Contains(cmd, "hidden-password") || !strings.Contains(detail.Curl, "hidden-oauth") || !strings.Contains(detail.Response, "hidden-token") || !strings.Contains(detail.Response, "hidden-user") {
		t.Fatal("incorrect copy or masking")
	}
	if info.Pending || info.Status != 200 || info.Error == "" || !strings.Contains(detail.Curl, "stopBrowser") || !strings.Contains(detail.Response, "-10003") || strings.Contains(detail.Curl+detail.Response, "hidden-password") {
		t.Fatal("unexpected request details")
	}
	srv.Close()
	m.call("getBrowserList", "")
	if latest := a.Requests("ziniao")[0]; latest.Error == "" || latest.Status != 0 || latest.ID == info.ID {
		t.Fatal("missing network failure")
	}
}

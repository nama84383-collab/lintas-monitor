package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSecurity(t *testing.T) {
	t.Chdir(t.TempDir())
	old := cfg
	cfg = Config{Devices: map[string]Device{}}
	defer func() { cfg = old; next = time.Time{}; session = ""; bootstrap = ""; failures = 0 }()
	if prepareLogin() != nil || bootstrap == "" || validPassword("admin") {
		t.Fatal("initial password")
	}
	req := func(path, p, origin, token string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"User": "admin", "Pass": p})
		r := httptest.NewRequest("POST", "https://monitor.example"+path, strings.NewReader(string(b)))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Lintas", "1")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "lp2", Value: token})
		}
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	const o = "https://monitor.example"
	if req("/login", bootstrap, "https://other.example", "").Code != 400 {
		t.Fatal("origin")
	}
	if req("/login", "admin", o, "").Code != 401 || req("/login", bootstrap, o, "").Code != 429 {
		t.Fatal("backoff")
	}
	next = time.Time{}
	w := req("/login", bootstrap, o, "")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie")
	}
	if req("/password", "random-test-password", o, c.Value).Code != 200 || session == c.Value {
		t.Fatal("rotation")
	}
	if _, e := os.Stat("first-login.txt"); !os.IsNotExist(e) {
		t.Fatal("bootstrap retained")
	}
	if req("/password", "another-test-password", o, session).Code != 401 {
		t.Fatal("missing current password")
	}
	idle = time.Now().Add(-time.Minute)
	if req("/version", "", o, session).Code != 401 {
		t.Fatal("idle timeout")
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "nonce-") || !strings.Contains(w.Body.String(), "<script nonce=") {
		t.Fatal("CSP")
	}
}
func TestSessionChanges(t *testing.T) {
	a := Sample{At: time.Now(), uptime: 100, Ports: []Port{{Name: "<pppoe-1>", PPP: true, Up: true, idx: "1"}}}
	b := Sample{At: a.At.Add(300 * time.Second), uptime: 30100, Ports: []Port{{Name: "<pppoe-1>", PPP: true, Up: true, idx: "1", in: 37500000, out: 75000000}}}
	ratesAt(&b, a, 300)
	p := withTotal(b.Ports)[1]
	if p.Rx != 1 || p.Tx != 2 || !p.Valid {
		t.Fatal(p)
	}
	b.Ports[0].idx = "3"
	if events(a, b, nil)[0].Status != "Tersambung ulang" {
		t.Fatal("reconnect")
	}
	b.Ports = nil
	if events(a, b, nil)[0].Status != "Terputus" {
		t.Fatal("disconnect")
	}
	if percentage(1, 0) != nil || *percentage(3, 4) != 75 {
		t.Fatal("RAM")
	}
}

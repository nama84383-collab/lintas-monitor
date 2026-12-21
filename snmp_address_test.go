package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSNMPAddress(t *testing.T) {
	for _, host := range []string{"10.0.0.1", "172.16.50.1", "192.168.10.8"} {
		if !validSNMPHost(host, false) || !validSNMPHost(host, true) {
			t.Error(host)
		}
	}
	for _, host := range []string{"8.8.8.8", "1.1.1.1", "172.32.1.1"} {
		if !validSNMPHost(host, false) || validSNMPHost(host, true) {
			t.Error(host)
		}
	}
	for _, host := range []string{"", "0.0.0.0", "127.0.0.1", "169.254.169.254", "100.64.0.1", "198.18.0.1", "192.0.2.1", "203.0.113.5", "224.0.0.1", "255.255.255.255", "::ffff:8.8.8.8", "router.local", "1.2.3.4:161", "8.8.8.8/32", "https://1.1.1.1", "10.0.0.256"} {
		if validSNMPHost(host, false) || validSNMPHost(host, true) {
			t.Error(host)
		}
	}
}
func TestPublicRouterForm(t *testing.T) {
	t.Chdir(t.TempDir())
	oldCfg, oldSession, oldIdle, oldUntil, oldWorkers, oldProbe := cfg, session, idle, until, workers, probe
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, w := range workers {
			close(w.stop)
		}
		cfg, session, idle, until, workers, probe = oldCfg, oldSession, oldIdle, oldUntil, oldWorkers, oldProbe
	}()
	cfg = Config{Hash: "test", Devices: map[string]Device{}}
	workers = map[string]*Worker{}
	session = key()
	idle = time.Now().Add(time.Minute)
	until = idle
	calls := make(chan string, 4)
	probe = func(h, c string, p uint16, prefix string) (Sample, error) { calls <- h; return Sample{}, nil }
	post := func(path string, m map[string]any, code int, part string) string {
		b, _ := json.Marshal(m)
		r := httptest.NewRequest("POST", "https://monitor.example/"+path, strings.NewReader(string(b)))
		r.AddCookie(&http.Cookie{Name: "lp2", Value: session})
		r.Header.Set("X-Lintas", "1")
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != code || !strings.Contains(w.Body.String(), part) {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	m := map[string]any{"Host": " 1.1.1.1 ", "Name": "Lab", "Port": 161, "Community": "test"}
	post("test", m, 200, "0")
	if <-calls != "1.1.1.1" {
		t.Fatal("host")
	}
	m["OLT"] = true
	post("save", m, 400, "privat")
	m["OLT"] = false
	for _, port := range []int{0, 65536, -1} {
		m["Port"] = port
		post("test", m, 400, "Port UDP")
	}
	m["Port"] = 161
	id := strings.Trim(post("save", m, 200, ""), "\"")
	if <-calls != "1.1.1.1" {
		t.Fatal("save")
	}
	m["ID"] = id
	m["Host"] = "8.8.8.8"
	m["Community"] = ""
	post("test", m, 400, "community")
	m["Community"] = "another"
	post("save", m, 200, id)
	if <-calls != "8.8.8.8" {
		t.Fatal("edit")
	}
}

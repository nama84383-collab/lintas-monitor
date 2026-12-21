package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRatePOP(t *testing.T) {
	o := Offer{Up: 5, Down: 20, BurstUp: 8, BurstDown: 30, ThresholdUp: 3, ThresholdDown: 14, SecondsUp: 6, SecondsDown: 10, Priority: 4, MinUp: 1, MinDown: 2}
	if r, e := o.rate(); e != nil || r != "5M/20M 8M/30M 3M/14M 6/10 4 1M/2M" {
		t.Fatal(r, e)
	}
	o.MinDown = 22
	if _, e := o.rate(); e == nil {
		t.Fatal("invalid minimum")
	}
}
func mockPOP(t *testing.T) (targetConfig, map[string][]row) {
	data := map[string][]row{"ip/pool": {}, "ppp/profile": {}, "ppp/active": {}, "ppp/secret": {}}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/rest/")
		if u, p, ok := r.BasicAuth(); !ok || u != "test" || p != "lab" {
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case "GET":
			json.NewEncoder(w).Encode(data[path])
		case "PUT":
			var m row
			json.NewDecoder(r.Body).Decode(&m)
			m[".id"] = "*1"
			m["disabled"] = "false"
			data[path] = append(data[path], m)
		case "PATCH":
			var m row
			json.NewDecoder(r.Body).Decode(&m)
			data["ppp/secret"][0]["profile"] = m["profile"]
		case "DELETE":
			if path != "ppp/active/*A" {
				t.Error(path)
			}
			data["ppp/active"] = []row{}
		}
	}))
	old := targets
	t.Cleanup(func() { s.Close(); targets = old })
	p := targetConfig{POP: POP{NAS: "127.0.0.1", Pool: "LP-test", Ranges: "10.70.0.2-10.70.0.254", Gateway: "10.70.0.1", Radius: "rad1"}, URL: s.URL, User: "test", Password: "lab", CA: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))}
	targets = map[string]targetConfig{"test": p}
	return p, data
}
func TestLocalPOP(t *testing.T) {
	p, data := mockPOP(t)
	a := Account{Subscriber: Subscriber{ID: "lab36001", Username: "lp360"}, Status: "Terdaftar", Offer: Offer{POP: "test", Mode: "lokal", Name: "Home", Up: 10, Down: 20, Priority: 8}}
	if a.Offer.prepare() != nil || activateSubscriber(a, "testingonly") != nil || activateSubscriber(a, "testingonly") != nil {
		t.Fatal("activation")
	}
	if len(data["ip/pool"]) != 1 || len(data["ppp/profile"]) != 2 || len(data["ppp/secret"]) != 1 {
		t.Fatal("duplicate")
	}
	data["ppp/active"] = []row{{"name": a.Username, "service": "pppoe", ".id": "*A"}}
	if !strings.HasPrefix(monitor(Book{Accounts: []Account{a}})[a.ID], "Online") {
		t.Fatal("session")
	}
	if changeAccess(a, true) != nil || len(data["ppp/active"]) != 0 || data["ppp/secret"][0]["profile"] != blocked {
		t.Fatal("isolate")
	}
	if changeAccess(a, false) != nil || data["ppp/secret"][0]["profile"] != a.Offer.Profile {
		t.Fatal("restore")
	}
	data["ppp/secret"][0]["comment"] = "unowned"
	if changeAccess(a, true) == nil {
		t.Fatal("ownership")
	}
	if p.ensure(context.Background(), "ip/pool", row{"name": "overlap", "ranges": "10.70.0.20-10.70.0.40"}) == nil {
		t.Fatal("overlap")
	}
}
func TestPopLab(t *testing.T) {
	if os.Getenv("LP_POP_LAB") != "yes" {
		t.Skip("dedicated local FreeRADIUS lab only")
	}
	mockPOP(t)
	dsn := "host=127.0.0.1 port=25437 dbname=lp_radius sslmode=disable"
	db, _ := sql.Open("postgres", dsn)
	defer db.Close()
	schema, _ := os.ReadFile("traffic.sql")
	if _, e := db.Exec(string(schema)); e != nil {
		t.Fatal(e)
	}
	targets["rad1"] = targetConfig{DSN: dsn + " user=lp_radpanel", IsolateGroup: blocked}
	trafficDB, _ = radiusDB(targets["rad1"])
	defer func() { trafficDB.Close(); trafficDB = nil }()
	a := Account{Subscriber: Subscriber{ID: "lab36001", Username: "lp360"}, Status: "Terdaftar", Offer: Offer{POP: "test", Mode: "radius", Name: "Home", Up: 10, Down: 20, Priority: 8}}
	if a.Offer.prepare() != nil {
		t.Fatal("plan")
	}
	if e := activateSubscriber(a, "testingonly"); e != nil {
		t.Fatal(e)
	}
	if changeAccess(a, true) != nil || changeAccess(a, false) != nil {
		t.Fatal("access")
	}
	p := a.Offer
	p.ID = "newPlan"
	p.Name = "Home 30"
	p.Down = 30
	if p.prepare() != nil || switchPackage(a, p) != nil {
		t.Fatal("change RADIUS package")
	}
	a.Offer = p
	if changeAccess(a, true) != nil || changeAccess(a, false) != nil {
		t.Fatal("updated policy")
	}
	x := Sample{At: time.Now(), Ports: []Port{{Name: "pppoe-lab", Valid: true, Up: true, PPP: true, Rx: 14, Tx: 7}}}
	for i := 0; i < 2; i++ {
		if e := storePoll(context.Background(), trafficDB, "lab", x); e != nil {
			t.Fatal(e)
		}
	}
	for _, h := range []int{1, 168, 720} {
		w := httptest.NewRecorder()
		trafficGraph(w, "lab", totalName, h)
		if w.Header().Get("X-Storage") != "PostgreSQL" || !strings.Contains(w.Body.String(), ",14,7]") {
			t.Fatal(w.Body.String())
		}
	}
}
func TestPortalStandalone(t *testing.T) {
	w := httptest.NewRecorder()
	portal(w, httptest.NewRequest("GET", "http://example.test/api?name=random", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "sementara dibatasi") || strings.Contains(w.Body.String(), "random") {
		t.Fatal("portal")
	}
}

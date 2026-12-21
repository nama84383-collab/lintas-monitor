package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignupFlow(t *testing.T) {
	old, f, p := targets, bookFile, provision
	defer func() { targets = old; bookFile = f; provision = p }()
	bookFile = filepath.Join(t.TempDir(), "book.json")
	b := Book{Accounts: []Account{}}
	if e := b.apply(Order{Action: "offer", Offer: Offer{Name: "Home", Router: "pop", Profile: "P", Price: 150000, Mode: "lokal"}}); e != nil {
		t.Fatal(e)
	}
	q := Order{Action: "submit", Customer: Subscriber{ID: "123456789", Name: "Test", Username: "test", Phone: "08123456789", Address: "Solo", Due: "2027-01-01", PlanID: b.Offers[0].ID, Sales: "budi"}}
	if e := b.apply(q); e != nil {
		t.Fatal(e)
	}
	if b.apply(q) == nil || salesAllowed(b, q, "ani") || salesAllowed(b, Order{Action: "paid"}, "budi") {
		t.Fatal("role or revision")
	}
	duplicate := q
	duplicate.Customer.ID = "abcdefghi"
	if b.apply(duplicate) == nil {
		t.Fatal("duplicate")
	}
	q.Action = "invoice"
	q.Revision = 1
	q.Secret = "not-a-real-secret"
	if b.apply(q) == nil {
		t.Fatal("unconfigured target")
	}
	targets = map[string]targetConfig{"pop": {URL: "https://router.example", User: "admin", Password: "fake"}}
	provision = func(Account, string) error { return noAccess }
	if b.apply(q) == nil {
		t.Fatal("timeout ignored")
	}
	b, e := readBook()
	if e != nil || b.Accounts[0].Status != "Diperiksa" || b.Accounts[0].Invoice != "" {
		t.Fatal("failed activation", e)
	}
	data, _ := os.ReadFile(bookFile)
	if strings.Contains(string(data), q.Secret) {
		t.Fatal("password leaked")
	}
	provision = func(Account, string) error { return nil }
	q.Action = "retryInvoice"
	q.Revision = 2
	if e = b.apply(q); e != nil || b.Accounts[0].Invoice == "" {
		t.Fatal(e)
	}
	q.Action = "paid"
	q.Revision = 3
	if b.apply(q) != nil || b.apply(q) == nil {
		t.Fatal("double payment")
	}
}
func TestRouterSignup(t *testing.T) {
	var stored map[string]string
	puts := 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/ppp/secret" {
			t.Error("path")
		}
		if r.Method == "PUT" {
			puts++
			json.NewDecoder(r.Body).Decode(&stored)
			stored["disabled"] = "false"
			return
		}
		if stored == nil {
			w.Write([]byte("[]"))
			return
		}
		json.NewEncoder(w).Encode([]map[string]string{stored})
	}))
	defer s.Close()
	a := Account{Subscriber: Subscriber{ID: "123", Username: "test"}, Offer: Offer{Profile: "p"}}
	run := func() error {
		return addRouter(context.Background(), targetConfig{URL: s.URL}, a, "testpassword", s.Client())
	}
	if run() != nil || run() != nil || puts != 1 {
		t.Fatal("idempotency")
	}
	a.ID = "other"
	if run() == nil || puts != 1 {
		t.Fatal("overwrote existing")
	}
}
func TestLocalRadius(t *testing.T) {
	if os.Getenv("LP_TEMP_PG") != "yes" {
		t.Skip("isolated test postgres only")
	}
	target := targetConfig{DSN: "host=127.0.0.1 port=25434 dbname=postgres sslmode=disable search_path=lp_quickadd_test"}
	db, e := sql.Open("postgres", target.DSN)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	schema, _ := os.ReadFile("radius-signup.sql")
	_, e = db.Exec(`CREATE SCHEMA lp_quickadd_test;
 CREATE TABLE radcheck(username text,attribute text,op text,value text);
 CREATE TABLE radreply(LIKE radcheck);
 CREATE TABLE radusergroup(username text,groupname text,priority integer);
 CREATE TABLE radgroupreply(groupname text);
 INSERT INTO radgroupreply VALUES('P');` + string(schema))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DROP SCHEMA lp_quickadd_test CASCADE")
	a := Account{Subscriber: Subscriber{ID: "abc", Username: "test", IP: "10.1.1.1"}, Offer: Offer{Profile: "P"}}
	for i := 0; i < 2; i++ {
		if e = addRadius(context.Background(), target, a, "testpassword"); e != nil {
			t.Fatal(e)
		}
	}
	a.ID = "other"
	if addRadius(context.Background(), target, a, "otherpass") == nil {
		t.Fatal("collision")
	}
	var n int
	if db.QueryRow("SELECT count(*) FROM radcheck").Scan(&n) != nil || n != 1 {
		t.Fatal("duplicate")
	}
}

func TestSalesBoundary(t *testing.T) {
	old := bookFile
	defer func() { bookFile = old }()
	bookFile = filepath.Join(t.TempDir(), "state.json")
	b := Book{Offers: []Offer{}, Accounts: []Account{{Subscriber: Subscriber{ID: "12345678", Sales: "satu", Name: "Visible"}}, {Subscriber: Subscriber{ID: "87654321", Sales: "dua", Name: "Private"}}}}
	if err := writeBook(b); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		action string
		code   int
	}{{"list", 200}, {"paid", 403}, {"offer", 403}, {"activate", 403}, {"discard", 403}} {
		w := httptest.NewRecorder()
		customerAPI(w, httptest.NewRequest("POST", "/customers", nil), Order{Action: test.action}, "satu")
		if w.Code != test.code || strings.Contains(w.Body.String(), "Private") || test.action == "list" && !strings.Contains(w.Body.String(), "Visible") {
			t.Fatal(test.action, w.Code)
		}
	}
}

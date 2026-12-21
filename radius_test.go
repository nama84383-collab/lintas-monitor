package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRADIUSOptIn(t *testing.T) {
	if autoReady(targetConfig{DSN: "dsn", Auto: true, IsolateGroup: "isolir"}) || autoReady(targetConfig{DSN: "dsn", IsolateGroup: "isolir", AutoUsers: []string{"demo"}}) {
		t.Fatal("must opt in per user")
	}
	if rateRE.MatchString("5M\nOther") || sessionRE.MatchString("abc\"") || !rateRE.MatchString("5M/20M") {
		t.Fatal("attribute validation")
	}
}
func TestRadiusManagement(t *testing.T) {
	if os.Getenv("LP_RAD_TEST") != "1" {
		t.Skip("requires disposable PostgreSQL with FreeRADIUS 3 schema")
	}
	ctx := context.Background()
	target := targetConfig{DSN: "host=127.0.0.1 port=25435 dbname=postgres sslmode=disable search_path=lp_panel_test", CoA: map[string]int{"10.0.0.1": 3799}, AutoUsers: []string{"lab"}, Auto: true, IsolateGroup: "slow", GraceDays: 1}
	db, e := radiusDB(target)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	exec := func(q string) {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE SCHEMA lp_panel_test")
	defer db.Exec("DROP SCHEMA lp_panel_test CASCADE")
	for _, p := range []string{os.Getenv("LP_RAD_SCHEMA"), "radius-signup.sql"} {
		s, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(s))
	}
	nas := radiusRequest{Action: "nas", Name: "POP1", IP: "10.0.0.1", Secret: "testing_example_123456"}
	if _, e := saveRadius(ctx, db, nas); e != nil {
		t.Fatal(e)
	}
	if _, e := saveRadius(ctx, db, nas); e == nil {
		t.Fatal("duplicate NAS")
	}
	nas.ID = 1
	nas.Secret = ""
	nas.Name = "POP2"
	if _, e := saveRadius(ctx, db, nas); e != nil {
		t.Fatal(e)
	}
	if _, e := saveRadius(ctx, db, radiusRequest{Action: "group", Group: "home", Rate: "5M/20M"}); e != nil {
		t.Fatal(e)
	}
	a := Account{Subscriber: Subscriber{ID: "abc123", Username: "lab", Due: "2026-01-01"}, Offer: Offer{Profile: "home"}, Invoice: "LP-01"}
	if e := addRadius(ctx, target, a, "mock-password"); e != nil {
		t.Fatal(e)
	}
	exec(`insert into radacct(acctsessionid,acctuniqueid,username,nasipaddress,acctstarttime,acctinputoctets) values('s1','u1','lab','10.0.0.1',now(),222),('s2','u2','old','10.0.0.1',now()-interval '1 day',0);
 insert into radpostauth(username,pass,reply) values('lab','mock-password','Access-Reject');
 insert into radgroupreply(groupname,attribute,op,value) values('slow','Mikrotik-Group',':=','isolir')`)
	var p radiusPanel
	if e := radiusSummary(ctx, db, &p); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(p)
	if p.Fresh != 1 || p.Open != 2 || p.Accounts != 1 || len(p.Rejects) != 1 || p.NAS[0]["name"] != "POP2" || strings.Contains(string(b), "testing_example") || strings.Contains(string(b), "mock-password") {
		t.Fatal("summary")
	}
	old := runRadius
	defer func() { runRadius = old }()
	calls := 0
	runRadius = func(_ context.Context, addr, k, secret, attrs string) bool {
		calls++
		return addr == "10.0.0.1:3799" && secret == "testing_example_123456" && strings.Contains(attrs, "s1") && (k == "disconnect" || strings.Contains(attrs, "5M/20M"))
	}
	if sendSession(ctx, db, target, 2, "old", "disconnect", "") || sendSession(ctx, db, target, 1, "wrong", "disconnect", "") || !sendSession(ctx, db, target, 1, "lab", "coa", "5M/20M") {
		t.Fatal("target selection")
	}
	for n, profile := range []string{"home", "slow", "slow", "home"} {
		if n == 3 {
			a.Paid = "paid"
		}
		if e := applyPolicy(ctx, db, target, a, time.Date(2026, 1, n+2, 0, 0, 0, 0, wib)); e != nil {
			t.Fatal(e)
		}
		var actual string
		if db.QueryRow("SELECT groupname FROM radusergroup WHERE username='lab'").Scan(&actual) != nil || actual != profile {
			t.Fatal(n, actual)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}

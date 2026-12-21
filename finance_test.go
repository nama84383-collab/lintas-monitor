package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func labBook(t *testing.T) Book {
	t.Helper()
	f, access, old := bookFile, adjustAccess, targets
	t.Cleanup(func() { bookFile = f; adjustAccess = access; targets = old })
	bookFile = filepath.Join(t.TempDir(), "customers.json")
	targets = map[string]targetConfig{"pop1": {POP: POP{NAS: "172.16.50.1"}}}
	a := Account{Subscriber: Subscriber{ID: "example001", Username: "ppptest", Name: "Test", Phone: "628123456789", Due: "2026-01-31", Sales: "Adi", Commission: 10000}, Offer: Offer{POP: "pop1", Price: 150000, Name: "Home"}, Status: "Terdaftar", Invoice: "LP-001"}
	b := Book{Offers: []Offer{}, Accounts: []Account{a}}
	if writeBook(b) != nil || migrateBook() != nil || migrateBook() != nil {
		t.Fatal("migration")
	}
	b, e := readBook()
	backups, _ := filepath.Glob(bookFile + ".pre370-*.bak")
	if e != nil || len(b.Bills) != 1 || len(backups) != 1 || b.Accounts[0].Monthly || b.Accounts[0].AutoCut {
		t.Fatal("unsafe migration")
	}
	return b
}
func labTime(date string) time.Time {
	v, _ := time.ParseInLocation(dayLayout, date, wib)
	return v.Add(9 * time.Hour)
}
func TestCyclesPayments(t *testing.T) {
	b := labBook(t)
	now := labTime("2026-02-01")
	if v, _ := cycleDue("2024-01-31", "2024-02"); v != "2024-02-29" {
		t.Fatal(v)
	}
	if _, e := b.transact(FinanceRequest{Action: "schedule", ID: "example001", Monthly: true}, now); e != nil {
		t.Fatal(e)
	}
	if len(b.Bills) != 2 || b.Bills[1].Due != "2026-02-28" || b.generate(now, "2026-02", "") != 0 {
		t.Fatal(b.Bills)
	}
	pay := FinanceRequest{Action: "pay", ID: "LP-001", Amount: 150000, Method: "Transfer", Reference: "bank-01"}
	if _, e := b.transact(pay, now); e != nil || b.Accounts[0].Paid == "" {
		t.Fatal(e)
	}
	if _, e := b.transact(pay, now); e == nil {
		t.Fatal("double payment")
	}
	pay.ID = b.Bills[1].ID
	if _, e := b.transact(pay, now); e == nil {
		t.Fatal("duplicate reference")
	}
	pay.Reference = "bank-02"
	pay.Amount = 1
	if _, e := b.transact(pay, now); e == nil {
		t.Fatal("underpayment")
	}
	q := FinanceRequest{Action: "settle", ID: "LP-001", Amount: 10000}
	if _, e := b.transact(q, now); e != nil {
		t.Fatal(e)
	}
	if _, e := b.transact(q, now); e == nil {
		t.Fatal("duplicate payout")
	}
	if writeBook(b) != nil {
		t.Fatal("persist")
	}
	monthlyTick(labTime("2026-04-01"))
	monthlyTick(labTime("2026-04-01"))
	b, _ = readBook()
	if len(b.Bills) != 4 || b.Bills[2].Due != "2026-03-31" {
		t.Fatal(b.Bills)
	}
}
func TestIsolationRetryAndRestore(t *testing.T) {
	b := labBook(t)
	a := &b.Accounts[0]
	a.AutoCut = true
	a.Grace = 1
	if writeBook(b) != nil {
		t.Fatal("save")
	}
	calls := 0
	adjustAccess = func(a Account, want bool) error {
		calls++
		if calls == 1 {
			return errors.New("offline")
		}
		if want != (calls == 2) {
			t.Fatal("incorrect decision")
		}
		return nil
	}
	monthlyTick(labTime("2026-02-01"))
	if calls != 0 {
		t.Fatal("grace ignored")
	}
	now := labTime("2026-02-02")
	monthlyTick(now)
	b, _ = readBook()
	if b.Accounts[0].Held || b.Accounts[0].Pending == "" {
		t.Fatal("false success")
	}
	monthlyTick(now)
	monthlyTick(now)
	b, _ = readBook()
	if calls != 2 || !b.Accounts[0].Held {
		t.Fatal("missing retry")
	}
	if _, e := b.transact(FinanceRequest{Action: "pay", ID: "LP-001", Amount: 150000, Method: "Tunai"}, now); e != nil || writeBook(b) != nil {
		t.Fatal(e)
	}
	monthlyTick(now)
	b, _ = readBook()
	if calls != 3 || b.Accounts[0].Held {
		t.Fatal("not restored")
	}
}
func TestPrivateCustomer(t *testing.T) {
	b := labBook(t)
	b.Bills = append(b.Bills, Bill{ID: "OTHER", Customer: "other"})
	token, e := b.transact(FinanceRequest{Action: "portal", ID: "example001"}, localNow())
	if e != nil {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	if _, e = b.qris(FinanceRequest{Action: "uploadQR", ID: "example001", Image: base64.StdEncoding.EncodeToString(buf.Bytes())}, localNow()); e != nil || writeBook(b) != nil {
		t.Fatal(e)
	}
	contents, _ := os.ReadFile(bookFile)
	if bytes.Contains(contents, []byte(token)) {
		t.Fatal("stored plaintext")
	}
	w := httptest.NewRecorder()
	customerView(w, token)
	if w.Code != 200 || strings.Contains(w.Body.String(), "OTHER") || strings.Contains(w.Body.String(), "Commission") || !strings.Contains(w.Body.String(), "data:image/png") {
		t.Fatal("portal visibility")
	}
	b.transact(FinanceRequest{Action: "revoke", ID: "example001"}, localNow())
	writeBook(b)
	w = httptest.NewRecorder()
	customerView(w, token)
	if w.Code != 404 {
		t.Fatal("revoke")
	}
}
func TestNotices(t *testing.T) {
	b := labBook(t)
	a := &b.Accounts[0]
	a.Notify = true
	now := labTime("2026-01-24")
	if _, msg := b.nextNotice(now); msg != nil {
		t.Fatal("no consent")
	}
	a.Consent = true
	writeBook(b)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Device-Id") != "lab" {
			t.Error("device")
		}
		switch r.URL.Path {
		case "/send/message":
			calls++
			var m row
			json.NewDecoder(r.Body).Decode(&m)
			if m["phone"] != a.Phone {
				t.Error("recipient")
			}
			w.Write([]byte(`{"code":"SUCCESS"}`))
		case "/app/login":
			w.Write([]byte(`{"results":{"qr_link":"http://remote.invalid/not-allowed"}}`))
		default:
			t.Error("unexpected path")
		}
	}))
	defer srv.Close()
	g := gateway{srv.URL, "user", "localtest", "lab"}
	processNotice(g, now)
	processNotice(g, now)
	if calls != 1 {
		t.Fatal(calls)
	}
	if _, e := g.info("qr"); e == nil {
		t.Fatal("unsafe QR URL")
	}
}
func TestRestrictedTickets(t *testing.T) {
	b := labBook(t)
	b.Tickets = []Ticket{{ID: "a", Customer: "example001", Tech: "tech", Title: "A"}, {ID: "b", Tech: "other", Title: "private"}}
	writeBook(b)
	s := salesSession{Name: "tech", Role: "teknisi"}
	w := httptest.NewRecorder()
	staffTickets(w, FinanceRequest{Action: "list"}, s)
	if w.Code != 200 || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "Invoice") {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	staffTickets(w, FinanceRequest{Action: "ticket", Ticket: Ticket{ID: "b", State: "Selesai"}}, s)
	if w.Code != 409 {
		t.Fatal("foreign ticket")
	}
}
func TestImportNoProvisioning(t *testing.T) {
	b := labBook(t)
	b.Offers = []Offer{{ID: "plan01", Mode: "lokal", Router: "pop1", POP: "pop1", Name: "Home", Price: 120000}}
	c := Subscriber{Name: "Import", Phone: "081234567898", PlanID: "plan01", Address: "Solo", Due: "2027-01-05"}
	if e := b.attach(Existing{"pop1", "existing-user", "basic"}, c); e != nil {
		t.Fatal(e)
	}
	a := b.Accounts[1]
	if !a.External || a.Invoice == "" || len(b.Bills) != 2 {
		t.Fatal("unlinked")
	}
	if _, e := b.transact(FinanceRequest{Action: "schedule", Monthly: true, AutoCut: true, ID: a.ID, Revision: a.Revision}, localNow()); e == nil {
		t.Fatal("external auto cut")
	}
}
func TestPlanSwitchLocal(t *testing.T) {
	_, rows := mockPOP(t)
	a := Account{Subscriber: Subscriber{ID: "sample123", Username: "lab"}, Status: "Terdaftar", Offer: Offer{ID: "first", POP: "test", Mode: "lokal", Name: "Home", Up: 10, Down: 20, Priority: 8}}
	if a.Offer.prepare() != nil || activateSubscriber(a, "test-pass") != nil {
		t.Fatal("setup")
	}
	p := a.Offer
	p.ID = "second"
	p.Name = "Home 30"
	p.Down = 30
	if p.prepare() != nil {
		t.Fatal("plan")
	}
	rows["ppp/active"] = []row{{"name": "lab", "service": "pppoe"}}
	if switchPackage(a, p) == nil {
		t.Fatal("online change")
	}
	rows["ppp/active"] = []row{}
	if switchPackage(a, p) != nil || switchPackage(a, p) != nil || rows["ppp/secret"][0]["profile"] != p.Profile {
		t.Fatal("change")
	}
}

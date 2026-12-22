package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const dayLayout = "2006-01-02"

type Bill struct {
	OrderID, PayURL, PayStatus, PayCreated                                                 string
	ID, Customer, Name, Plan, Due, Period, Issued, Paid, Method, Reference, Sales, Settled string
	Amount, Commission                                                                     int64
}
type Audit struct{ At, Action, Target string }
type Ticket struct {
	ID, Customer, Title, Tech, State, Note, Created, Updated string
	Revision                                                 int
}
type AssetRecord struct {
	ID, Kind, Name, Parent, IP, Location string
	Capacity                             int
}
type FinanceRequest struct {
	Action, ID, Period, Method, Reference, Token, Image string
	Amount                                              int64
	Monthly, AutoCut                                    bool
	Grace, Revision                                     int
	Ticket                                              Ticket
	Asset                                               AssetRecord
}

var invalidFinance = errors.New("Periksa data atau muat ulang. Transaksi tidak diproses.")

func localNow() time.Time      { return time.Now().In(wib) }
func stamp(t time.Time) string { return t.In(wib).Format(time.RFC3339) }
func (b *Book) logEntry(now time.Time, action, id string) {
	b.Events = append(b.Events, Audit{stamp(now), action, id})
	if len(b.Events) > 1000 {
		b.Events = b.Events[len(b.Events)-1000:]
	}
}
func snapshot(a Account, id, due, issued string) Bill {
	return Bill{ID: id, Customer: a.ID, Name: a.Name, Plan: a.Offer.Name, Due: due, Period: due[:7], Issued: issued, Amount: a.Offer.Price, Sales: a.Sales, Commission: a.Commission}
}
func (b *Book) capture() {
	seen := map[string]bool{}
	for _, v := range b.Bills {
		seen[v.ID] = true
	}
	for _, a := range b.Accounts {
		if a.Invoice == "" || seen[a.Invoice] || len(a.Due) != 10 {
			continue
		}
		v := snapshot(a, a.Invoice, a.Due, a.Created)
		v.Paid = a.Paid
		if v.Paid != "" {
			v.Method = "Sebelumnya"
		}
		b.Bills = append(b.Bills, v)
		seen[v.ID] = true
	}
}
func migrateBook() error {
	b, e := readBook()
	if e != nil {
		return e
	}
	if b.Schema > 1 {
		return invalidFinance
	}
	if b.Schema == 1 {
		return nil
	}
	if data, err := os.ReadFile(bookFile); err == nil {
		name := fmt.Sprintf("%s.pre370-%x.bak", bookFile, sha256.Sum256(data))
		if e = os.WriteFile(name, data, 0600); e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	b.capture()
	b.Schema = 1
	return writeBook(b)
}
func cycleDue(first, period string) (string, error) {
	d, e := time.ParseInLocation(dayLayout, first, wib)
	if e != nil {
		return "", invalidFinance
	}
	m, e := time.ParseInLocation("2006-01", period, wib)
	if e != nil || period < first[:7] {
		return "", invalidFinance
	}
	return m.AddDate(0, 0, min(d.Day(), m.AddDate(0, 1, -1).Day())-1).Format(dayLayout), nil
}
func (b *Book) generate(now time.Time, period, customer string) int {
	existing := map[string]bool{}
	for _, v := range b.Bills {
		if v.Period == period {
			existing[v.Customer] = true
		}
	}
	n := 0
	for _, a := range b.Accounts {
		if a.Status != "Terdaftar" || existing[a.ID] || a.Offer.Price <= 0 {
			continue
		}
		if customer != "" {
			if a.ID != customer {
				continue
			}
		} else if !a.Monthly || period < a.StartMonth {
			continue
		}
		due, e := cycleDue(a.Due, period)
		if e != nil {
			continue
		}
		// The first cycle is always the v3.6-compatible invoice.
		if a.Invoice == "" {
			continue
		}
		v := snapshot(a, "LP-"+strings.ReplaceAll(period, "-", "")+"-"+key()[:12], due, stamp(now))
		b.Bills = append(b.Bills, v)
		n++
	}
	if n > 0 {
		b.logEntry(now, "Terbit "+fmt.Sprint(n)+" tagihan", period)
	}
	return n
}
func (b *Book) subscriber(id string) *Account {
	for i := range b.Accounts {
		if b.Accounts[i].ID == id {
			return &b.Accounts[i]
		}
	}
	return nil
}
func (b *Book) overdue(a Account, now time.Time) bool {
	for _, v := range b.Bills {
		if v.Customer != a.ID || v.Paid != "" {
			continue
		}
		d, e := time.ParseInLocation(dayLayout, v.Due, wib)
		if e == nil && !now.Before(d.AddDate(0, 0, 1+a.Grace)) {
			return true
		}
	}
	return false
}
func (b *Book) transact(q FinanceRequest, now time.Time) (string, error) {
	at := stamp(now)
	a := b.subscriber(q.ID)
	switch q.Action {
	case "plan":
		if a == nil || a.Revision != q.Revision {
			return "", invalidFinance
		}
		for _, p := range b.Offers {
			if p.ID != q.Reference {
				continue
			}
			if e := switchPackage(*a, p); e != nil {
				return "", e
			}
			b.logEntry(now, "Paket "+a.Offer.Name+" → "+p.Name, a.Username)
			a.PlanID = p.ID
			a.Offer = p
			a.Revision++
			a.Updated = at
			return "", nil
		}
		return "", invalidFinance
	case "recover":
		if a == nil || !a.AutoCut || a.External || a.Revision != q.Revision {
			return "", invalidFinance
		}
		if a.Held || a.Pending != "" {
			if e := adjustAccess(*a, false); e != nil {
				return "", e
			}
		}
		a.Held = false
		a.AutoCut = false
		a.Pending = ""
		a.LastError = ""
		a.Revision++
		b.logEntry(now, "Pulihkan dan hentikan isolir otomatis", a.Username)
	case "notify":
		if a == nil || a.Status != "Terdaftar" || q.Monthly && (!a.Consent || !gatewayConfig().ready()) {
			return "", errors.New("Butuh persetujuan pelanggan dan konfigurasi GOWA")
		}
		a.Notify = q.Monthly
		a.NotifyFrom = stamp(now)
		b.logEntry(now, fmt.Sprintf("Notifikasi %t", a.Notify), a.Username)
	case "schedule":
		if a == nil || a.Revision != q.Revision || a.Status != "Terdaftar" || a.Invoice == "" || q.Grace < 0 || q.Grace > 90 {
			return "", invalidFinance
		}
		if q.AutoCut && (a.External || a.Isolated || a.Offer.POP == "" || currentTargets()[a.Offer.POP].NAS == "" || !q.Monthly) {
			return "", errors.New("Hubungkan POP dan aktifkan bulanan. Lepas isolir manual dahulu.")
		}
		r := currentTargets()[a.Offer.Router]
		if q.AutoCut && r.Auto && containsUser(r.AutoUsers, a.Username) {
			return "", errors.New("Kebijakan lama masih mengelola akun ini")
		}
		if !q.AutoCut && (a.Held || a.Pending != "") {
			return "", errors.New("Selesaikan tunggakan dan pemulihan akses sebelum menonaktifkan")
		}
		if q.Monthly && !a.Monthly {
			a.StartMonth = now.Format("2006-01")
		}
		a.Monthly = q.Monthly
		a.AutoCut = q.AutoCut
		a.Grace = q.Grace
		a.Revision++
		if a.Monthly {
			b.generate(now, now.Format("2006-01"), a.ID)
		}
		b.logEntry(now, fmt.Sprintf("Bulanan %t · isolir %t · %d hari", a.Monthly, a.AutoCut, a.Grace), a.Username)
	case "generate":
		if q.Period != now.Format("2006-01") && q.Period != time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, wib).Format("2006-01") {
			return "", invalidFinance
		}
		n := b.generate(now, q.Period, "")
		return fmt.Sprintf("%d tagihan baru", n), nil
	case "pay", "settle":
		for i := range b.Bills {
			v := &b.Bills[i]
			if v.ID != q.ID {
				continue
			}
			if q.Action == "settle" {
				if v.Paid == "" || v.Settled != "" || v.Commission <= 0 || v.Sales == "" || q.Amount != v.Commission {
					return "", invalidFinance
				}
				v.Settled = at
				b.logEntry(now, "Komisi dibayar", v.ID)
				return "", nil
			}
			a = b.subscriber(v.Customer)
			if v.PayStatus == "pending" {
				return "", errors.New("QRIS masih aktif. Tunggu hasil verifikasi Midtrans.")
			}
			ref := strings.TrimSpace(q.Reference)
			if a == nil || q.Amount != v.Amount || v.Paid != "" || len(ref) > 80 || strings.ContainsAny(ref, "\n\r\x00") {
				return "", invalidFinance
			}
			switch q.Method {
			case "Tunai":
			case "Transfer", "QRIS":
				if ref == "" {
					return "", errors.New("Isi nomor referensi pembayaran")
				}
				for _, old := range b.Bills {
					if old.Method == q.Method && strings.EqualFold(old.Reference, ref) {
						return "", errors.New("Nomor referensi sudah digunakan")
					}
				}
			default:
				return "", invalidFinance
			}
			v.Paid = at
			v.Reference = ref
			v.Method = q.Method
			if v.ID == a.Invoice {
				a.Paid = at
			}
			a.Updated = at
			a.Revision++
			b.logEntry(now, "Lunas "+q.Method, v.ID)
			return "", nil
		}
		return "", invalidFinance
	case "portal", "revoke":
		if a == nil || a.Status != "Terdaftar" {
			return "", invalidFinance
		}
		token := ""
		a.AccessHash = ""
		a.AccessUntil = ""
		if q.Action == "portal" {
			token = key()
			a.AccessHash = digestToken(token)
			a.AccessUntil = stamp(now.AddDate(0, 0, 30))
		}
		b.logEntry(now, q.Action, a.Username)
		return token, nil
	case "ticket", "asset":
		return "", b.operations(q, now)
	default:
		return "", invalidFinance
	}
	return "", nil
}
func financeAPI(w http.ResponseWriter, q FinanceRequest, qr bool) {
	if !bookLock.TryLock() {
		http.Error(w, "Data sedang diperbarui. Coba lagi.", 409)
		return
	}
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		http.Error(w, "Gagal membaca data", 500)
		return
	}
	now := localNow()
	result := ""
	if qr {
		result, e = b.qris(q, now)
	} else if q.Action != "list" {
		result, e = b.transact(q, now)
	}
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	if q.Action != "list" && q.Action != "preview" && writeBook(b) != nil {
		http.Error(w, "Gagal menyimpan data", 500)
		return
	}
	for i := range b.Accounts {
		b.Accounts[i].AccessHash = ""
	}
	json.NewEncoder(w).Encode(struct {
		Book
		Today, Result string
	}{b, now.Format(dayLayout), result})
}

var adjustAccess = changeAccess

func monthlyTick(now time.Time) {
	if !bookLock.TryLock() {
		return
	}
	b, e := readBook()
	if e != nil {
		bookLock.Unlock()
		return
	}
	dirty := false
	// Recover missed months after a restart, never back-bill dates before opt-in.
	first := now.Format("2006-01")
	for _, a := range b.Accounts {
		if a.Monthly && a.StartMonth != "" && a.StartMonth < first {
			first = a.StartMonth
		}
	}
	if start, err := time.ParseInLocation("2006-01", first, wib); err == nil {
		for m := start; !m.After(now); m = m.AddDate(0, 1, 0) {
			if b.generate(now, m.Format("2006-01"), "") > 0 {
				dirty = true
			}
		}
	}
	var ids []string
	for _, a := range b.Accounts {
		if a.AutoCut && (a.Pending != "" || b.overdue(a, now) != a.Held) {
			ids = append(ids, a.ID)
		}
	}
	if dirty && writeBook(b) != nil {
		bookLock.Unlock()
		return
	}
	bookLock.Unlock()
	for _, id := range ids {
		reconcile(id, now)
	}
}
func reconcile(id string, now time.Time) {
	bookLock.Lock()
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		return
	}
	a := b.subscriber(id)
	if a == nil || a.External || !a.AutoCut || a.Isolated || a.Status != "Terdaftar" {
		return
	}
	want := b.overdue(*a, now)
	if want == a.Held && a.Pending == "" {
		return
	}
	oldPending := a.Pending
	a.Pending = "Pulihkan"
	if want {
		a.Pending = "Isolir"
	}
	if a.Pending != oldPending && writeBook(b) != nil {
		return
	}
	if e = adjustAccess(*a, want); e != nil {
		if a.LastError == e.Error() {
			return
		}
		a.LastError = e.Error()
		b.logEntry(now, a.Pending+" tertunda", a.Username)
	} else {
		b.logEntry(now, a.Pending+" berhasil", a.Username)
		a.Held = want
		if want {
			a.CutAt = stamp(now)
		}
		a.Pending = ""
		a.LastError = ""
		a.Revision++
	}
	_ = writeBook(b)
}
func monthlyLoop() {
	for {
		monthlyTick(localNow())
		time.Sleep(time.Minute)
	}
}

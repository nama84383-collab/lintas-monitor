package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Offer struct {
	POP, Pool                                                                                                  string
	Up, Down, BurstUp, BurstDown, ThresholdUp, ThresholdDown, SecondsUp, SecondsDown, Priority, MinUp, MinDown int
	ID, Name, Profile, Mode, Router                                                                            string
	Price                                                                                                      int64
	Disabled                                                                                                   bool
}
type Subscriber struct {
	ID, Name, Phone, Email, Address, Username, IP, PlanID, Due, POP, OLT, PON, ODP, Port, Serial, Sales, Note string
	Commission                                                                                                int64
	Consent                                                                                                   bool
}
type Account struct {
	External                                                    bool
	Notify                                                      bool
	NotifyFrom, CutAt                                           string
	Monthly, AutoCut, Held                                      bool
	Grace                                                       int
	StartMonth, Pending, LastError, AccessHash, AccessUntil, QR string
	Isolated                                                    bool
	Subscriber
	Offer                                   Offer
	Status, Invoice, Paid, Created, Updated string
	Revision                                int
}
type Book struct {
	Coordinates map[string]Point
	Fibers      []Fiber
	Bindings    map[string]Binding
	Outbox      []Broadcast
	Alarms      []Alarm
	Notices     []Notice
	Schema      int
	Bills       []Bill
	Tickets     []Ticket
	Assets      []AssetRecord
	Events      []Audit
	Offers      []Offer
	Accounts    []Account
}
type Order struct {
	Action   string
	Offer    Offer
	Customer Subscriber
	Revision int
	Secret   string
}

var bookLock sync.Mutex
var bookFile = "customers.json"
var userPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.@+-]{0,62}$")
var phonePattern = regexp.MustCompile("^628[0-9]{7,12}$")
var idPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{8,64}$")
var wib = time.FixedZone("WIB", 7*3600)

func readBook() (Book, error) {
	b := Book{Offers: []Offer{}, Accounts: []Account{}}
	data, e := stateRead("book", bookFile)
	if errors.Is(e, os.ErrNotExist) {
		return b, nil
	}
	if e != nil || json.Unmarshal(data, &b) != nil || b.Accounts == nil || b.Offers == nil {
		return b, errors.New("Data pelanggan tidak terbaca. Periksa cadangan.")
	}
	return b, nil
}
func writeBook(b Book) error {
	if billingDB != nil {
		return stateSave("book", b)
	}
	f, e := os.CreateTemp(filepath.Dir(bookFile), ".customers-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(b)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), bookFile)
}
func customerAPI(w http.ResponseWriter, r *http.Request, q Order, sales string) {
	if r.Method != "POST" {
		http.Error(w, "Gunakan POST", 405)
		return
	}
	if !bookLock.TryLock() {
		http.Error(w, "Penyimpanan sedang dipakai. Coba lagi.", 409)
		return
	}
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	if sales != "" {
		if !salesAllowed(b, q, sales) {
			http.Error(w, "Akses terbatas", 403)
			return
		}
		q.Customer.Sales = sales
		q.Customer.Commission = 0
	}
	if q.Action == "paid" && b.Schema >= 1 {
		http.Error(w, "Gunakan menu Pembayaran untuk memilih metode", 400)
		return
	}
	if q.Action == "monitor" {
		json.NewEncoder(w).Encode(monitor(b))
		return
	}
	if q.Action != "list" {
		if e = b.apply(q); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		b.capture()
		if e = writeBook(b); e != nil {
			http.Error(w, "Gagal menyimpan. Periksa ruang disk dan muat ulang.", 500)
			return
		}
	}
	if sales != "" {
		own := []Account{}
		for _, a := range b.Accounts {
			if a.Sales == sales {
				own = append(own, a)
			}
		}
		b.Accounts = own
	}
	b.Coordinates = nil
	b.Bindings = nil
	b.Fibers = nil
	b.Outbox = nil
	b.Alarms = nil
	b.Notices = nil
	b.Tickets = nil
	b.Events = nil
	b.Assets = nil
	for i := range b.Accounts {
		b.Accounts[i].AccessHash = ""
	}
	if sales != "" {
		b.Bills = nil
	}
	pops := map[string]POP{}
	if sales == "" {
		for id, t := range currentTargets() {
			if t.NAS != "" {
				pops[id] = t.POP
			}
		}
	}
	json.NewEncoder(w).Encode(struct {
		Book
		POPs map[string]POP
	}{b, pops})
}
func (b *Book) apply(q Order) error {
	if q.Action == "offer" {
		o := q.Offer
		o.Name = strings.TrimSpace(o.Name)
		o.Profile = strings.TrimSpace(o.Profile)
		if o.POP != "" {
			if e := o.prepare(); e != nil {
				return e
			}
		} else {
			o.Pool = ""
		}
		if o.Name == "" || len(o.Name) > 80 || o.Profile == "" || len(o.Profile) > 64 || strings.ContainsAny(o.Profile, "\r\n\x00") || o.Price <= 0 || o.Price > 1000000000 || (o.Mode != "lokal" && o.Mode != "radius") || o.Router == "" {
			return errors.New("Lengkapi paket, harga, server dan profil")
		}
		for _, v := range b.Offers {
			if strings.EqualFold(v.Name, o.Name) {
				return errors.New("Nama paket sudah ada")
			}
		}
		if o.POP != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			if e := o.syncPlan(ctx); e != nil {
				return e
			}
		}
		o.ID = key()
		o.Disabled = false
		b.Offers = append(b.Offers, o)
		return nil
	}
	if q.Action == "toggle" {
		for i, o := range b.Offers {
			if o.ID == q.Offer.ID {
				b.Offers[i].Disabled = q.Offer.Disabled
				return nil
			}
		}
		return errors.New("Paket tidak ditemukan")
	}
	c := q.Customer
	if !idPattern.MatchString(c.ID) {
		return errors.New("ID pelanggan tidak valid")
	}
	i := -1
	var a Account
	for j, v := range b.Accounts {
		if c.ID == v.ID {
			i = j
			a = v
			break
		}
	}
	if q.Revision != a.Revision {
		return errors.New("Data berubah. Muat ulang sebelum melanjutkan")
	}
	now := time.Now().In(wib).Format(time.RFC3339)
	switch q.Action {
	case "isolate", "restore":
		if i < 0 {
			return badPOP
		}
		if a.External || a.Held || a.Pending != "" || a.AutoCut {
			return errors.New("Periksa isolir otomatis di menu Billing dahulu")
		}
		want := q.Action == "isolate"
		if e := changeAccess(a, want); e != nil {
			return e
		}
		a.Isolated = want
	case "draft", "submit", "activate", "invoice":
		if a.Status == "Terdaftar" || a.Status == "Diperiksa" {
			return errors.New("Data aktivasi terkunci")
		}
		c.Name = strings.TrimSpace(c.Name)
		c.ODP = strings.TrimSpace(c.ODP)
		c.Serial = strings.TrimSpace(c.Serial)
		c.Port = strings.TrimSpace(c.Port)
		c.POP = strings.TrimSpace(c.POP)
		if c.Port != "" && c.ODP == "" {
			return errors.New("Lengkapi nama ODP untuk port ini")
		}
		c.Username = strings.TrimSpace(c.Username)
		c.Phone = strings.NewReplacer(" ", "", "-", "", "+", "").Replace(c.Phone)
		if strings.HasPrefix(c.Phone, "0") {
			c.Phone = "62" + c.Phone[1:]
		}
		if c.Name == "" || len(c.Name) > 100 || !phonePattern.MatchString(c.Phone) {
			return errors.New("Isi nama dan nomor HP Indonesia yang valid")
		}
		if c.Username != "" && !userPattern.MatchString(c.Username) {
			return errors.New("Username PPPoE tidak valid")
		}
		if c.IP != "" {
			ip, e := netip.ParseAddr(c.IP)
			if e != nil || !ip.Is4() || !ip.IsGlobalUnicast() {
				return errors.New("IP statis IPv4 tidak valid")
			}
		}
		if c.Due != "" {
			if _, e := time.Parse("2006-01-02", c.Due); e != nil {
				return errors.New("Tanggal tidak valid")
			}
		}
		var o Offer
		for _, p := range b.Offers {
			if p.ID == c.PlanID && !p.Disabled {
				o = p
			}
		}
		if (q.Action != "draft" || c.PlanID != "") && o.ID == "" {
			return errors.New("Pilih paket aktif")
		}
		if o.POP != "" {
			c.POP = o.POP
			if c.Username == "" {
				c.Username = "lp" + c.Phone
			}
			if c.IP != "" {
				ip, _ := netip.ParseAddr(c.IP)
				t := currentTargets()[o.POP]
				x, y, ok := bounds(t.Ranges)
				if !ok || !ip.Less(x) && !y.Less(ip) || c.IP == t.Gateway || c.IP == t.NAS || c.IP == "172.16.50.6" {
					return errors.New("Gunakan IP statis di luar pool, gateway, NAS dan STB")
				}
			}
		}
		if c.Commission < 0 || c.Commission > o.Price {
			return errors.New("Komisi melebihi harga paket")
		}
		if q.Action != "draft" && (c.Username == "" || strings.TrimSpace(c.Address) == "" || c.Due == "") {
			return errors.New("Lengkapi alamat, username dan jatuh tempo")
		}
		for _, v := range b.Accounts {
			if v.ID == c.ID {
				continue
			}
			if c.Username != "" && strings.EqualFold(c.Username, v.Username) {
				return errors.New("Username PPPoE sudah terpakai")
			}
			if c.Serial != "" && strings.EqualFold(c.Serial, v.Serial) {
				return errors.New("Serial ONU sudah terpakai")
			}
			if c.IP != "" && c.IP == v.IP && o.Router == v.Offer.Router {
				return errors.New("IP sudah terpakai")
			}
			if c.ODP != "" && c.Port != "" && strings.EqualFold(c.POP, v.POP) && strings.EqualFold(c.ODP, v.ODP) && c.Port == v.Port {
				return errors.New("Port ODP sudah terpakai")
			}
		}
		if i < 0 {
			a.Created = now
		}
		a.Subscriber = c
		a.Offer = o
		a.Status = "Draf"
		if q.Action == "submit" {
			a.Status = "Pengajuan"
		}
		if q.Action == "invoice" || q.Action == "activate" {
			if len(q.Secret) < 8 || len(q.Secret) > 64 || strings.ContainsAny(q.Secret, "\r\n\x00") {
				return errors.New("Password PPPoE harus 8–64 byte")
			}
			if !configured(o) {
				return errors.New("Server aktivasi belum disiapkan. Simpan sebagai pengajuan.")
			}
			a.Status = "Diperiksa"
			a.Updated = now
			a.Revision++
			if i < 0 {
				i = len(b.Accounts)
				b.Accounts = append(b.Accounts, a)
			} else {
				b.Accounts[i] = a
			}
			if writeBook(*b) != nil {
				return errors.New("Gagal menyimpan sebelum aktivasi")
			}
			if e := provision(a, q.Secret); e != nil {
				return errors.New("Aktivasi belum terkonfirmasi. Muat ulang dan periksa server sebelum mencoba ulang.")
			}
			a.Status = "Terdaftar"
			if q.Action == "invoice" {
				a.Invoice = invoiceID(a)
			}
		}
	case "retry", "retryInvoice":
		if a.Status != "Diperiksa" || !configured(a.Offer) || len(q.Secret) < 8 || len(q.Secret) > 64 || strings.ContainsAny(q.Secret, "\r\n\x00") {
			return errors.New("Periksa status, server dan password PPPoE")
		}
		enabled := false
		for _, p := range b.Offers {
			if p.ID == a.PlanID && !p.Disabled {
				enabled = true
			}
		}
		if !enabled {
			return errors.New("Paket dinonaktifkan")
		}
		if provision(a, q.Secret) != nil {
			return errors.New("Belum terkonfirmasi. Periksa username dan koneksi server.")
		}
		a.Status = "Terdaftar"
		if q.Action == "retryInvoice" {
			a.Invoice = invoiceID(a)
		}
	case "bill":
		if a.Status != "Terdaftar" || a.Invoice != "" {
			return errors.New("Invoice tidak dapat dibuat")
		}
		a.Invoice = invoiceID(a)
	case "paid":
		if a.Invoice == "" || a.Paid != "" {
			return errors.New("Periksa invoice")
		}
		a.Paid = now
	case "discard":
		if i < 0 || a.Status != "Draf" && a.Status != "Pengajuan" {
			return errors.New("Hanya draf atau pengajuan yang bisa dihapus")
		}
		b.Accounts = append(b.Accounts[:i], b.Accounts[i+1:]...)
		return nil
	default:
		return errors.New("Aksi tidak dikenal")
	}
	a.Updated = now
	a.Revision++
	if i < 0 {
		b.Accounts = append(b.Accounts, a)
	} else {
		b.Accounts[i] = a
	}
	return nil
}
func invoiceID(a Account) string {
	return fmt.Sprintf("LP-%s-%s", time.Now().In(wib).Format("200601"), key()[:12])
}

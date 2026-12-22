package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type Existing struct{ Source, User, Profile string }

func discovered(ctx context.Context, name string) ([]Existing, error) {
	t, ok := currentTargets()[name]
	if !ok {
		return nil, badPOP
	}
	out := []Existing{}
	if t.DSN != "" {
		db, e := radiusDB(t)
		if e != nil {
			return nil, radiusErr
		}
		defer db.Close()
		rows, e := db.QueryContext(ctx, "SELECT DISTINCT c.username,coalesce(u.groupname,'') FROM radcheck c LEFT JOIN radusergroup u ON c.username=u.username ORDER BY 1 LIMIT 1000")
		if e != nil {
			return nil, radiusErr
		}
		defer rows.Close()
		for rows.Next() {
			var user, p string
			if rows.Scan(&user, &p) != nil {
				return nil, radiusErr
			}
			if userPattern.MatchString(user) {
				out = append(out, Existing{name, user, p})
			}
		}
		if rows.Err() != nil {
			return nil, radiusErr
		}
	} else {
		var rows []row
		if t.call(ctx, "GET", "ppp/secret?.proplist=name,service,profile,disabled", nil, &rows) != nil {
			return nil, badPOP
		}
		for _, v := range rows {
			if (v["service"] == "pppoe" || v["service"] == "any") && v["disabled"] == "false" && userPattern.MatchString(v["name"]) {
				out = append(out, Existing{name, v["name"], v["profile"]})
			}
		}
	}
	return out, nil
}
func importAPI(w http.ResponseWriter, q Order) {
	if q.Action == "sources" {
		sources := map[string]string{}
		for name, t := range currentTargets() {
			if t.DSN != "" {
				sources[name] = "FreeRADIUS"
			} else if t.NAS != "" {
				sources[name] = "MikroTik"
			}
		}
		json.NewEncoder(w).Encode(sources)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, e := discovered(ctx, q.Offer.Router)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	bookLock.Lock()
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		http.Error(w, "Periksa data pelanggan", 500)
		return
	}
	existing := map[string]bool{}
	for _, a := range b.Accounts {
		existing[strings.ToLower(a.Username)] = true
	}
	choices := []Existing{}
	for _, v := range rows {
		if !existing[strings.ToLower(v.User)] {
			choices = append(choices, v)
		}
	}
	if q.Action == "preview" {
		json.NewEncoder(w).Encode(choices)
		return
	}
	if q.Action != "import" {
		http.Error(w, "Aksi tidak dikenal", 400)
		return
	}
	for _, v := range choices {
		if v.User != q.Customer.Username {
			continue
		}
		if e = b.attach(v, q.Customer); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if writeBook(b) != nil {
			http.Error(w, "Tidak dapat menyimpan", 500)
			return
		}
		json.NewEncoder(w).Encode(true)
		return
	}
	http.Error(w, "Akun berubah atau sudah diimpor", 409)
}
func (b *Book) attach(v Existing, c Subscriber) error {
	t := currentTargets()[v.Source]
	for _, p := range b.Offers {
		if p.ID != c.PlanID || p.Disabled || p.Router != v.Source || p.Mode == "radius" && t.DSN == "" || p.Mode == "lokal" && t.NAS == "" {
			continue
		}
		c.ID = key()
		c.Username = v.User
		c.POP = p.POP
		if e := b.apply(Order{Action: "submit", Customer: c}); e != nil {
			return e
		}
		a := &b.Accounts[len(b.Accounts)-1]
		a.Status = "Terdaftar"
		a.External = true
		a.Invoice = invoiceID(*a)
		b.capture()
		b.logEntry(localNow(), "Impor billing "+v.Source, v.User)
		return nil
	}
	return errors.New("Pilih paket dengan server dan metode autentikasi yang sesuai")
}

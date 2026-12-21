package main

import (
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"os"
	"strings"
	"time"
)

type Staff struct{ Name, Role, Hash string }

var staffFile = "staff.json"

func readStaff() (map[string]Staff, error) {
	m := map[string]Staff{}
	buf, e := os.ReadFile(staffFile)
	if os.IsNotExist(e) {
		return m, nil
	}
	if e != nil || json.Unmarshal(buf, &m) != nil || m == nil {
		return nil, invalidFinance
	}
	return m, nil
}

// Invoked with the session mutex held. Only the administrator can manage staff.
func staffAPI(w http.ResponseWriter, q FinanceRequest) {
	m, e := readStaff()
	if e != nil {
		http.Error(w, "Periksa staff.json", 500)
		return
	}
	name := strings.TrimSpace(q.ID)
	if q.Action != "list" {
		var legacy map[string]string
		json.Unmarshal([]byte(os.Getenv("LP_SALES")), &legacy)
		if !userPattern.MatchString(name) || strings.EqualFold(name, "admin") || legacy[name] != "" {
			http.Error(w, "Nama dicadangkan atau tidak valid", 400)
			return
		}
		switch q.Action {
		case "create":
			if _, exists := m[name]; exists || len(q.Token) < 12 || len(q.Token) > 72 || q.Method != "noc" && q.Method != "teknisi" && q.Method != "sales" {
				http.Error(w, "Gunakan nama baru dan password 12–72 byte", 400)
				return
			}
			h, e := bcrypt.GenerateFromPassword([]byte(q.Token), 10)
			if e != nil {
				http.Error(w, "Gagal menyimpan", 500)
				return
			}
			m[name] = Staff{name, q.Method, string(h)}
		case "remove":
			delete(m, name)
		default:
			http.Error(w, "Aksi tidak dikenal", 400)
			return
		}
		if atomicJSON(staffFile, m) != nil {
			http.Error(w, "Gagal menyimpan staf", 500)
			return
		}
		for k, s := range salesSessions {
			if s.Name == name {
				delete(salesSessions, k)
			}
		}
	}
	for k, s := range m {
		s.Hash = ""
		m[k] = s
	}
	json.NewEncoder(w).Encode(m)
}
func staffTickets(w http.ResponseWriter, q FinanceRequest, s salesSession) {
	if !bookLock.TryLock() {
		http.Error(w, "Sedang sibuk", 409)
		return
	}
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		http.Error(w, "Gagal membaca tiket", 500)
		return
	}
	if q.Action != "list" {
		if q.Action != "ticket" {
			http.Error(w, "Terbatas", 403)
			return
		}
		if s.Role == "teknisi" {
			found := false
			for _, v := range b.Tickets {
				if v.ID == q.Ticket.ID && v.Tech == s.Name && q.Ticket.Revision == v.Revision {
					v.State = q.Ticket.State
					v.Note = q.Ticket.Note
					q.Ticket = v
					found = true
					break
				}
			}
			if !found {
				http.Error(w, "Tiket tidak tersedia", 409)
				return
			}
		}
		if b.operations(q, localNow()) != nil {
			http.Error(w, "Periksa tiket dan muat ulang", 400)
			return
		}
		b.logEntry(localNow(), "Pembaruan oleh "+s.Name, q.Ticket.ID)
		if writeBook(b) != nil {
			http.Error(w, "Gagal menyimpan", 500)
			return
		}
	}
	list := []Ticket{}
	ids := map[string]bool{}
	for _, t := range b.Tickets {
		if s.Role == "noc" || t.Tech == s.Name {
			list = append(list, t)
			ids[t.Customer] = true
		}
	}
	people := []map[string]string{}
	for _, a := range b.Accounts {
		if s.Role == "noc" || ids[a.ID] {
			people = append(people, map[string]string{"ID": a.ID, "Name": a.Name, "Username": a.Username, "Address": a.Address, "Phone": a.Phone, "ODP": a.ODP})
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"Tickets": list, "Accounts": people, "Today": time.Now().In(wib).Format(dayLayout)})
}

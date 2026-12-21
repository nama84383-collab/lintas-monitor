package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (b *Book) operations(q FinanceRequest, now time.Time) error {
	if q.Action == "ticket" {
		v := q.Ticket
		v.Title = strings.TrimSpace(v.Title)
		if v.Title == "" || len(v.Title) > 128 || len(v.Tech) > 64 || len(v.Note) > 512 || v.Customer != "" && b.subscriber(v.Customer) == nil {
			return invalidFinance
		}
		v.Updated = stamp(now)
		if v.ID == "" {
			v.ID = key()[:12]
			v.Created = v.Updated
			v.State = "Baru"
			v.Revision = 1
			b.Tickets = append(b.Tickets, v)
		} else {
			if !slices.Contains([]string{"Baru", "Dikerjakan", "Menunggu", "Selesai"}, v.State) {
				return invalidFinance
			}
			for i, t := range b.Tickets {
				if t.ID == v.ID && t.Revision == v.Revision {
					v.Created = t.Created
					v.Customer = t.Customer
					v.Revision++
					b.Tickets[i] = v
					b.logEntry(now, "Tiket "+v.State, v.ID+" · "+v.Tech)
					return nil
				}
			}
			return invalidFinance
		}
		b.logEntry(now, "Buat tiket", v.ID)
		return nil
	}
	v := q.Asset
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || len(v.Name) > 64 || len(v.Location) > 128 || v.Capacity < 0 || v.Capacity > 65535 || !slices.Contains([]string{"POP", "OLT", "PON", "OTB", "ODP", "VLAN", "Subnet", "IP"}, v.Kind) {
		return invalidFinance
	}
	switch v.Kind {
	case "VLAN":
		if v.Capacity < 1 || v.Capacity > 4094 {
			return invalidFinance
		}
	case "IP":
		ip, e := netip.ParseAddr(v.IP)
		if e != nil {
			return invalidFinance
		}
		v.IP = ip.String()
	case "Subnet":
		prefix, e := netip.ParsePrefix(v.IP)
		if e != nil {
			return invalidFinance
		}
		v.IP = prefix.Masked().String()
	default:
		v.IP = ""
	}
	if v.Kind == "VLAN" {
		v.IP = ""
	}
	parent := v.Parent == ""
	for _, old := range b.Assets {
		if v.Parent == old.ID {
			parent = true
		}
		if old.Kind == v.Kind && (strings.EqualFold(old.Name, v.Name) && old.Parent == v.Parent || v.Kind == "IP" && old.IP == v.IP || v.Kind == "Subnet" && old.IP == v.IP || v.Kind == "VLAN" && v.Parent == old.Parent && v.Capacity == old.Capacity) {
			return errors.New("Nama, alamat atau VLAN sudah tercatat")
		}
	}
	if !parent {
		return invalidFinance
	}
	v.ID = key()[:12]
	b.Assets = append(b.Assets, v)
	b.logEntry(now, "Inventaris "+v.Kind, v.Name)
	return nil
}
func digestToken(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func qrPath(id string) string     { return filepath.Join(filepath.Dir(bookFile), "qris-"+id+".png") }
func imageData(id string) string {
	if !idPattern.MatchString(id) {
		return ""
	}
	data, e := os.ReadFile(qrPath(id))
	if e != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
func (b *Book) qris(q FinanceRequest, now time.Time) (string, error) {
	a := b.subscriber(q.ID)
	if a == nil || a.Status != "Terdaftar" {
		return "", invalidFinance
	}
	switch q.Action {
	case "preview":
		return imageData(a.QR), nil
	case "removeQR":
		a.QR = ""
	case "uploadQR":
		data, e := base64.StdEncoding.DecodeString(q.Image)
		if e != nil || len(data) > 250000 {
			return "", invalidFinance
		}
		c, format, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || (format != "png" && format != "jpeg") || c.Width > 1600 || c.Height > 1600 {
			return "", errors.New("Gunakan PNG/JPEG hingga 1600 piksel dan 250 KB")
		}
		im, _, e := image.Decode(bytes.NewReader(data))
		if e != nil {
			return "", invalidFinance
		}
		var buf bytes.Buffer
		if png.Encode(&buf, im) != nil || buf.Len() > 1500000 {
			return "", invalidFinance
		}
		a.QR = key()
		if os.WriteFile(qrPath(a.QR), buf.Bytes(), 0600) != nil {
			return "", errors.New("Gagal menyimpan QRIS")
		}
	default:
		return "", invalidFinance
	}
	b.logEntry(now, q.Action, a.Username)
	return "", nil
}
func customerView(w http.ResponseWriter, token string) {
	if len(token) == 48 && bookLock.TryLock() {
		defer bookLock.Unlock()
		b, e := readBook()
		if e == nil {
			hash := digestToken(token)
			for _, a := range b.Accounts {
				if a.AccessHash != hash {
					continue
				}
				exp, e := time.Parse(time.RFC3339, a.AccessUntil)
				if e != nil || !time.Now().Before(exp) {
					break
				}
				type item struct {
					ID, Plan, Due, Paid string
					Amount              int64
				}
				list := []item{}
				for _, v := range b.Bills {
					if v.Customer == a.ID {
						list = append(list, item{v.ID, v.Plan, v.Due, v.Paid, v.Amount})
					}
				}
				json.NewEncoder(w).Encode(map[string]any{"Bills": list, "Name": a.Name, "QR": imageData(a.QR), "Held": a.Held || a.Isolated})
				return
			}
		}
	}
	http.Error(w, "Tautan kedaluwarsa, telah dicabut atau layanan sedang sibuk", 404)
}

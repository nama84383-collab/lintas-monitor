package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

type Notice struct{ ID, Customer, Kind, At, Status string }
type gateway struct{ base, user, password, device string }

func gatewayConfig() gateway {
	return gateway{"http://127.0.0.1:3000", os.Getenv("LP_GOWA_USER"), os.Getenv("LP_GOWA_PASSWORD"), os.Getenv("LP_GOWA_DEVICE")}
}
func (g gateway) ready() bool {
	return g.user != "" && g.password != "" && userPattern.MatchString(g.device)
}

var qrURL = regexp.MustCompile(`^/statics/qrcode/[A-Za-z0-9_-]+\.png$`)
var noGateway = errors.New("Periksa GOWA lokal, akun, ID perangkat atau status sesi WhatsApp")

func (g gateway) call(ctx context.Context, method, path string, body any) ([]byte, error) {
	if !g.ready() {
		return nil, noGateway
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	r, e := http.NewRequestWithContext(ctx, method, g.base+path, bytes.NewReader(data))
	if e != nil {
		return nil, noGateway
	}
	r.SetBasicAuth(g.user, g.password)
	r.Header.Set("X-Device-Id", g.device)
	r.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return noGateway }}
	res, e := client.Do(r)
	if e != nil {
		return nil, noGateway
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, noGateway
	}
	v, e := io.ReadAll(io.LimitReader(res.Body, 256001))
	if e != nil || len(v) > 256000 {
		return nil, noGateway
	}
	return v, nil
}
func (g gateway) info(mode string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !g.ready() {
		return "Belum dikonfigurasi. Lihat DEPLOY-370.md untuk GOWA lokal.", nil
	}
	if mode == "register" {
		_, e := g.call(ctx, "POST", "/devices", row{"device_id": g.device})
		return "Perangkat dibuat. Pilih Scan QR.", e
	}
	route := "/app/status"
	if mode == "qr" {
		route = "/app/login"
	}
	raw, e := g.call(ctx, "GET", route, nil)
	var resp struct {
		Results struct {
			QR        string `json:"qr_link"`
			Connected bool   `json:"is_connected"`
			Logged    bool   `json:"is_logged_in"`
		}
	}
	if e != nil || json.Unmarshal(raw, &resp) != nil {
		return "", noGateway
	}
	if mode != "qr" {
		if resp.Results.Connected && resp.Results.Logged {
			return "Terhubung · " + g.device, nil
		}
		return "Belum terhubung", nil
	}
	u, e := url.Parse(resp.Results.QR)
	if e != nil || !qrURL.MatchString(u.Path) {
		return "", noGateway
	}
	img, e := g.call(ctx, "GET", u.Path, nil)
	if e != nil || http.DetectContentType(img) != "image/png" {
		return "", noGateway
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(img), nil
}
func (b *Book) nextNotice(now time.Time) (Notice, row) {
	sent := map[string]bool{}
	for _, n := range b.Notices {
		sent[n.ID] = true
	}
	for _, v := range b.Bills {
		a := b.subscriber(v.Customer)
		if a == nil || !a.Consent || !a.Notify || a.Status != "Terdaftar" || !phonePattern.MatchString(a.Phone) {
			continue
		}
		day, e := time.ParseInLocation(dayLayout, v.Due, wib)
		if e != nil {
			continue
		}
		kind, text := "", ""
		if v.Paid != "" {
			if v.Paid <= a.NotifyFrom || len(v.Paid) < 10 || v.Paid[:10] != now.Format(dayLayout) {
				continue
			}
			kind = "Lunas"
			text = "Pembayaran telah kami terima."
		} else {
			for _, d := range []int{7, 3, 1} {
				if day.AddDate(0, 0, -d).Format(dayLayout) == now.Format(dayLayout) {
					kind = fmt.Sprintf("H-%d", d)
					text = "Jatuh tempo " + v.Due + "."
				}
			}
			if a.Held && v.Due < now.Format(dayLayout) && a.CutAt > a.NotifyFrom && len(a.CutAt) >= 10 && a.CutAt[:10] == now.Format(dayLayout) {
				kind = "Isolir"
				text = "Layanan sementara dibatasi. Silakan hubungi admin."
			}
		}
		id := v.ID + "-" + kind
		if kind == "" || sent[id] {
			continue
		}
		return Notice{id, a.ID, kind, stamp(now), "Periksa pengiriman"}, row{"phone": a.Phone, "message": fmt.Sprintf("Halo %s, tagihan Lintas Persada %s · %s · Rp%d. %s", a.Name, v.ID, v.Period, v.Amount, text)}
	}
	return Notice{}, nil
}
func processNotice(g gateway, now time.Time) {
	if !g.ready() || now.Hour() < 8 || now.Hour() >= 20 || !bookLock.TryLock() {
		return
	}
	b, e := readBook()
	if e != nil {
		bookLock.Unlock()
		return
	}
	n, msg := b.nextNotice(now)
	if msg == nil {
		bookLock.Unlock()
		return
	}
	b.Notices = append(b.Notices, n)
	e = writeBook(b)
	bookLock.Unlock()
	if e != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, e := g.call(ctx, "POST", "/send/message", msg)
	var response struct{ Code string }
	if e != nil || json.Unmarshal(result, &response) != nil || response.Code != "SUCCESS" {
		return
	}
	bookLock.Lock()
	defer bookLock.Unlock()
	b, e = readBook()
	if e != nil {
		return
	}
	for i := range b.Notices {
		if b.Notices[i].ID == n.ID {
			b.Notices[i].Status = "Diterima gateway"
			_ = writeBook(b)
			return
		}
	}
}
func gatewayLoop() {
	g := gatewayConfig()
	if !g.ready() {
		return
	}
	for {
		processNotice(g, localNow())
		sendBroadcast(g)
		time.Sleep(30 * time.Second)
	}
}

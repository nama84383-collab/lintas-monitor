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
	"strings"
	"time"
)

type charge struct {
	Order    string `json:"order_id"`
	ID       string `json:"transaction_id"`
	Status   string `json:"transaction_status"`
	Fraud    string `json:"fraud_status"`
	Currency string `json:"currency"`
	Method   string `json:"payment_type"`
	Amount   string `json:"gross_amount"`
	Code     string `json:"status_code"`
	Actions  []struct{ Name, URL string }
}

const midtrans = "https://api.midtrans.com"

var noPayment = errors.New("QRIS belum tersedia. Periksa status tagihan atau hubungi admin.")

func paymentEnabled() bool {
	return os.Getenv("LP_MIDTRANS_SERVER_KEY") != "" && os.Getenv("LP_MIDTRANS_LIVE") == "yes"
}
func fetchService(ctx context.Context, method, addr string, body []byte, headers row, limit int64) ([]byte, int, error) {
	r, e := http.NewRequestWithContext(ctx, method, addr, bytes.NewReader(body))
	if e != nil {
		return nil, 0, noAccess
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	c := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return noAccess }}
	res, e := c.Do(r)
	if e != nil {
		return nil, 0, noAccess
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || int64(len(data)) > limit || res.StatusCode/100 != 2 {
		return nil, res.StatusCode, noAccess
	}
	return data, res.StatusCode, nil
}
func midRequest(ctx context.Context, method, path string, in any) ([]byte, error) {
	if !paymentEnabled() {
		return nil, noPayment
	}
	var data []byte
	if in != nil {
		data, _ = json.Marshal(in)
	}
	headers := row{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(os.Getenv("LP_MIDTRANS_SERVER_KEY")+":")), "Content-Type": "application/json", "Accept": "application/json"}
	if strings.HasSuffix(path, "/qr-code") {
		headers["Accept"] = "image/png"
	}
	data, status, e := fetchService(ctx, method, midtrans+path, data, headers, 400000)
	if method == "GET" && strings.HasSuffix(path, "/status") && status == 404 {
		return []byte(`{"status_code":"404"}`), nil
	}
	if e != nil {
		return nil, noPayment
	}
	return data, nil
}
func validateCharge(c charge, v Bill) bool {
	return c.ID != "" && c.Order == v.OrderID && c.Currency == "IDR" && c.Method == "qris" && (c.Amount == fmt.Sprint(v.Amount)+".00" || c.Amount == fmt.Sprint(v.Amount)) && (c.Fraud == "" || c.Fraud == "accept")
}
func (b *Book) applySettlement(c charge, now time.Time) error {
	for i := range b.Bills {
		v := &b.Bills[i]
		if v.OrderID == "" || v.OrderID != c.Order || !validateCharge(c, *v) {
			continue
		}
		if v.Paid != "" {
			return noPayment
		}
		switch c.Status {
		case "settlement":
			if c.Code != "200" {
				return noPayment
			}
			old := v.PayStatus
			v.PayStatus = "settlement"
			if _, e := b.transact(FinanceRequest{Action: "pay", ID: v.ID, Method: "QRIS", Amount: v.Amount, Reference: c.ID}, now); e != nil {
				v.PayStatus = old
				return e
			}
		case "cancel", "deny", "expire", "failure":
			v.PayStatus = c.Status
			v.PayURL = ""
		default:
			return noPayment
		}
		b.logEntry(now, "Midtrans "+c.Status, v.ID)
		return nil
	}
	return noPayment
}
func qrCharge(q FinanceRequest) (string, error) {
	if len(q.Token) != 48 || !paymentEnabled() {
		return "", noPayment
	}
	bookLock.Lock()
	b, e := readBook()
	if e != nil {
		bookLock.Unlock()
		return "", noPayment
	}
	var v *Bill
	for i := range b.Bills {
		x := &b.Bills[i]
		if x.ID != q.ID || x.Paid != "" {
			continue
		}
		a := b.subscriber(x.Customer)
		if a == nil || a.Status != "Terdaftar" || a.AccessHash != digestToken(q.Token) {
			continue
		}
		until, _ := time.Parse(time.RFC3339, a.AccessUntil)
		if time.Now().Before(until) {
			v = x
		}
		break
	}
	if v == nil {
		bookLock.Unlock()
		return "", noPayment
	}
	create := v.PayStatus != "pending"
	if create {
		v.OrderID = "LP" + key()[:30]
		v.PayStatus = "pending"
		v.PayCreated = stamp(localNow())
		v.PayURL = ""
		if writeBook(b) != nil {
			bookLock.Unlock()
			return "", noPayment
		}
	}
	snapshot := *v
	bookLock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()
	path := snapshot.PayURL
	if create {
		data, e := midRequest(ctx, "POST", "/v2/charge", map[string]any{"payment_type": "qris", "transaction_details": map[string]any{"order_id": snapshot.OrderID, "gross_amount": snapshot.Amount}, "qris": row{"acquirer": "gopay"}})
		var c charge
		if e != nil || json.Unmarshal(data, &c) != nil || !validateCharge(c, snapshot) || c.Status != "pending" {
			return "", noPayment
		}
		for _, a := range c.Actions {
			if a.Name == "generate-qr-code" && a.URL == midtrans+"/v2/qris/"+c.ID+"/qr-code" && sessionRE.MatchString(c.ID) && !strings.Contains(c.ID, "/") {
				path = strings.TrimPrefix(a.URL, midtrans)
			}
		}
		if path == "" {
			return "", noPayment
		}
		bookLock.Lock()
		fresh, err := readBook()
		saved := false
		if err == nil {
			for i, x := range fresh.Bills {
				if x.OrderID == snapshot.OrderID && x.Paid == "" && x.PayStatus == "pending" {
					fresh.Bills[i].PayURL = path
					saved = writeBook(fresh) == nil
					break
				}
			}
		}
		bookLock.Unlock()
		if !saved {
			return "", noPayment
		}
	}
	if !strings.HasPrefix(path, "/v2/qris/") {
		return "", noPayment
	}
	img, e := midRequest(ctx, "GET", path, nil)
	if e != nil || http.DetectContentType(img) != "image/png" {
		return "", noPayment
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(img), nil
}
func verifyPending() {
	bookLock.Lock()
	b, e := readBook()
	bookLock.Unlock()
	if e != nil {
		return
	}
	for _, v := range b.Bills {
		if v.Paid != "" || v.PayStatus != "pending" || v.OrderID == "" {
			continue
		}
		data, e := midRequest(context.Background(), "GET", "/v2/"+url.PathEscape(v.OrderID)+"/status", nil)
		var c charge
		if e != nil || json.Unmarshal(data, &c) != nil {
			continue
		}
		if c.Status == "pending" {
			continue
		}
		bookLock.Lock()
		fresh, e := readBook()
		if e == nil {
			created, _ := time.Parse(time.RFC3339, v.PayCreated)
			if c.Code == "404" && time.Since(created) > 10*time.Minute && v.PayURL == "" {
				for i, x := range fresh.Bills {
					if x.OrderID == v.OrderID && x.PayURL == "" && x.Paid == "" {
						fresh.Bills[i].PayStatus = "not_found"
						_ = writeBook(fresh)
						break
					}
				}
			} else if c.Order == v.OrderID && fresh.applySettlement(c, localNow()) == nil {
				_ = writeBook(fresh)
			}
		}
		bookLock.Unlock()
	}
}
func paymentLoop() {
	if paymentEnabled() {
		for {
			verifyPending()
			time.Sleep(time.Minute)
		}
	}
}

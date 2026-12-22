package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Broadcast struct{ ID, Customer, Text, Media, State, At string }

func queueBroadcast(q NetRequest) (any, error) {
	if !gatewayConfig().ready() || len(q.Text) > 900 || strings.TrimSpace(q.Text) == "" || len(q.Recipients) == 0 || len(q.Recipients) > 100 {
		return nil, errors.New("Periksa GOWA, keterangan dan 1–100 penerima")
	}
	raw, e := base64.StdEncoding.DecodeString(q.Image)
	if e != nil || len(raw) > 240000 {
		return nil, invalidFinance
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width > 1600 || cfg.Height > 1600 {
		return nil, invalidFinance
	}
	im, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, invalidFinance
	}
	var buf bytes.Buffer
	if png.Encode(&buf, im) != nil || buf.Len() > 2<<20 {
		return nil, invalidFinance
	}
	bookLock.Lock()
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	id := key()
	for _, uid := range q.Recipients {
		a := b.subscriber(uid)
		if a == nil || !a.Consent || a.Status != "Terdaftar" || seen[a.Phone] || !phonePattern.MatchString(a.Phone) {
			return nil, errors.New("Penerima ganda atau belum menyetujui pesan")
		}
		seen[a.Phone] = true
		for _, v := range b.Outbox {
			if v.Customer == uid && v.Text == q.Text && v.State == "Menunggu" {
				return nil, errors.New("Pesan sudah diantrekan")
			}
		}
		b.Outbox = append(b.Outbox, Broadcast{key(), uid, q.Text, id, "Menunggu", stamp(localNow())})
	}
	if saveImage(id, buf.Bytes()) != nil {
		return nil, invalidFinance
	}
	b.logEntry(localNow(), "Broadcast gambar", fmt.Sprint(len(seen)))
	if writeBook(b) != nil {
		return nil, invalidFinance
	}
	return fmt.Sprintf("%d pesan masuk antrean", len(seen)), nil
}
func sendBroadcast(g gateway) {
	if !g.ready() || !bookLock.TryLock() {
		return
	}
	b, e := readBook()
	if e != nil {
		bookLock.Unlock()
		return
	}
	var job Broadcast
	phone := ""
	for i, v := range b.Outbox {
		if v.State != "Menunggu" {
			continue
		}
		a := b.subscriber(v.Customer)
		if a == nil || !a.Consent || a.Status != "Terdaftar" {
			b.Outbox[i].State = "Dibatalkan"
			_ = writeBook(b)
			bookLock.Unlock()
			return
		}
		job = v
		phone = a.Phone
		b.Outbox[i].State = "Periksa pengiriman"
		break
	}
	if phone == "" || writeBook(b) != nil {
		bookLock.Unlock()
		return
	}
	bookLock.Unlock()
	data, e := readImage(job.Media)
	if e != nil {
		return
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	form.WriteField("phone", phone)
	form.WriteField("caption", job.Text)
	file, e := form.CreateFormFile("image", "lintas.png")
	if e != nil {
		return
	}
	file.Write(data)
	form.Close()
	raw, _, e := fetchService(context.Background(), "POST", g.base+"/send/image", buf.Bytes(), row{"Content-Type": form.FormDataContentType(), "Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(g.user+":"+g.password)), "X-Device-Id": g.device}, 65536)
	var resp struct{ Code string }
	if e != nil || json.Unmarshal(raw, &resp) != nil || resp.Code != "SUCCESS" {
		return
	}
	bookLock.Lock()
	defer bookLock.Unlock()
	b, e = readBook()
	if e != nil {
		return
	}
	for i, v := range b.Outbox {
		if v.ID == job.ID {
			b.Outbox[i].State = "Diterima gateway"
			_ = writeBook(b)
			return
		}
	}
}

var backupMu sync.Mutex

func backupRouter(ctx context.Context, id string) (string, error) {
	if !backupMu.TryLock() {
		return "", invalidFinance
	}
	defer backupMu.Unlock()
	t := currentTargets()[id]
	password := os.Getenv("LP_BACKUP_PASSWORD")
	if t.NAS == "" || len(password) < 16 || !popCode.MatchString(id) {
		return "", errors.New("Butuh POP dan LP_BACKUP_PASSWORD minimal 16 karakter")
	}
	name := fmt.Sprintf("lintas-%s-%d", id, localNow().Weekday())
	var e error
	if t.Native {
		_, e = t.native(ctx, "/system/backup/save", "=name="+name, "=password="+password, "=encryption=aes-sha256")
	} else {
		e = t.call(ctx, "POST", "system/backup/save", row{"name": name, "password": password, "encryption": "aes-sha256"}, nil)
	}
	if e != nil {
		return "", errors.New("Router gagal mengonfirmasi backup. Periksa izin dan versi RouterOS.")
	}
	return name + ".backup di Files MikroTik", nil
}
func backupLoop() {
	for {
		now := localNow()
		if now.Hour() == 2 {
			var done map[string]string
			data, _ := os.ReadFile("router-backups.json")
			json.Unmarshal(data, &done)
			if done == nil {
				done = map[string]string{}
			}
			for id, t := range currentTargets() {
				if !t.Backup || done[id] == now.Format(dayLayout) {
					continue
				}
				if _, e := backupRouter(context.Background(), id); e == nil {
					done[id] = now.Format(dayLayout)
					_ = atomicJSON("router-backups.json", done)
				} else {
					telegram("Backup gagal · " + id)
				}
			}
		}
		time.Sleep(15 * time.Minute)
	}
}
func telegram(text string) {
	token, chat := os.Getenv("LP_TG_TOKEN"), os.Getenv("LP_TG_CHAT")
	if token == "" || chat == "" {
		return
	}
	b, _ := json.Marshal(row{"chat_id": chat, "text": "Lintas Persada · " + text})
	_, _, _ = fetchService(context.Background(), "POST", "https://api.telegram.org/bot"+token+"/sendMessage", b, row{"Content-Type": "application/json"}, 32000)
}

var oidFormat = regexp.MustCompile(`^\.[0-9]+(\.[0-9]+){5,30}$`)

func causeState(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}
	switch raw {
	case "los", "loss of signal":
		return "LOS"
	case "dying gasp", "dying-gasp", "dyinggasp":
		return "Dying gasp"
	}
	if raw == os.Getenv("LP_LOS_CODE") {
		return "LOS"
	}
	if raw == os.Getenv("LP_GASP_CODE") {
		return "Dying gasp"
	}
	return ""
}

var alarmQueue = make(chan []Alarm, 64)

func observe(previous map[string]string, d Device, failed bool, o Optical) {
	changes := []Alarm{}
	check := func(id, s string) {
		if s == "" || s == "Belum terbaca" {
			return
		}
		prev := previous[id]
		previous[id] = s
		if prev == s || prev == "" && s == "Online" {
			return
		}
		changes = append(changes, Alarm{stamp(localNow()), d.Name, id, s})
	}
	if failed {
		check("perangkat", "SNMP gagal")
	} else {
		check("perangkat", "Online")
		for _, v := range o.Rows {
			id := v.Serial
			if id == "" {
				id = v.Index
			}
			check(id, v.Status)
		}
	}
	if len(changes) > 0 {
		select {
		case alarmQueue <- changes:
		default:
		}
	}
}
func alertLoop() {
	for events := range alarmQueue {
		bookLock.Lock()
		b, e := readBook()
		if e == nil {
			b.Alarms = append(b.Alarms, events...)
			if len(b.Alarms) > 1000 {
				b.Alarms = b.Alarms[len(b.Alarms)-1000:]
			}
			_ = writeBook(b)
		}
		bookLock.Unlock()
		var msg []string
		for _, v := range events[:min(10, len(events))] {
			msg = append(msg, v.Serial+" · "+v.State)
		}
		telegram(fmt.Sprintf("%s · %d perubahan\n%s", events[0].Device, len(events), strings.Join(msg, "\n")))
		time.Sleep(2 * time.Second)
	}
}

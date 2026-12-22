package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type Point struct{ Lat, Lon float64 }
type Fiber struct {
	ID, Name string
	Path     []Point
}
type Binding struct {
	Device, Model, OLT, Serial, Profile, State string
	PON, VLAN                                  int
	Auto                                       bool
}
type Alarm struct{ At, Device, Serial, State string }
type NetRequest struct {
	Action, ID, SSID, Pass, Image, Text string
	Recipients                          []string
	Router                              RouterInput
	Binding                             Binding
	Fiber                               Fiber
}

func validPoint(p Point) bool { return math.Abs(p.Lat) <= 85 && math.Abs(p.Lon) <= 180 }
func serviceAddr(name string) string {
	raw := strings.TrimRight(os.Getenv(name), "/")
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	if u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost") {
		return raw
	}
	return ""
}
func acsURL() string { return serviceAddr("LP_ACS_URL") }
func headersFor(name string) row {
	h := row{"Content-Type": "application/json"}
	if v := os.Getenv(name); v != "" {
		h["Authorization"] = "Bearer " + v
	}
	return h
}
func acsTask(ctx context.Context, bind Binding, q NetRequest) (string, error) {
	if acsURL() == "" || bind.Device == "" {
		return "", errors.New("Hubungkan GenieACS dan cocokkan ID perangkat terlebih dahulu")
	}
	var payload any = map[string]any{"name": "reboot"}
	if q.Action == "wifi" {
		if len(q.SSID) < 1 || len(q.SSID) > 32 || len(q.Pass) < 8 || len(q.Pass) > 63 || strings.ContainsAny(q.SSID+q.Pass, "\x00\r\n") {
			return "", errors.New("SSID 1–32 byte dan password 8–63 byte")
		}
		ssid, pw := "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID", "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.PreSharedKey.1.KeyPassphrase"
		if bind.Model == "TR181" {
			ssid = "Device.WiFi.SSID.1.SSID"
			pw = "Device.WiFi.AccessPoint.1.Security.KeyPassphrase"
		} else if bind.Model != "TR098" {
			return "", invalidFinance
		}
		payload = map[string]any{"name": "setParameterValues", "parameterValues": [][]string{{ssid, q.SSID, "xsd:string"}, {pw, q.Pass, "xsd:string"}}}
	} else if q.Action != "reboot" {
		return "", invalidFinance
	}
	raw, _ := json.Marshal(payload)
	_, status, e := fetchService(ctx, "POST", acsURL()+"/devices/"+url.PathEscape(bind.Device)+"/tasks?timeout=4000&connection_request", raw, headersFor("LP_ACS_TOKEN"), 1<<18)
	if e != nil {
		return "", errors.New("GenieACS tidak dapat mengonfirmasi tugas")
	}
	if status == 202 {
		return "Tugas antre. Tunggu perangkat terhubung ke ACS.", nil
	}
	if status != 200 {
		return "", invalidFinance
	}
	return "GenieACS memproses tugas. Periksa hasil pada perangkat.", nil
}

var safeDeviceID = regexp.MustCompile("^[A-Za-z0-9_.:%-]{3,160}$")
var safeONUID = regexp.MustCompile("^[a-zA-Z0-9_.:-]{3,128}$")

func oltCommand(ctx context.Context, action string, b Binding) (string, error) {
	base := serviceAddr("LP_OLT_BRIDGE")
	if base == "" || os.Getenv("LP_OLT_TOKEN") == "" || !safeONUID.MatchString(b.Serial) || !popCode.MatchString(b.Profile) || b.OLT == "" || b.PON < 1 || b.PON > 128 || b.VLAN < 1 || b.VLAN > 4094 {
		return "", errors.New("Periksa adapter OLT, serial, PON, VLAN dan profil")
	}
	body, _ := json.Marshal(map[string]any{"action": action, "serial": b.Serial, "olt": b.OLT, "pon": b.PON, "vlan": b.VLAN, "profile": b.Profile, "request_id": digestToken(fmt.Sprintf("%s|%s|%s|%d|%d|%s", action, b.Serial, b.OLT, b.PON, b.VLAN, b.Profile))})
	raw, _, e := fetchService(ctx, "POST", base+"/onu", body, headersFor("LP_OLT_TOKEN"), 4096)
	var res struct {
		OK            bool
		Serial, State string
	}
	if e != nil || json.Unmarshal(raw, &res) != nil || !res.OK || res.Serial != b.Serial || res.State != "registered" && res.State != "configured" && res.State != "waiting" {
		return "", errors.New("Adapter belum mengonfirmasi ONU")
	}
	return res.State, nil
}
func onuQueue() {
	if serviceAddr("LP_OLT_BRIDGE") == "" {
		return
	}
	for {
		time.Sleep(2 * time.Minute)
		bookLock.Lock()
		b, e := readBook()
		bookLock.Unlock()
		if e != nil {
			continue
		}
		for id, v := range b.Bindings {
			if !v.Auto || v.State != "waiting" {
				continue
			}
			// One outstanding action. Recheck authorization immediately before sending.
			bookLock.Lock()
			fresh, err := readBook()
			if err != nil || fresh.Bindings[id] != v {
				bookLock.Unlock()
				continue
			}
			state, err := oltCommand(context.Background(), "register", v)
			if err != nil {
				state = "periksa"
			}
			if state != "waiting" {
				v.State = state
				v.Auto = false
				fresh.Bindings[id] = v
				fresh.logEntry(localNow(), "Registrasi ONU "+state, v.Serial)
				_ = writeBook(fresh)
			}
			bookLock.Unlock()
		}
	}
}
func networkOp(ctx context.Context, q NetRequest) (any, error) {
	switch q.Action {
	case "list", "test", "save", "remove":
		return webRouter(q.Action, q.Router)
	case "neighbors":
		var edges []row
		for id, t := range currentTargets() {
			if t.NAS == "" {
				continue
			}
			rows, e := cachedRows(ctx, t, "ip/neighbor?.proplist=identity,address,interface,mac-address", 2*time.Minute)
			if e != nil {
				edges = append(edges, row{"from": id, "state": "API gagal"})
				continue
			}
			if len(rows) == 0 {
				edges = append(edges, row{"from": id, "state": "Tidak ada tetangga"})
			}
			for _, r := range rows {
				edges = append(edges, row{"from": id, "to": r["identity"], "ip": r["address"], "port": r["interface"], "mac": r["mac-address"]})
			}
		}
		return edges, nil
	case "backup":
		return backupRouter(ctx, q.ID)
	case "broadcast":
		return queueBroadcast(q)
	}
	if !bookLock.TryLock() {
		return nil, errors.New("Sedang memproses. Coba lagi.")
	}
	defer bookLock.Unlock()
	b, e := readBook()
	if e != nil {
		return nil, e
	}
	a := b.subscriber(q.ID)
	result := "Tersimpan"
	switch q.Action {
	case "fiber":
		f := q.Fiber
		if len(f.Name) > 70 || strings.TrimSpace(f.Name) == "" || len(f.Path) < 2 || len(f.Path) > 300 || len(b.Fibers) >= 1000 {
			return nil, invalidFinance
		}
		for _, p := range f.Path {
			if !validPoint(p) {
				return nil, invalidFinance
			}
		}
		f.ID = key()[:12]
		b.Fibers = append(b.Fibers, f)
	case "deleteFiber":
		found := false
		for i, f := range b.Fibers {
			if f.ID == q.ID {
				b.Fibers = append(b.Fibers[:i], b.Fibers[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return nil, invalidFinance
		}
	case "point":
		p := q.Fiber
		if len(p.Path) != 1 || !validPoint(p.Path[0]) {
			return nil, invalidFinance
		}
		found := false
		for i, v := range b.Assets {
			if v.ID == q.ID {
				b.Assets[i].Location = fmt.Sprintf("%.6f,%.6f", p.Path[0].Lat, p.Path[0].Lon)
				found = true
				break
			}
		}
		if a != nil {
			if b.Coordinates == nil {
				b.Coordinates = map[string]Point{}
			}
			b.Coordinates[q.ID] = p.Path[0]
			found = true
		}
		if !found {
			return nil, invalidFinance
		}
	case "bind":
		if a == nil || a.Status != "Terdaftar" {
			return nil, invalidFinance
		}
		v := q.Binding
		if v.Device != "" && !safeDeviceID.MatchString(v.Device) || v.Serial != "" && !safeONUID.MatchString(v.Serial) || len(v.OLT) > 64 || len(v.Profile) > 24 || v.Device == "" && v.Serial == "" {
			return nil, invalidFinance
		}
		if a.Serial != "" && v.Serial != "" && a.Serial != v.Serial {
			return nil, errors.New("Serial berbeda dengan data pelanggan")
		}
		for _, other := range b.Accounts {
			if other.ID != a.ID && v.Serial != "" && other.Serial == v.Serial {
				return nil, invalidFinance
			}
		}
		for id, x := range b.Bindings {
			if id != q.ID && (v.Device != "" && x.Device == v.Device || v.Serial != "" && x.Serial == v.Serial) {
				return nil, errors.New("ONU atau CPE sudah dipakai")
			}
		}
		if v.Auto && (v.PON > 128 || v.VLAN > 4094 || serviceAddr("LP_OLT_BRIDGE") == "" || os.Getenv("LP_OLT_TOKEN") == "" || v.OLT == "" || v.Serial == "" || v.PON <= 0 || v.VLAN <= 0 || !popCode.MatchString(v.Profile)) {
			return nil, errors.New("Adapter OLT dan data registrasi wajib tersedia")
		}
		if b.Bindings == nil {
			b.Bindings = map[string]Binding{}
		}
		v.State = "manual"
		if v.Auto {
			v.State = "waiting"
		}
		b.Bindings[q.ID] = v
	case "wifi", "reboot", "configure":
		if a == nil || a.Status != "Terdaftar" {
			return nil, invalidFinance
		}
		bind := b.Bindings[q.ID]
		if bind != q.Binding {
			return nil, errors.New("Binding berubah. Muat ulang.")
		}
		if q.Action == "configure" {
			result, e = oltCommand(ctx, "configure", bind)
		} else {
			result, e = acsTask(ctx, bind, q)
		}
		if e != nil {
			return nil, e
		}
	default:
		return nil, invalidFinance
	}
	b.logEntry(localNow(), q.Action, q.ID)
	if writeBook(b) != nil {
		return nil, errors.New("Periksa hasil aksi dan penyimpanan sebelum mengulang")
	}
	return result, nil
}
func networkAPI(w http.ResponseWriter, r *http.Request, q NetRequest) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, e := networkOp(ctx, q)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	json.NewEncoder(w).Encode(result)
}

package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	s "github.com/gosnmp/gosnmp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

type Port struct {
	Name               string
	PPP, Up, Valid     bool
	Unknown, NoCounter bool
	Rx, Tx             float64
	idx                string
	in, out            uint64
}
type Sample struct {
	At     time.Time
	Ports  []Port
	uptime uint64
	Health Health
}

var history *mongo.Collection
var bg = context.Background()

func tick(g *s.GoSNMP) (uint64, error) {
	p, e := g.Get([]string{".1.3.6.1.2.1.1.3.0"})
	if e != nil || len(p.Variables) != 1 || p.Variables[0].Type != s.TimeTicks {
		return 0, fmt.Errorf("uptime")
	}
	return s.ToBigInt(p.Variables[0].Value).Uint64(), nil
}
func poll(host, community string, port uint16, prefix string) (Sample, error) {
	ctx, cancel := context.WithTimeout(bg, 35*time.Second)
	defer cancel()
	g := &s.GoSNMP{Target: host, Port: port, Community: community, Version: s.Version2c, Timeout: 2 * time.Second, Retries: 1, MaxRepetitions: 16, Context: ctx}
	a := Sample{}
	if e := g.Connect(); e != nil {
		return a, e
	}
	defer g.Conn.Close()
	u, e := tick(g)
	if e != nil {
		return a, e
	}
	const x = ".1.3.6.1.2.1.31.1.1.1."
	const b = ".1.3.6.1.2.1.2.2.1."
	tables := []map[string]string{}
	vals := []map[string]uint64{}
	for _, oid := range []string{x + "1", b + "3", b + "8", x + "6", x + "10", x + "1"} {
		t := map[string]string{}
		v := map[string]uint64{}
		e = g.BulkWalk(oid, func(p s.SnmpPDU) error {
			id := strings.TrimPrefix(p.Name, oid+".")
			if data, ok := p.Value.([]byte); ok {
				t[id] = string(data)
			} else if p.Type == s.Counter64 || p.Type == s.Integer {
				v[id] = s.ToBigInt(p.Value).Uint64()
			}
			return nil
		})
		if e != nil {
			return a, e
		}
		tables = append(tables, t)
		vals = append(vals, v)
	}
	a.uptime, e = tick(g)
	if e != nil || a.uptime < u {
		return a, fmt.Errorf("uptime berubah")
	}
	a.At = time.Now().UTC()
	seen := map[string]bool{}
	for id, n := range tables[0] {
		if tables[5][id] != n || n == "" {
			continue
		}

		if prefix == "" {
			prefix = "pppoe-"
		}
		plain := strings.ToLower(strings.TrimPrefix(n, "<"))
		ppp := strings.HasPrefix(plain, strings.ToLower(prefix)) && !strings.HasPrefix(strings.ToLower(n), "pppoe-out")
		if !ppp && vals[1][id] == 0 {
			continue
		}
		in, ok := vals[3][id]
		out, ok2 := vals[4][id]
		st, ok3 := vals[2][id]
		if (!ok || !ok2) && ok3 && st != 1 {
			in = 0
			out = 0
		} else if !ok || !ok2 || !ok3 || seen[n] {
			return a, fmt.Errorf("tabel tidak lengkap")
		}
		seen[n] = true
		a.Ports = append(a.Ports, Port{Name: n, PPP: ppp, Up: st == 1, idx: id, in: in, out: out})
	}
	if len(a.Ports) == 0 {
		return a, fmt.Errorf("kosong")
	}
	a.Health = resources(g, a.uptime)
	sort.Slice(a.Ports, func(i, j int) bool { return a.Ports[i].Name < a.Ports[j].Name })
	return a, nil
}
func rates(a *Sample, old Sample) { ratesAt(a, old, 60) }
func ratesAt(a *Sample, old Sample, seconds int) {
	dt := a.At.Sub(old.At).Seconds()
	if dt <= 0 || dt > float64(seconds)*1.67 || a.uptime <= old.uptime {
		return
	}
	prior := map[string]Port{}
	for _, p := range old.Ports {
		prior[p.Name] = p
	}
	for i, p := range a.Ports {
		q, ok := prior[p.Name]
		if p.NoCounter || q.NoCounter || !ok || !p.Up || !q.Up || q.idx != p.idx || p.in < q.in || p.out < q.out {
			continue
		}
		p.Rx = float64(p.in-q.in) * 8 / dt / 1e6
		p.Tx = float64(p.out-q.out) * 8 / dt / 1e6
		p.Valid = true
		a.Ports[i] = p
	}
}
func save(id string, a Sample) error {
	ctx, cancel := context.WithTimeout(bg, 8*time.Second)
	defer cancel()
	_, e := history.InsertOne(ctx, bson.M{"router": id, "at": a.At, "ports": withTotal(a.Ports)})
	return e
}
func setup() error {
	ctx, cancel := context.WithTimeout(bg, 8*time.Second)
	defer cancel()
	_, e := history.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(30 * 86400)})
	if e == nil {
		_, e = history.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "router", Value: 1}, {Key: "at", Value: 1}}})
	}
	return e
}
func graph(w http.ResponseWriter, r *http.Request) {
	h := map[string]int{"1": 1, "6": 6, "24": 24, "168": 168, "720": 720}[r.URL.Query().Get("h")]
	name := r.URL.Query().Get("n")
	if h == 0 || name == "" {
		http.Error(w, "Parameter", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	id := r.URL.Query().Get("id")
	if history == nil {
		trafficGraph(w, id, name, h)
		return
	}
	f := bson.M{"router": id, "at": bson.M{"$gte": time.Now().Add(-time.Duration(h) * time.Hour)}, "ports.name": name}
	if h >= 168 {
		series, err := longHistory(ctx, f, name, h)
		if err != nil {
			trafficGraph(w, id, name, h)
		} else {
			json.NewEncoder(w).Encode(series)
		}
		return
	}
	opt := options.Find().SetSort(bson.D{{Key: "at", Value: 1}}).SetProjection(bson.M{"at": 1, "ports.$": 1, "_id": 0}).SetLimit(61000)
	cur, e := history.Find(ctx, f, opt)
	if e != nil {
		trafficGraph(w, id, name, h)
		return
	}
	defer cur.Close(ctx)
	points := [][3]float64{}
	for cur.Next(ctx) {
		var a Sample
		if cur.Decode(&a) != nil {
			http.Error(w, "Format", 500)
			return
		}
		if len(a.Ports) > 0 && a.Ports[0].Valid {
			p := a.Ports[0]
			points = append(points, [3]float64{float64(a.At.UnixMilli()), p.Rx, p.Tx})
		}
	}
	if cur.Err() != nil {
		trafficGraph(w, id, name, h)
		return
	}
	json.NewEncoder(w).Encode(points)
}

type Device struct {
	OLT                               bool
	Labels                            map[string]Label
	ID, Name, Host, Prefix, Community string
	Port                              uint16
	Interval                          int
}
type Config struct {
	Hash    string
	Devices map[string]Device
}
type View struct {
	Optical Optical
	Device
	Sample
	Status, DB string
	Events     []Event
}
type Worker struct {
	View
	stop   chan struct{}
	recent []Sample
}

var cfg = Config{Devices: map[string]Device{}}
var workers = map[string]*Worker{}
var mu sync.Mutex
var session string
var until, next time.Time
var filename = "config.json"
var probe = poll

func key() string { var b [24]byte; rand.Read(b[:]); return fmt.Sprintf("%x", b) }
func persist(c Config) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filename+".new", b, 0600); e != nil {
		return e
	}
	if e = os.Rename(filename+".new", filename); e == nil {
		cfg = c
	}
	return e
}
func start(d Device) {
	if d.Interval == 0 {
		d.Interval = 60
	}
	target := d
	d.Community = ""
	w := &Worker{View: View{Device: d, Status: "Menunggu", DB: "RAM"}, stop: make(chan struct{})}
	workers[d.ID] = w
	go func() {
		t := time.NewTicker(time.Duration(d.Interval) * time.Second)
		defer t.Stop()
		old := Sample{}
		ready := false
		var backlog []Sample
		previousState := map[string]string{}
		for {
			a, optical, e := readDevice(target)
			mu.Lock()
			if workers[d.ID] != w {
				mu.Unlock()
				return
			}
			if e != nil {
				old = Sample{}
				w.Status = "SNMP gagal"
			} else {
				ratesAt(&a, old, d.Interval)
				w.Events = events(old, a, w.Events)
				old = a
				w.Sample = a
				w.Optical = optical
				w.Status = "Online"
				w.recent = append(w.recent, a)
				if len(w.recent) > 3600/d.Interval+1 {
					w.recent = w.recent[1:]
				}
			}
			mu.Unlock()
			observe(previousState, d, e != nil, optical)
			pg := ""
			if trafficDB != nil && e == nil {
				backlog = append(backlog, a)
				if len(backlog) > 30 {
					backlog = backlog[1:]
				}
				ctx, cancel := context.WithTimeout(bg, 3*time.Second)
				for len(backlog) > 0 && storePoll(ctx, trafficDB, d.ID, backlog[0]) == nil {
					backlog[0] = Sample{}
					backlog = backlog[1:]
				}
				cancel()
				pg = "PostgreSQL"
				if len(backlog) > 0 {
					pg += " tertunda · RAM"
				}
				mu.Lock()
				w.DB = pg
				mu.Unlock()
			}
			if history != nil {
				if !ready {
					ready = setup() == nil
				}
				if ready && e == nil {
					ready = save(d.ID, a) == nil
				}
				mu.Lock()
				if ready {
					w.DB = "MongoDB"
				} else {
					if pg != "" {
						w.DB = "MongoDB gagal · " + pg
					} else {
						w.DB = "MongoDB gagal · RAM"
					}
				}
				mu.Unlock()
			}
			select {
			case <-w.stop:
				return
			case <-t.C:
			}
		}
	}()
}
func memoryGraph(w http.ResponseWriter, id, name string, h int) {
	mu.Lock()
	defer mu.Unlock()
	w.Header().Set("X-Storage", "RAM")
	points := [][3]float64{}
	if worker := workers[id]; worker != nil {
		for _, a := range worker.recent {
			if time.Since(a.At) > time.Duration(h)*time.Hour {
				continue
			}
			for _, p := range withTotal(a.Ports) {
				if p.Name == name && p.Valid {
					points = append(points, [3]float64{float64(a.At.UnixMilli()), p.Rx, p.Tx})
				}
			}
		}
	}
	json.NewEncoder(w).Encode(points)
}
func handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if publicUI(w, r) {
		return
	}
	if !(r.Method == "GET" && r.URL.Path == "/") && !allowed(r) {
		http.Error(w, "Gunakan HTTPS atau SSH tunnel localhost.", 400)
		return
	}
	path := r.URL.Path
	if path == "/healthz" {
		w.Header().Set("X-Process", os.Getenv("LP_NONCE"))
		w.Header().Set("X-Version", version)
		w.WriteHeader(204)
		return
	}
	if path == "/" {
		homepage(w)
		return
	}
	fail := func(s string, c int) { http.Error(w, s, c) }
	if r.Header.Get("X-Lintas") != "1" {
		fail("Login", 401)
		return
	}
	var req struct {
		Finance FinanceRequest
		Network NetRequest
		Radius  radiusRequest
		Order   Order
		Label   Label
		Remove  bool
		Device
		User, Pass, Tag, Digest, Current string
	}
	if r.Method == "POST" {
		limit := int64(4096)
		if path == "/qris" || path == "/network" {
			limit = 360000
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&req); err != nil {
			if detail, ok := err.(*json.UnmarshalTypeError); ok && (strings.EqualFold(detail.Field, "Port") || strings.EqualFold(detail.Field, "Device.Port")) && (path == "/test" || path == "/save") {
				fail("Port UDP harus berupa bilangan bulat 1–65535.", 400)
				return
			}
			fail("Data tidak valid", 400)
			return
		}
	} else if r.Method != "GET" || (path != "/api" && path != "/history") {
		fail("Metode", 405)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	reply := func(a any) { json.NewEncoder(w).Encode(a) }
	mu.Lock()
	defer mu.Unlock()
	if path == "/pay-qr" {
		mu.Unlock()
		defer mu.Lock()
		img, e := qrCharge(req.Finance)
		if e != nil {
			fail(noPayment.Error(), 400)
			return
		}
		reply(img)
		return
	}
	if path == "/customer-view" {
		mu.Unlock()
		defer mu.Lock()
		customerView(w, req.Finance.Token)
		return
	}
	if path == "/login" {
		if time.Now().Before(next) {
			fail("Tunggu sebelum mencoba kembali", 429)
			return
		}
		if req.User != "admin" && cfg.Hash != "" {
			if role := salesLogin(w, r, req.User, req.Pass); role != "" {
				reply(role)
				return
			}
		}
		if req.User != "admin" || !validPassword(req.Pass) {
			rejectLogin(w)
			return
		}
		newSession(w, r)
		reply(cfg.Hash == "")
		return
	}
	c, e := r.Cookie("lp2")
	if e == nil && cfg.Hash != "" {
		if s, ok := salesSessions[c.Value]; ok && time.Now().Before(s.Until) {
			switch path {
			case "/logout":
				delete(salesSessions, c.Value)
				http.SetCookie(w, &http.Cookie{Name: "lp2", Path: "/", MaxAge: -1})
				reply(true)
			case "/tickets":
				if s.Role == "sales" {
					fail("Terbatas", 403)
					return
				}
				mu.Unlock()
				defer mu.Lock()
				staffTickets(w, req.Finance, s)
			case "/customers":
				if s.Role != "sales" {
					fail("Terbatas", 403)
					return
				}
				mu.Unlock()
				defer mu.Lock()
				customerAPI(w, r, req.Order, s.Name)
			case "/api":
				reply(s.Role)
			default:
				fail("Akses terbatas", 403)
			}
			return
		}
	}
	if e != nil || session == "" || c.Value != session || time.Now().After(until) || time.Now().After(idle) {
		fail("Silakan login", 401)
		return
	}
	if r.Method == "POST" || r.Header.Get("X-Activity") == "1" {
		idle = time.Now().Add(30 * time.Minute)
	}
	if path == "/logout" {
		clearLogin(w, r)
		reply(true)
		return
	}
	if path == "/password" {
		if cfg.Hash != "" {
			if time.Now().Before(next) {
				fail("Tunggu sebelum mencoba lagi", 429)
				return
			}
			if !validPassword(req.Current) {
				rejectLogin(w)
				return
			}
			if req.Current == req.Pass {
				fail("Gunakan password baru", 400)
				return
			}
		}
		if req.Pass == bootstrap || len(strings.TrimSpace(req.Pass)) < 12 || len(req.Pass) > 72 {
			fail("Gunakan 12–72 byte", 400)
			return
		}
		b, e := bcrypt.GenerateFromPassword([]byte(req.Pass), 10)
		if e != nil || persist(Config{string(b), cfg.Devices}) != nil {
			fail("Gagal menyimpan password", 500)
			return
		}
		bootstrap = ""
		os.Remove("first-login.txt")
		newSession(w, r)
		reply(true)
		return
	}
	if cfg.Hash == "" {
		fail("Ganti password", 403)
		return
	}
	switch path {
	case "/network":
		mu.Unlock()
		defer mu.Lock()
		networkAPI(w, r, req.Network)
		return
	case "/existing":
		mu.Unlock()
		defer mu.Lock()
		importAPI(w, req.Order)
		return
	case "/gateway":
		mu.Unlock()
		defer mu.Lock()
		v, err := gatewayConfig().info(req.Finance.Action)
		if err != nil {
			fail(err.Error(), 400)
			return
		}
		reply(v)
		return
	case "/staff":
		staffAPI(w, req.Finance)
		return
	case "/finance", "/qris":
		mu.Unlock()
		defer mu.Lock()
		financeAPI(w, req.Finance, path == "/qris")
		return
	case "/radius":
		mu.Unlock()
		defer mu.Lock()
		radiusAPI(w, r, req.Radius)
		return
	case "/customers":
		mu.Unlock()
		defer mu.Lock()
		customerAPI(w, r, req.Order, "")
		return
	case "/version", "/check", "/apply", "/rollback":
		mu.Unlock()
		update(w, r, req.Tag, req.Digest)
		mu.Lock()
		return
	case "/api":
		list := []View{}
		for _, v := range workers {
			list = append(list, v.View)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		mu.Unlock()
		reply(list)
		mu.Lock()
		return
	case "/history":
		if workers[r.URL.Query().Get("id")] == nil {
			fail("Router tidak tersedia", 404)
			return
		}
		mu.Unlock()
		cachedGraph(w, r)
		mu.Lock()
		return
	case "/onu":
		dev, ok := cfg.Devices[req.ID]
		if !ok || !dev.OLT {
			fail("OLT tidak tersedia", 404)
			return
		}
		if err := saveLabel(dev, req.Label, req.Remove); err != nil {
			fail(err.Error(), 400)
			return
		}
		reply(true)
		return
	case "/save", "/test", "/delete":
	default:
		fail("Tidak ditemukan", 404)
		return
	}
	d := req.Device
	prev, exists := cfg.Devices[d.ID]
	if d.ID != "" && !exists {
		fail("Router tidak ditemukan", 404)
		return
	}
	m := map[string]Device{}
	for k, v := range cfg.Devices {
		m[k] = v
	}
	if exists && prev.OLT != d.OLT && path != "/delete" {
		fail("Jenis perangkat tidak dapat diubah", 400)
		return
	}
	d.Labels = prev.Labels
	if path == "/delete" {
		if !exists {
			fail("Pilih router", 400)
			return
		}
		delete(m, d.ID)
	} else {
		if d.OLT && d.Interval != 0 && d.Interval < 60 {
			fail("Interval OLT minimal 60 detik", 400)
			return
		}
		if d.Interval == 0 {
			d.Interval = 60
		}
		switch d.Interval {
		case 10, 30, 60, 300:
		default:
			fail("Interval tidak valid", 400)
			return
		}
		d.Name = strings.TrimSpace(d.Name)
		d.Host = strings.TrimSpace(d.Host)
		if d.Name == "" || len(d.Name) > 80 {
			fail("Isi nama perangkat, maksimal 80 byte.", 400)
			return
		}
		if !validSNMPHost(d.Host, d.OLT) {
			if d.OLT {
				fail("Masukkan IPv4 privat untuk manajemen OLT.", 400)
			} else {
				fail("Masukkan IPv4 privat atau publik MikroTik yang valid tanpa port atau CIDR.", 400)
			}
			return
		}
		if d.Port == 0 {
			fail("Port UDP harus berupa bilangan bulat 1–65535.", 400)
			return
		}
		if d.Community == "" && d.Host == prev.Host && d.Port == prev.Port {
			d.Community = prev.Community
		}
		if d.Community == "" || len(d.Community) > 128 {
			fail("Isi community untuk alamat ini", 400)
			return
		}
		if d.Prefix == "" {
			d.Prefix = "pppoe-"
		}
		if path == "/test" {
			mu.Unlock()
			a, optical, e := readDevice(d)
			mu.Lock()
			if e != nil {
				fail("SNMP gagal. Periksa IP, community dan port UDP.", 422)
				return
			}
			if d.OLT {
				reply(map[string]any{"Model": a.Health.Model, "Interfaces": len(a.Ports), "ONUs": len(optical.Rows), "Note": optical.Note})
				return
			}
			reply(len(a.Ports))
			return
		}
		for id, v := range m {
			if id != d.ID && v.Host == d.Host && v.Port == d.Port {
				fail("IP dan port sudah terdaftar", 409)
				return
			}
		}
		if d.ID == "" {
			d.ID = key()
		}
		m[d.ID] = d
	}
	if persist(Config{cfg.Hash, m}) != nil {
		fail("Konfigurasi gagal disimpan", 500)
		return
	}
	if exists {
		close(workers[d.ID].stop)
		delete(workers, d.ID)
	}
	if path != "/delete" {
		start(d)
	}
	reply(d.ID)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "sales-hash" {
		salesHash()
		return
	}
	loadTargets()
	if len(os.Args) == 2 && os.Args[1] == "supervise" {
		supervise()
		return
	}
	if loadWebRouters() != nil {
		log.Fatal("Periksa routers38.json")
	}
	if usePostgres() != nil {
		log.Fatal("Periksa LP_BILLING, skema dan koneksi PostgreSQL")
	}
	if err := migrateBook(); err != nil {
		log.Fatal("Periksa customers.json dan ruang penyimpanan sebelum migrasi")
	}
	go monthlyLoop()
	go onuQueue()
	go alertLoop()
	go backupLoop()
	go paymentLoop()
	go gatewayLoop()
	go policyLoop()
	startHistory()
	if os.Getenv("LP_PORTAL") == "1" {
		go startPortal()
	}
	if uri := os.Getenv("MONGO_URI"); uri != "" {
		client, e := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(4 * time.Second).SetMaxPoolSize(5))
		if e != nil {
			log.Fatal("Periksa MONGO_URI")
		}
		history = client.Database("lintas_monitor").Collection("samples_v2")
	}
	b, e := os.ReadFile(filename)
	if e == nil {
		if json.Unmarshal(b, &cfg) != nil || cfg.Hash == "" {
			log.Fatal("Konfigurasi rusak")
		}
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
	if err := prepareLogin(); err != nil {
		log.Fatal("Periksa file first-login.txt")
	}
	mu.Lock()
	for _, d := range cfg.Devices {
		start(d)
	}
	mu.Unlock()
	server := http.Server{Addr: "127.0.0.1:8088", Handler: http.HandlerFunc(handler), ReadHeaderTimeout: 4 * time.Second, MaxHeaderBytes: 16384, ReadTimeout: 5 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 45 * time.Second}
	log.Fatal(server.ListenAndServe())
}

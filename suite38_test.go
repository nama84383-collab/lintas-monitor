package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"github.com/go-routeros/routeros/v3/proto"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebStatusAndPWA(t *testing.T) {
	for path, code := range map[string]int{"/oops": 404, "/403": 403, "/500": 500, "/pelanggan": 200, "/customer-sw.js": 200, "/app192.png": 200, "/manifest.webmanifest": 200} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != code || w.Body.Len() == 0 {
			t.Fatal(path, w.Code)
		}
	}
}
func TestRouterCommands(t *testing.T) {
	args, e := nativeArgs("GET", "ppp/active?.proplist=name,address&name=test%2Buser", nil)
	if e != nil || strings.Join(args, " ") != "/ppp/active/print =.proplist=name,address ?name=test+user" {
		t.Fatal(args, e)
	}
	args, e = nativeArgs("PATCH", "ppp/secret/*A", row{"profile": "Home"})
	if e != nil || strings.Join(args, " ") != "/ppp/secret/set =.id=*A =profile=Home" {
		t.Fatal(args, e)
	}
	if _, e = nativeArgs("DELETE", "ppp/active/xyz", nil); e == nil {
		t.Fatal("unsafe id")
	}
}
func TestCoalescing(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(10 * time.Millisecond)
		w.Write([]byte("[]"))
	}))
	defer s.Close()
	cfg := targetConfig{URL: s.URL, User: "lab", Password: "testing", CA: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})), POP: POP{NAS: "10.1.1.1"}}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := cachedRows(context.Background(), cfg, "ppp/active", time.Minute); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
	cfg.sessions(context.Background(), "user")
	if hits.Load() != 2 {
		t.Fatal("control check used cache")
	}
}
func TestMidtransOrder(t *testing.T) {
	b := labBook(t)
	b.Bills[0].OrderID = "order"
	b.Bills[0].PayStatus = "pending"
	c := charge{Order: "order", ID: "gateway-id", Code: "200", Status: "settlement", Fraud: "accept", Currency: "IDR", Method: "qris", Amount: "1.00"}
	if b.applySettlement(c, localNow()) == nil {
		t.Fatal("wrong amount")
	}
	c.Amount = "150000.00"
	c.Order = "unrelated"
	if b.applySettlement(c, localNow()) == nil {
		t.Fatal("wrong invoice")
	}
	c.Order = "order"
	if b.applySettlement(c, localNow()) != nil || b.Bills[0].Reference != c.ID {
		t.Fatal("missing settlement")
	}
	if b.applySettlement(c, localNow()) == nil {
		t.Fatal("duplicate")
	}
}
func TestACSAndBridge(t *testing.T) {
	var hits int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/onu" {
			if r.Header.Get("Authorization") != "Bearer lab" {
				t.Error("token")
			}
			w.Write([]byte(`{"ok":true,"serial":"TEST001","state":"registered"}`))
			return
		}
		if r.URL.Path != "/devices/device1/tasks" {
			t.Error(r.URL.Path)
		}
		var task struct {
			Name            string
			ParameterValues [][]string
		}
		json.NewDecoder(r.Body).Decode(&task)
		if task.Name == "setParameterValues" && (len(task.ParameterValues) != 2 || task.ParameterValues[1][0] != "Device.WiFi.AccessPoint.1.Security.KeyPassphrase") {
			t.Error(task.Name)
		}
		w.WriteHeader(202)
	}))
	defer s.Close()
	t.Setenv("LP_ACS_URL", s.URL)
	t.Setenv("LP_OLT_BRIDGE", s.URL)
	t.Setenv("LP_OLT_TOKEN", "lab")
	v := Binding{Device: "device1", Model: "TR181", OLT: "gpon", PON: 1, VLAN: 12, Profile: "home", Serial: "TEST001"}
	for _, op := range []string{"wifi", "reboot"} {
		if _, e := acsTask(context.Background(), v, NetRequest{Action: op, SSID: "lab", Pass: "temporary-test"}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := oltCommand(context.Background(), "register", v); e != nil || hits != 3 {
		t.Fatal(e, hits)
	}
	t.Setenv("LP_GASP_CODE", "8")
	if causeState("8") != "Dying gasp" || causeState("Offline") != "" {
		t.Fatal("alarm inference")
	}
}
func TestBillingMigration38(t *testing.T) {
	if os.Getenv("LP38_PG_TEST") != "yes" {
		t.Skip("temporary PostgreSQL only")
	}
	b := labBook(t)
	saved := staffFile
	staffFile = filepath.Join(filepath.Dir(bookFile), "staff.json")
	t.Cleanup(func() { billingDB = nil; staffFile = saved; bookCache.until = time.Time{} })
	db, e := sql.Open("postgres", "host=127.0.0.1 port=25438 dbname=postgres sslmode=disable")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE ROLE lp_radpanel LOGIN;CREATE TABLE lp_signup(plan_name text)"); e != nil {
		t.Fatal(e)
	}
	schema, _ := os.ReadFile("billing38.sql")
	if _, e = db.Exec(string(schema)); e != nil {
		t.Fatal(e)
	}
	panel, _ := sql.Open("postgres", "host=127.0.0.1 port=25438 dbname=postgres user=lp_radpanel sslmode=disable")
	defer panel.Close()
	if e = saveStaff(map[string]Staff{"test": {Name: "test", Role: "noc"}}); e != nil {
		t.Fatal(e)
	}
	b.Accounts[0].QR = "sampleQR123"
	if e = saveImage(b.Accounts[0].QR, []byte("PNG")); e != nil {
		t.Fatal(e)
	}
	if e = writeBook(b); e != nil {
		t.Fatal(e)
	}
	if e = importBilling(panel); e != nil {
		t.Fatal(e)
	}
	billingDB = panel
	if e = importBilling(panel); e != nil {
		t.Fatal(e)
	}
	b, e = readBook()
	if e != nil || len(b.Bills) != 1 {
		t.Fatal(e)
	}
	b.Bills[0].Reference = "new"
	if e = writeBook(b); e != nil {
		t.Fatal(e)
	}
	b, e = readBook()
	if e != nil || b.Bills[0].Reference != "new" {
		t.Fatal("cache invalidation")
	}
	m, e := readStaff()
	if e != nil || m["test"].Role != "noc" {
		t.Fatal("staff migration")
	}
	img, e := readImage(b.Accounts[0].QR)
	if e != nil || !bytes.Equal(img, []byte("PNG")) {
		t.Fatal("image migration")
	}
}
func TestNativeTLS38(t *testing.T) {
	web := httptest.NewTLSServer(http.NotFoundHandler())
	conf := web.TLS.Clone()
	cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: web.Certificate().Raw}))
	web.Close()
	l, e := tls.Listen("tcp", "127.0.0.1:0", conf)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	done := make(chan bool, 1)
	go func() {
		conn, e := l.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		r := proto.NewReader(conn)
		w := proto.NewWriter(conn)
		write := func(args ...string) {
			w.BeginSentence()
			for _, v := range args {
				w.WriteWord(v)
			}
			w.EndSentence()
		}
		a, e := r.ReadSentence()
		if e != nil || a.Word != "/login" || a.Map["name"] != "lab" {
			return
		}
		write("!done")
		b, e := r.ReadSentence()
		if e != nil || b.Word != "/system/identity/print" {
			return
		}
		write("!re", "=name=sim-router")
		write("!done")
		done <- true
	}()
	router := targetConfig{POP: POP{NAS: "127.0.0.1"}, Native: true, URL: "https://" + l.Addr().String(), CA: cert, User: "lab", Password: "simulated"}
	var rows []row
	if e = router.call(context.Background(), "GET", "system/identity?.proplist=name", nil, &rows); e != nil || len(rows) != 1 || rows[0]["name"] != "sim-router" {
		t.Fatal(e, rows)
	}
	<-done
}
func TestMediaQueue38(t *testing.T) {
	b := labBook(t)
	a := b.Accounts[0]
	t.Setenv("LP_GOWA_USER", "lab")
	t.Setenv("LP_GOWA_PASSWORD", "simulation")
	t.Setenv("LP_GOWA_DEVICE", "test")
	var img bytes.Buffer
	if png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 3, 3))) != nil {
		t.Fatal("png")
	}
	q := NetRequest{Image: base64.StdEncoding.EncodeToString(img.Bytes()), Recipients: []string{a.ID}, Text: "Info gangguan"}
	if _, e := queueBroadcast(q); e == nil {
		t.Fatal("no consent")
	}
	b.Accounts[0].Consent = true
	if writeBook(b) != nil {
		t.Fatal("persist")
	}
	if _, e := queueBroadcast(q); e != nil {
		t.Fatal(e)
	}
	if _, e := queueBroadcast(q); e == nil {
		t.Fatal("duplicate queued")
	}
	var count atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send/image" || r.FormValue("phone") != a.Phone || r.FormValue("caption") != q.Text {
			t.Error("invalid multipart")
		}
		f, _, e := r.FormFile("image")
		if e != nil {
			t.Error(e)
			return
		}
		f.Close()
		count.Add(1)
		w.Write([]byte(`{"code":"SUCCESS"}`))
	}))
	defer s.Close()
	g := gatewayConfig()
	g.base = s.URL
	sendBroadcast(g)
	sendBroadcast(g)
	b, _ = readBook()
	if count.Load() != 1 || b.Outbox[0].State != "Diterima gateway" {
		t.Fatal("delivery status")
	}
}
func TestBookGeo38(t *testing.T) {
	b := labBook(t)
	_, e := networkOp(context.Background(), NetRequest{Action: "point", ID: b.Accounts[0].ID, Fiber: Fiber{Path: []Point{{-7.5, 110.4}}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = networkOp(context.Background(), NetRequest{Action: "fiber", Fiber: Fiber{Name: "feeder", Path: []Point{{91, 110}, {-7, 110}}}}); e == nil {
		t.Fatal("invalid point")
	}
	b, e = readBook()
	if e != nil || len(b.Coordinates) != 1 {
		t.Fatal("point lost")
	}
}

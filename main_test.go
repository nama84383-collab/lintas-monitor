package main

import (
	"encoding/json"
	"fmt"
	s "github.com/gosnmp/gosnmp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRates(t *testing.T) {
	p := Port{Name: "<pppoe-u>", Up: true, idx: "1", in: 100, out: 100}
	a := Sample{time.Now(), []Port{p}, 100, Health{}}
	for i := 0; i < 5; i++ {
		q := p
		q.in += 7500000
		q.out += 15000000
		b := Sample{a.At.Add(time.Minute), []Port{q}, 6100, Health{}}
		switch i {
		case 1:
			b.Ports[0].in = 0
		case 2:
			b.Ports[0].idx = "3"
		case 3:
			b.uptime = 10
		case 4:
			b.At = b.At.Add(time.Minute)
		}
		rates(&b, a)
		if b.Ports[0].Valid != (i == 0) || i == 0 && (b.Ports[0].Rx != 1 || b.Ports[0].Tx != 2) {
			t.Fatal(i, b)
		}
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
func TestUDP(t *testing.T) {
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	go func() {
		g := &s.GoSNMP{Version: s.Version2c, Community: "test"}
		buf := make([]byte, 4096)
		for {
			n, addr, e := c.ReadFromUDP(buf)
			if e != nil {
				return
			}
			pkt, e := g.SnmpDecodePacket(buf[:n])
			if e != nil {
				t.Error(e)
				return
			}
			oid := pkt.Variables[0].Name
			var items []s.SnmpPDU
			if pkt.PDUType == s.GetRequest && len(pkt.Variables) == 5 {
				for i, v := range pkt.Variables {
					v.Type = s.OctetString
					v.Value = []byte("POP")
					if i >= 3 {
						v.Type = s.Integer
						v.Value = 423
					}
					items = append(items, v)
				}
			} else if pkt.PDUType == s.GetRequest && len(pkt.Variables) == 2 {
				for i, v := range pkt.Variables {
					v.Type = s.Integer
					v.Value = 100 - 75*i
					items = append(items, v)
				}
			} else if pkt.PDUType == s.GetRequest {
				items = append(items, s.SnmpPDU{Name: oid, Type: s.TimeTicks, Value: uint32(1000)})
			} else {
				for j := 1; j <= 51; j++ {
					id := fmt.Sprint(j)
					p := s.SnmpPDU{Name: oid + "." + id, Type: s.Integer, Value: 1}
					switch {
					case strings.HasSuffix(oid, "25.2.3.1.2"):
						p.Type = s.ObjectIdentifier
						p.Value = ".1.3.6.1.2.1.25.2.1.2"
					case strings.HasSuffix(oid, "25.3.3.1.2"):
						p.Value = 40
					case strings.HasSuffix(oid, "31.1.1.1.1"):
						p.Type = s.OctetString
						p.Value = []byte("<pppoe-user" + id + ">")
						if j == 1 {
							p.Value = []byte("ether1")
						}
					case strings.HasSuffix(oid, "2.2.1.3"):
						p.Value = 6
					case strings.Contains(oid, "31.1.1.1."):
						p.Type = s.Counter64
						p.Value = uint64(10000000000)
					}
					items = append(items, p)
				}
				items = append(items, s.SnmpPDU{Name: oid, Type: s.EndOfMibView})
			}
			pkt.PDUType = s.GetResponse
			pkt.Variables = items
			pkt.MaxRepetitions = 0
			raw, e := pkt.MarshalMsg()
			if e != nil {
				t.Error(e)
				return
			}
			c.WriteToUDP(raw, addr)
		}
	}()
	a, e := poll("127.0.0.1", "test", uint16(c.LocalAddr().(*net.UDPAddr).Port), "pppoe-")
	h := a.Health
	if h.Identity != "POP" || h.Temperature == nil || *h.Temperature != 42.3 || h.CPU == nil || *h.CPU != 40 || h.Memory == nil || *h.Memory != 25 {
		t.Fatal(h)
	}
	if e != nil || len(a.Ports) != 51 || a.Ports[0].in != 10000000000 || !a.Ports[0].PPP || a.Ports[50].PPP {
		t.Fatal(e, len(a.Ports))
	}
}
func TestMongo(t *testing.T) {
	if os.Getenv("LP_TEST") != "1" {
		t.Skip("requires local test mongod on 27977")
	}
	c, e := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:27977").SetServerSelectionTimeout(3 * time.Second))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Disconnect(bg)
	history = c.Database("lp_test").Collection(fmt.Sprintf("tmp%d", time.Now().UnixNano()))
	defer history.Drop(bg)
	if e = setup(); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		a := Sample{At: time.Now().Add(time.Duration(i-3) * time.Minute)}
		for j := 1; j <= 50; j++ {
			a.Ports = append(a.Ports, Port{Name: fmt.Sprint(j), Valid: true, Rx: float64(j), Tx: 2})
		}
		if e = save("b", a); e != nil {
			t.Fatal(e)
		}
		if e = save("a", a); e != nil {
			t.Fatal(e)
		}
	}
	w := httptest.NewRecorder()
	series, err := longHistory(bg, bson.M{"router": "a", "ports.name": "50"}, "50", 720)
	if err != nil || len(series) == 0 || series[0][1] != 50 {
		t.Fatal(err, series)
	}
	r := httptest.NewRequest("GET", "/history?id=a&h=1&n=50", nil)
	graph(w, r)
	var p [][3]float64
	if json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p) != 3 || p[0][1] != 50 {
		t.Fatal(w.Body.String())
	}
}
func TestMemoryGraph(t *testing.T) {
	mu.Lock()
	workers["one"] = &Worker{recent: []Sample{{At: time.Now(), Ports: []Port{{Name: "ether1", Valid: true, Rx: 13, Tx: 7}}}}}
	mu.Unlock()
	defer delete(workers, "one")
	for _, id := range []string{"one", "two"} {
		w := httptest.NewRecorder()
		memoryGraph(w, id, "ether1", 1)
		var pts [][3]float64
		if json.Unmarshal(w.Body.Bytes(), &pts) != nil || id == "one" && (len(pts) != 1 || pts[0][1] != 13) || id == "two" && len(pts) != 0 {
			t.Fatal(w.Body.String())
		}
	}
}

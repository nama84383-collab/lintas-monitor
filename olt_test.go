package main

import (
	s "github.com/gosnmp/gosnmp"
	"net"
	"testing"
	"time"
)

func TestOLTPartial(t *testing.T) {
	tables := map[string]map[string]string{
		vendor + "4.1.5":  {"1.1": "SNA", "1.2": "SNB"},
		vendor + "18.1.2": {"1": "2"}, vendor + "18.1.3": {"1": "1"},
		ifEntry + "2": {"1": "PON"}, ifEntry + "8": {"1": "1"},
	}
	read := func(k string) map[string]string { return tables[k] }
	o := decodeONU(read)
	if o.Rows[1].Status != "Belum terbaca" {
		t.Fatal(o)
	}
	tables[vendor+"19.2.1.2"] = map[string]string{"1.1": "1"}
	o = decodeONU(read)
	if o.Rows[0].Status != "Online" || o.Rows[1].Status != "Offline" {
		t.Fatal(o)
	}
	ports := oltPorts(read)
	if len(ports) != 1 || !ports[0].NoCounter || !ports[0].Up {
		t.Fatal(ports)
	}
	a := Sample{At: time.Now(), Ports: ports, uptime: 9000}
	ratesAt(&a, Sample{At: a.At.Add(-time.Minute), Ports: ports, uptime: 3000}, 60)
	if a.Ports[0].Valid {
		t.Fatal("missing counters")
	}
}
func TestOLTUDP(t *testing.T) {
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	go func() {
		g := &s.GoSNMP{Version: s.Version2c, Community: "test"}
		buf := make([]byte, 4096)
		cols := map[string]string{ifX + "1": "GPON0/1", ifEntry + "8": "1", ifX + "6": "4294967297", ifX + "10": "55", vendor + "18.1.2": "1", vendor + "18.1.3": "1", vendor + "4.1.5": "SN1234", vendor + "4.1.24": "Demo", vendor + "3.1.7": "-21.1 dBm", vendor + "3.1.6": "+2.1 dBm", vendor + "19.2.1.2": "1", vendor + "2.1.2": "1"}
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
			p := s.SnmpPDU{Name: oid, Type: s.OctetString, Value: []byte("V1600GS")}
			switch pkt.PDUType {
			case s.GetRequest:
				if oid == ".1.3.6.1.2.1.1.3.0" {
					p.Type = s.TimeTicks
					p.Value = uint32(120000)
				}
				pkt.Variables = []s.SnmpPDU{p}
			case s.GetBulkRequest:
				v, ok := cols[oid]
				if !ok {
					t.Error("unexpected column", oid)
					return
				}
				p.Name = oid + ".1"
				if len(oid) > len(vendor) && oid[:len(vendor)] == vendor && oid != vendor+"18.1.2" && oid != vendor+"18.1.3" {
					p.Name += ".1"
				}
				p.Value = []byte(v)
				pkt.Variables = []s.SnmpPDU{p, {Name: oid, Type: s.EndOfMibView}}
			default:
				t.Error("unexpected request")
				return
			}
			pkt.PDUType = s.GetResponse
			pkt.MaxRepetitions = 0
			raw, e := pkt.MarshalMsg()
			if e != nil {
				t.Error(e)
				return
			}
			c.WriteToUDP(raw, addr)
		}
	}()
	a, o, e := readDevice(Device{Host: "127.0.0.1", Community: "test", Port: uint16(c.LocalAddr().(*net.UDPAddr).Port), OLT: true})
	if e != nil || a.Health.Model != "V1600GS" || len(a.Ports) != 1 || a.Ports[0].in != 4294967297 || len(o.Rows) != 1 || o.Rows[0].RX != "-21.1 dBm" || o.Rows[0].Description != "Demo" || o.Rows[0].Status != "Online" {
		t.Fatal(e, a, o)
	}
}

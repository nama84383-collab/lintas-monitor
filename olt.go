package main

import (
	"context"
	"errors"
	"fmt"
	s "github.com/gosnmp/gosnmp"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// V1600G MIB. Only these read-only columns are requested. Authentication
// details and other configuration columns are deliberately excluded.
const vendor = ".1.3.6.1.4.1.37950.1.1.6.1.1."
const ifEntry = ".1.3.6.1.2.1.2.2.1."
const ifX = ".1.3.6.1.2.1.31.1.1.1."

type ONU struct{ Index, Serial, Description, RX, TX, Status string }
type Label struct{ Index, Serial, Name, PPPoE string }
type Optical struct {
	Rows           []ONU
	Total, Online  *int
	ObjectID, Note string
}
type readColumn func(string) map[string]string

func snmpText(v s.SnmpPDU) string {
	switch x := v.Value.(type) {
	case []byte:
		if !utf8.Valid(x) || strings.IndexFunc(string(x), func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
			return fmt.Sprintf("%X", x)
		}
		return strings.TrimSpace(string(x))
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}
func column(g *s.GoSNMP, oid string) map[string]string {
	m := map[string]string{}
	err := g.BulkWalk(oid, func(p s.SnmpPDU) error {
		if len(m) >= 512 {
			return errors.New("batas tabel")
		}
		if strings.HasPrefix(p.Name, oid+".") {
			m[strings.TrimPrefix(p.Name, oid+".")] = snmpText(p)
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return m
}
func pos(k string) (int, int) {
	a, b, _ := strings.Cut(k, ".")
	p, _ := strconv.Atoi(a)
	n, _ := strconv.Atoi(b)
	return p, n
}
func validIndex(k string) bool {
	p, n := pos(k)
	return p > 0 && n > 0 && n <= 65535 && p <= 65535 && fmt.Sprintf("%d.%d", p, n) == k
}
func decodeONU(read readColumn) Optical {
	o := Optical{}
	total, online := read(vendor+"18.1.2"), read(vendor+"18.1.3")
	if len(total) == 1 {
		for idx, v := range total {
			n, e := strconv.Atoi(v)
			m, err := strconv.Atoi(online[idx])
			if e == nil && n >= 0 && n <= 65535 {
				o.Total = &n
				if err == nil && m >= 0 && m <= n {
					o.Online = &m
				}
			}
		}
	}
	rows := map[string]*ONU{}
	for _, col := range []string{"4.1.5", "4.1.24", "3.1.7", "3.1.6", "2.1.2", "19.2.1.2"} {
		for idx, v := range read(vendor + col) {
			if !validIndex(idx) || v == "" {
				continue
			}
			if rows[idx] == nil {
				rows[idx] = &ONU{Index: idx, Status: "Belum terbaca"}
			}
			row := rows[idx]
			switch col {
			case "4.1.5":
				row.Serial = v
			case "4.1.24":
				row.Description = v
			case "3.1.7":
				row.RX = v
			case "3.1.6":
				row.TX = v
			case "19.2.1.2":
				row.Status = "Online"
			}
		}
	}
	count := 0
	for _, r := range rows {
		if r.Status == "Online" {
			count++
		}
	}
	for _, r := range rows {
		if r.Status != "Online" && o.Online != nil && o.Total != nil && *o.Total == len(rows) && *o.Online == count {
			r.Status = "Offline"
		}
		o.Rows = append(o.Rows, *r)
	}
	sort.Slice(o.Rows, func(i, j int) bool {
		p, n := pos(o.Rows[i].Index)
		q, m := pos(o.Rows[j].Index)
		return p < q || p == q && n < m
	})
	if len(o.Rows) == 0 {
		o.Note = "Tabel ONU belum terbaca. Periksa dukungan MIB V1600G pada firmware."
	}
	return o
}
func oltPorts(read readColumn) []Port {
	names := read(ifX + "1")
	root := ifX + "1"
	if len(names) == 0 {
		root = ifEntry + "2"
		names = read(root)
	}
	if len(names) == 0 {
		return nil
	}
	state := read(ifEntry + "8")
	rx := read(ifX + "6")
	tx := read(ifX + "10")
	check := read(root)
	seen := map[string]int{}
	for _, n := range names {
		seen[n]++
	}
	out := []Port{}
	for idx, n := range names {
		if n == "" || check[idx] != n {
			continue
		}
		if seen[n] > 1 {
			n += " #" + idx
		}
		a, e := strconv.ParseUint(rx[idx], 10, 64)
		b, f := strconv.ParseUint(tx[idx], 10, 64)
		out = append(out, Port{Name: n, idx: idx, in: a, out: b, Up: state[idx] == "1", Unknown: state[idx] != "1" && state[idx] != "2", NoCounter: e != nil || f != nil})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func readDevice(d Device) (Sample, Optical, error) {
	if !d.OLT {
		a, e := probe(d.Host, d.Community, d.Port, d.Prefix)
		return a, Optical{}, e
	}
	ctx, cancel := context.WithTimeout(bg, 32*time.Second)
	defer cancel()
	g := &s.GoSNMP{Target: d.Host, Port: d.Port, Community: d.Community, Version: s.Version2c, Timeout: 1500 * time.Millisecond, Retries: 0, MaxRepetitions: 12, Context: ctx}
	a := Sample{}
	o := Optical{}
	if e := g.Connect(); e != nil {
		return a, o, e
	}
	defer g.Conn.Close()
	// A single sysDescr request also works on agents rejecting multi-OID GET.
	get := func(id string) string {
		p, e := g.Get([]string{".1.3.6.1.2.1.1." + id + ".0"})
		if e != nil || len(p.Variables) != 1 {
			return ""
		}
		return snmpText(p.Variables[0])
	}
	a.Health.Model = get("1")
	if a.Health.Model == "" {
		return a, o, errors.New("sysDescr tidak tersedia")
	}
	a.Health.Identity = get("5")
	a.uptime, _ = tick(g)
	a.Health.Uptime = a.uptime / 100
	read := func(k string) map[string]string { return column(g, k) }
	a.Ports = oltPorts(read)
	a.At = time.Now().UTC()
	if strings.Contains(strings.ToUpper(a.Health.Model), "V1600G") {
		o = decodeONU(read)
		if oid := os.Getenv("LP_ONU_CAUSE_OID"); oidFormat.MatchString(oid) {
			causes := read(oid)
			for i, v := range o.Rows {
				if s := causeState(causes[v.Index]); s != "" && v.Status != "Online" {
					o.Rows[i].Status = s
				}
			}
		}
	} else {
		o.Note = "Model berbeda. Hanya IF-MIB yang dibaca."
	}
	o.ObjectID = get("2")
	return a, o, nil
}

// Use new maps so concurrent dashboard responses keep their snapshot.
func saveLabel(d Device, v Label, remove bool) error {
	v.Name = strings.TrimSpace(v.Name)
	v.Serial = strings.TrimSpace(v.Serial)
	v.PPPoE = strings.TrimSpace(v.PPPoE)
	if !d.OLT || !validIndex(v.Index) || len(v.Name) > 100 || len(v.Serial) > 100 || len(v.PPPoE) > 100 || (!remove && v.Name == "") {
		return errors.New("Periksa indeks dan nama ONU")
	}
	labels := map[string]Label{}
	for k, x := range d.Labels {
		labels[k] = x
	}
	if remove {
		delete(labels, v.Index)
	} else {
		labels[v.Index] = v
	}
	if len(labels) > 512 {
		return errors.New("Batas 512 nama per OLT")
	}
	d.Labels = labels
	devices := map[string]Device{}
	for k, x := range cfg.Devices {
		devices[k] = x
	}
	devices[d.ID] = d
	if persist(Config{cfg.Hash, devices}) != nil {
		return errors.New("Penyimpanan gagal")
	}
	workers[d.ID].Labels = labels
	return nil
}

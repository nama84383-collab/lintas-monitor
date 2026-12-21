package main

import (
	"context"
	"fmt"
	s "github.com/gosnmp/gosnmp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"strings"
	"time"
)

type Health struct {
	Identity, RouterOS, Model string
	Uptime                    uint64
	CPU, Memory, Temperature  *float64
}
type Event struct {
	At           time.Time
	Name, Status string
}

func number(v float64) *float64 { return &v }
func percentage(used, total int64) *float64 {
	if total <= 0 || used < 0 || used > total {
		return nil
	}
	return number(100 * float64(used) / float64(total))
}
func resources(g *s.GoSNMP, uptime uint64) Health {
	h := Health{Uptime: uptime / 100}
	const mt = ".1.3.6.1.4.1.14988.1.1."
	const hr = ".1.3.6.1.2.1.25."
	const mem = hr + "2.3.1."
	g.Retries = 0
	g.Timeout = time.Second
	p, err := g.Get([]string{".1.3.6.1.2.1.1.5.0", ".1.3.6.1.2.1.1.1.0", mt + "4.4.0", mt + "3.10.0", mt + "3.11.0"})
	if err == nil && len(p.Variables) == 5 {
		str := func(i int) string { v, _ := p.Variables[i].Value.([]byte); return strings.TrimSpace(string(v)) }
		h.Identity = str(0)
		h.Model = str(1)
		h.RouterOS = str(2)
		for _, v := range p.Variables[3:] {
			if v.Type == s.Integer {
				temp := float64(s.ToBigInt(v.Value).Int64()) / 10
				if temp >= -60 && temp <= 180 {
					h.Temperature = number(temp)
					break
				}
			}
		}
	}
	var sum, cores int64
	err = g.BulkWalk(hr+"3.3.1.2", func(v s.SnmpPDU) error {
		if v.Type == s.Integer {
			load := s.ToBigInt(v.Value).Int64()
			if load >= 0 && load <= 100 {
				sum += load
				cores++
			}
		}
		return nil
	})
	if err == nil && cores > 0 {
		h.CPU = number(float64(sum) / float64(cores))
	}
	idx := ""
	err = g.BulkWalk(mem+"2", func(v s.SnmpPDU) error {
		if strings.TrimPrefix(fmt.Sprint(v.Value), ".") == "1.3.6.1.2.1.25.2.1.2" {
			idx = strings.TrimPrefix(v.Name, mem+"2.")
		}
		return nil
	})
	if err == nil && idx != "" {
		p, err = g.Get([]string{mem + "5." + idx, mem + "6." + idx})
		if err == nil && len(p.Variables) == 2 && p.Variables[0].Type == s.Integer && p.Variables[1].Type == s.Integer {
			h.Memory = percentage(s.ToBigInt(p.Variables[1].Value).Int64(), s.ToBigInt(p.Variables[0].Value).Int64())
		}
	}
	return h
}
func events(old, a Sample, prior []Event) []Event {
	if old.At.IsZero() || old.uptime >= a.uptime {
		return prior
	}
	before := map[string]Port{}
	after := map[string]Port{}
	for _, p := range old.Ports {
		before[p.Name] = p
	}
	for _, p := range a.Ports {
		after[p.Name] = p
	}
	add := func(n, status string) {
		prior = append([]Event{{a.At, n, status}}, prior...)
		if len(prior) > 30 {
			prior = prior[:30]
		}
	}
	for _, p := range a.Ports {
		q, ok := before[p.Name]
		if p.PPP && p.Up && (!ok || !q.Up) {
			add(p.Name, "Terhubung")
		} else if p.PPP && q.Up && p.Up && p.idx != q.idx {
			add(p.Name, "Tersambung ulang")
		} else if !p.PPP && ok && p.Up != q.Up {
			if p.Up {
				add(p.Name, "Link up")
			} else {
				add(p.Name, "Link down")
			}
		}
	}
	for _, p := range old.Ports {
		if p.PPP && p.Up && !after[p.Name].Up {
			add(p.Name, "Terputus")
		}
	}
	return prior
}

const totalName = "__lintas_ppp_total__"

func withTotal(ports []Port) []Port {
	a := Port{Name: totalName, PPP: true, Up: true}
	for _, p := range ports {
		if p.PPP && p.Up && p.Valid {
			a.Valid = true
			a.Rx += p.Rx
			a.Tx += p.Tx
		}
	}
	return append(ports[:len(ports):len(ports)], a)
}

// Longer periods use bounded groups instead of sending every poll to the browser.
func longHistory(ctx context.Context, filter bson.M, name string, h int) ([][3]float64, error) {
	width := int64(300000)
	if h == 720 {
		width = 1800000
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$project", Value: bson.M{"at": 1, "p": bson.M{"$arrayElemAt": bson.A{bson.M{"$filter": bson.M{"input": "$ports", "as": "port", "cond": bson.M{"$eq": bson.A{"$$port.name", bson.M{"$literal": name}}}}}, 0}}}}},
		{{Key: "$match", Value: bson.M{"p.valid": true}}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"$floor": bson.M{"$divide": bson.A{bson.M{"$toLong": "$at"}, width}}}, "rx": bson.M{"$avg": "$p.rx"}, "tx": bson.M{"$avg": "$p.tx"}, "at": bson.M{"$max": "$at"}}}},
		{{Key: "$sort", Value: bson.M{"at": 1}}},
	}
	cur, err := history.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := [][3]float64{}
	for cur.Next(ctx) {
		var row struct {
			At     time.Time
			Rx, Tx float64
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, [3]float64{float64(row.At.UnixMilli()), row.Rx, row.Tx})
	}
	return out, cur.Err()
}

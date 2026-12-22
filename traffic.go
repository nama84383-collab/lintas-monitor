package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

var trafficDB *sql.DB

func startHistory() {
	if name := os.Getenv("LP_TRAFFIC"); name != "" {
		db, e := radiusDB(currentTargets()[name])
		if e != nil {
			log.Print("Periksa LP_TRAFFIC")
			return
		}
		trafficDB = db
		go func() {
			for {
				ctx, cancel := context.WithTimeout(bg, 6*time.Second)
				_, err := db.ExecContext(ctx, "DELETE FROM lp_traffic WHERE ctid IN (SELECT ctid FROM lp_traffic WHERE at<now()-interval '30 days' ORDER BY at LIMIT 10000)")
				cancel()
				if err != nil {
					log.Print("Periksa tabel lp_traffic")
				}
				time.Sleep(time.Hour)
			}
		}()
	}
}
func storePoll(ctx context.Context, db *sql.DB, id string, a Sample) error {
	m := map[string][2]float64{}
	for _, p := range withTotal(a.Ports) {
		if p.Valid {
			m[p.Name] = [2]float64{p.Rx, p.Tx}
		}
	}
	if len(m) == 0 {
		return nil
	}
	b, e := json.Marshal(m)
	if e != nil {
		return e
	}
	_, e = db.ExecContext(ctx, "INSERT INTO lp_traffic(router,at,ports) VALUES($1,$2,$3::jsonb) ON CONFLICT DO NOTHING", id, a.At, string(b))
	return e
}
func trafficGraph(w http.ResponseWriter, id, name string, h int) {
	if trafficDB != nil {
		width := 1
		if h == 168 {
			width = 300000
		} else if h == 720 {
			width = 1800000
		}
		ctx, cancel := context.WithTimeout(bg, 6*time.Second)
		defer cancel()
		rows, e := trafficDB.QueryContext(ctx, `SELECT floor(extract(epoch from at)*1000/$4::numeric)*$4::numeric,
 avg((ports->$2::text->>0)::float8),avg((ports->$2::text->>1)::float8)
 FROM lp_traffic WHERE router=$1 AND ports ? $2::text AND at >= $3 GROUP BY 1 ORDER BY 1`, id, name, time.Now().Add(-time.Duration(h)*time.Hour), width)
		if e == nil {
			defer rows.Close()
			points := [][3]float64{}
			for rows.Next() {
				var p [3]float64
				if e = rows.Scan(&p[0], &p[1], &p[2]); e != nil {
					break
				}
				points = append(points, p)
			}
			if e == nil && rows.Err() == nil && len(points) > 0 {
				w.Header().Set("X-Storage", "PostgreSQL")
				json.NewEncoder(w).Encode(points)
				return
			}
		}
	}
	memoryGraph(w, id, name, h)
}

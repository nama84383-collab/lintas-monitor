package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

type radiusRequest struct {
	Action, Target, IP, Name, Secret, Group, Rate, User string
	ID                                                  int64
}
type radiusPanel struct {
	Targets                               []string
	NAS, Sessions, Rejects, Groups, Users []map[string]string
	Open, Fresh, Accounts                 int
	Auto                                  bool
	Message                               string
}

var rateRE = regexp.MustCompile("^[1-9][0-9]{0,7}[kMG]?(/[1-9][0-9]{0,7}[kMG]?)?$")
var safeShared = regexp.MustCompile("^[A-Za-z0-9_@+=./:-]{16,128}$")
var sessionRE = regexp.MustCompile("^[a-zA-Z0-9.:_@/-]{1,100}$")
var radiusErr = errors.New("Operasi RADIUS gagal. Periksa konfigurasi PostgreSQL, skema FreeRADIUS 3 dan izin akses.")

func radiusDB(t targetConfig) (*sql.DB, error) {
	if t.DSN == "" {
		return nil, radiusErr
	}
	db, e := sql.Open("postgres", t.DSN)
	if e != nil {
		return nil, radiusErr
	}
	db.SetMaxOpenConns(2)
	return db, nil
}
func radiusAPI(w http.ResponseWriter, r *http.Request, q radiusRequest) {
	if r.Method != "POST" {
		http.Error(w, "Gunakan POST", 405)
		return
	}
	p := radiusPanel{Targets: []string{}}
	for name, t := range currentTargets() {
		if t.DSN != "" {
			p.Targets = append(p.Targets, name)
		}
	}
	sort.Strings(p.Targets)
	if q.Action == "targets" {
		json.NewEncoder(w).Encode(p)
		return
	}
	t := currentTargets()[q.Target]
	db, e := radiusDB(t)
	if e != nil {
		http.Error(w, "Siapkan LP_TARGETS dengan DSN PostgreSQL di STB.", 400)
		return
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if db.PingContext(ctx) != nil {
		http.Error(w, "PostgreSQL tidak terhubung. Cek DSN, TLS dan akses database.", 502)
		return
	}
	p.Auto = autoReady(t)
	p.Message, e = radiusAction(ctx, db, t, q)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	if q.Action == "list" {
		if radiusSummary(ctx, db, &p) != nil {
			http.Error(w, "PostgreSQL tersambung, tetapi tabel RADIUS belum siap atau izin SELECT kurang. Lihat RADIUS.md.", 502)
			return
		}
	}
	json.NewEncoder(w).Encode(p)
}
func tableData(ctx context.Context, db *sql.DB, query string) ([]map[string]string, error) {
	rows, e := db.QueryContext(ctx, query)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	names, e := rows.Columns()
	if e != nil {
		return nil, e
	}
	out := []map[string]string{}
	for rows.Next() {
		vals := make([]sql.NullString, len(names))
		ptr := make([]any, len(vals))
		for i := range vals {
			ptr[i] = &vals[i]
		}
		if e = rows.Scan(ptr...); e != nil {
			return nil, e
		}
		row := map[string]string{}
		for i, k := range names {
			row[k] = vals[i].String
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
func radiusSummary(ctx context.Context, db *sql.DB, p *radiusPanel) error {
	err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE coalesce(acctupdatetime,acctstarttime)>now()-interval '10 minutes'),(SELECT count(DISTINCT username) FROM radcheck) FROM radacct WHERE acctstoptime IS NULL`).Scan(&p.Open, &p.Fresh, &p.Accounts)
	if err != nil {
		return err
	}
	for _, v := range []struct {
		dest  *[]map[string]string
		query string
	}{
		{&p.NAS, `SELECT id,nasname AS ip,shortname AS name,type FROM nas ORDER BY id LIMIT 500`},
		{&p.Sessions, `SELECT radacctid AS id,username,host(nasipaddress) AS nas,host(framedipaddress) AS ip,acctsessiontime AS seconds,acctinputoctets AS up,acctoutputoctets AS down, to_char(coalesce(acctupdatetime,acctstarttime) AT TIME ZONE 'Asia/Jakarta','DD Mon HH24:MI') AS seen,CASE WHEN coalesce(acctupdatetime,acctstarttime)>now()-interval '10 minutes' THEN 'Baru' ELSE 'Periksa' END AS state FROM radacct WHERE acctstoptime IS NULL ORDER BY coalesce(acctupdatetime,acctstarttime) DESC NULLS LAST LIMIT 500`},
		{&p.Rejects, `SELECT username,reply,to_char(authdate AT TIME ZONE 'Asia/Jakarta','DD Mon YYYY HH24:MI') AS stamp FROM radpostauth WHERE reply ILIKE '%reject%' ORDER BY authdate DESC LIMIT 50`},
		{&p.Groups, `SELECT groupname AS name,attribute,value FROM radgroupreply WHERE lower(attribute) IN ('mikrotik-rate-limit','mikrotik-group','session-timeout','framed-pool') ORDER BY groupname LIMIT 500`},
		{&p.Users, `SELECT DISTINCT c.username,u.groupname AS profile FROM radcheck c LEFT JOIN radusergroup u ON u.username=c.username ORDER BY c.username LIMIT 500`},
	} {
		*v.dest, err = tableData(ctx, db, v.query)
		if err != nil {
			return err
		}
	}
	return nil
}
func radiusAction(ctx context.Context, db *sql.DB, t targetConfig, q radiusRequest) (string, error) {
	switch q.Action {
	case "list":
		return "PostgreSQL tersambung", nil
	case "ping":
		return "PostgreSQL merespons. Layanan RADIUS belum diuji.", nil
	case "test":
		if !safeShared.MatchString(t.StatusSecret) {
			return "", errors.New("Atur StatusSecret sesuai client localhost di FreeRADIUS.")
		}
		if !runRadius(ctx, "127.0.0.1:1812", "status", t.StatusSecret, "Message-Authenticator = 0x00\n") {
			return "", errors.New("Tidak ada Access-Accept Status-Server. Cek radclient, secret localhost, status_server dan UDP 1812.")
		}
		return "Status-Server diterima di 127.0.0.1:1812. Ini belum menguji login pelanggan.", nil
	case "nas", "group":
		return saveRadius(ctx, db, q)
	case "disconnect", "coa":
		if q.ID < 1 || q.Action == "coa" && !rateRE.MatchString(q.Rate) {
			return "", errors.New("Gunakan batas seperti 5M/20M")
		}
		if !sendSession(ctx, db, t, q.ID, q.User, q.Action, q.Rate) {
			return "", errors.New("Tidak ada ACK. Periksa sesi, alamat NAS di CoA, port incoming, secret dan radclient.")
		}
		return "NAS mengakui permintaan. Tunggu pembaruan accounting untuk melihat hasil.", nil
	default:
		return "", errors.New("Perintah tidak dikenal")
	}
}
func saveRadius(ctx context.Context, db *sql.DB, q radiusRequest) (string, error) {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return "", radiusErr
	}
	defer tx.Rollback()
	msg := "Grup baru tersimpan. Pakai namanya saat membuat paket RADIUS."
	var found bool
	if q.Action == "nas" {
		ip, e := netip.ParseAddr(q.IP)
		if e != nil || !ip.Is4() || !ip.IsPrivate() || !userPattern.MatchString(q.Name) || q.ID < 0 || ((q.ID == 0 || q.Secret != "") && !safeShared.MatchString(q.Secret)) {
			return "", errors.New("Gunakan IPv4 privat, nama tanpa spasi dan secret acak 16–128 karakter.")
		}
		if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(710352)"); e != nil {
			return "", radiusErr
		}
		if tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM nas WHERE (nasname=$1 OR shortname=$2) AND id<>$3)", q.IP, q.Name, q.ID).Scan(&found) != nil {
			return "", radiusErr
		}
		if found {
			return "", errors.New("Alamat atau nama NAS sudah digunakan")
		}
		if q.ID == 0 {
			_, e = tx.ExecContext(ctx, "INSERT INTO nas(nasname,shortname,type,secret) VALUES($1,$2,'other',$3)", q.IP, q.Name, q.Secret)
		} else {
			var res sql.Result
			res, e = tx.ExecContext(ctx, "UPDATE nas SET nasname=$1,shortname=$2,secret=coalesce(nullif($3,''),secret) WHERE id=$4", q.IP, q.Name, q.Secret, q.ID)
			if e == nil {
				if n, _ := res.RowsAffected(); n != 1 {
					return "", errors.New("NAS tidak ditemukan")
				}
			}
		}
		if e != nil {
			return "", radiusErr
		}
		msg = "NAS tersimpan di SQL. Terapkan melalui restart FreeRADIUS terjadwal dengan read_clients aktif."
	} else {
		if !userPattern.MatchString(q.Group) || !rateRE.MatchString(q.Rate) {
			return "", errors.New("Nama grup tanpa spasi dan batas seperti 5M/20M")
		}
		if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(710353)"); e != nil {
			return "", radiusErr
		}
		if tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM radgroupreply WHERE groupname=$1 UNION ALL SELECT 1 FROM radgroupcheck WHERE groupname=$1 UNION ALL SELECT 1 FROM radusergroup WHERE groupname=$1)", q.Group).Scan(&found) != nil {
			return "", radiusErr
		}
		if found {
			return "", errors.New("Grup sudah digunakan")
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO radgroupreply(groupname,attribute,op,value) VALUES($1,'Mikrotik-Rate-Limit',':=',$2)", q.Group, q.Rate); e != nil {
			return "", radiusErr
		}
	}
	if tx.Commit() != nil {
		return "", radiusErr
	}
	return msg, nil
}

var runRadius = radclient

func radclient(ctx context.Context, addr, kind, secret, attrs string) bool {
	// The shared secret goes through an inherited pipe, never command arguments or logs.
	rd, wr, e := os.Pipe()
	if e != nil {
		return false
	}
	defer rd.Close()
	_, e = wr.WriteString(secret + "\n")
	wr.Close()
	if e != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/radclient", "-r", "1", "-t", "2", "-S", "/proc/self/fd/3", addr, kind)
	cmd.ExtraFiles = []*os.File{rd}
	cmd.Stdin = strings.NewReader(attrs)
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin"}
	out, e := cmd.Output()
	ack := map[string]string{"status": "Access-Accept", "disconnect": "Disconnect-ACK", "coa": "CoA-ACK"}[kind]
	return e == nil && ack != "" && strings.Contains(string(out), "Received "+ack)
}
func sendSession(ctx context.Context, db *sql.DB, t targetConfig, id int64, user, kind, rate string) bool {
	var sid, ip, secret string
	if !userPattern.MatchString(user) {
		return false
	}
	e := db.QueryRowContext(ctx, `SELECT a.acctsessionid,host(a.nasipaddress),(SELECT secret FROM nas WHERE nasname=host(a.nasipaddress)) FROM radacct a WHERE a.radacctid=$1 AND a.username=$2 AND a.acctstoptime IS NULL AND coalesce(a.acctupdatetime,a.acctstarttime)>now()-interval '10 minutes'`, id, user).Scan(&sid, &ip, &secret)
	if e != nil || !sessionRE.MatchString(sid) || !safeShared.MatchString(secret) {
		return false
	}
	port := t.CoA[ip]
	if port < 1 || port > 65535 {
		return false
	}
	av := fmt.Sprintf("User-Name = %q\nAcct-Session-Id = %q\nNAS-IP-Address = %s\n", user, sid, ip)
	if kind == "coa" {
		av += fmt.Sprintf("Mikrotik-Rate-Limit = %q\n", rate)
	}
	ok := runRadius(ctx, fmt.Sprintf("%s:%d", ip, port), kind, secret, av)
	log.Printf("radius %s nas=%s accounting=%d ack=%t", kind, ip, id, ok)
	return ok
}

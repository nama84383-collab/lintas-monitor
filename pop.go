package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type POP struct{ NAS, Pool, Ranges, Gateway, Radius string }
type row map[string]string

const blocked = "LP-ISOLIR"

var badPOP = errors.New("Periksa POP, sertifikat HTTPS, izin API, pool dan profil MikroTik. Konfigurasi berbeda tidak ditimpa.")
var badRate = errors.New("Periksa kecepatan, burst, ambang, durasi, prioritas dan minimum paket")
var rosID = regexp.MustCompile("^\\*[0-9a-fA-F]+$")

func (o Offer) rate() (string, error) {
	for _, p := range [][5]int{{o.Up, o.BurstUp, o.ThresholdUp, o.SecondsUp, o.MinUp}, {o.Down, o.BurstDown, o.ThresholdDown, o.SecondsDown, o.MinDown}} {
		m, b, h, s, l := p[0], p[1], p[2], p[3], p[4]
		if m < 1 || m > 100000 || l < 0 || l > m || o.Priority < 1 || o.Priority > 8 {
			return "", badRate
		}
		if o.BurstUp != 0 || o.BurstDown != 0 || b != 0 || h != 0 || s != 0 {
			if b < m || b > 100000 || h < 1 || h > m || s < 1 || s > 3600 {
				return "", badRate
			}
		}
	}
	return fmt.Sprintf("%dM/%dM %dM/%dM %dM/%dM %d/%d %d %dM/%dM", o.Up, o.Down, o.BurstUp, o.BurstDown, o.ThresholdUp, o.ThresholdDown, o.SecondsUp, o.SecondsDown, o.Priority, o.MinUp, o.MinDown), nil
}
func routerClient(t targetConfig) *http.Client {
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return noAccess }}
	if t.CA != "" {
		roots := x509.NewCertPool()
		roots.AppendCertsFromPEM([]byte(t.CA))
		c.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, IdleConnTimeout: 10 * time.Second}
	}
	return c
}
func (t targetConfig) call(ctx context.Context, method, path string, in row, out any) error {
	if t.NAS == "" || t.User == "" || t.Password == "" || !strings.HasPrefix(t.URL, "https://") {
		return badPOP
	}
	if t.Native {
		return t.nativeCall(ctx, method, path, in, out)
	}
	b, _ := json.Marshal(in)
	if in == nil {
		b = nil
	}
	r, e := http.NewRequestWithContext(ctx, method, t.URL+"/rest/"+path, strings.NewReader(string(b)))
	if e != nil {
		return badPOP
	}
	r.SetBasicAuth(t.User, t.Password)
	r.Header.Set("Content-Type", "application/json")
	res, e := routerClient(t).Do(r)
	if e != nil {
		return badPOP
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return badPOP
	}
	if out != nil && json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out) != nil {
		return badPOP
	}
	return nil
}
func bounds(s string) (netip.Addr, netip.Addr, bool) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok {
		b = a
	}
	x, _ := netip.ParseAddr(a)
	y, _ := netip.ParseAddr(b)
	return x, y, x.Is4() && y.Is4() && !y.Less(x)
}
func (t targetConfig) ensure(ctx context.Context, path string, v row) error {
	for attempt := 0; attempt < 2; attempt++ {
		var rows []row
		if t.call(ctx, "GET", path, nil, &rows) != nil {
			return badPOP
		}
		found := false
		for _, r := range rows {
			if r["name"] == v["name"] {
				for k, x := range v {
					if r[k] != x {
						return badPOP
					}
				}
				found = true
			} else if path == "ip/pool" {
				x, y, ok := bounds(v["ranges"])
				if !ok {
					return badPOP
				}
				for _, s := range strings.Split(r["ranges"], ",") {
					a, b, ok := bounds(s)
					if !ok || (!y.Less(a) && !b.Less(x)) {
						return badPOP
					}
				}
			}
		}
		if found {
			return nil
		}
		if attempt > 0 || t.call(ctx, "PUT", path, v, nil) != nil {
			return badPOP
		}
	}
	return badPOP
}
func (o *Offer) prepare() error {
	t, ok := currentTargets()[o.POP]
	if !ok || t.NAS == "" || t.Pool == "" || t.Gateway == "" {
		return badPOP
	}
	rate, e := o.rate()
	if e != nil {
		return e
	}
	o.Pool = t.Pool
	o.Router = o.POP
	if o.Mode == "radius" {
		o.Router = t.Radius
	}
	if !configured(*o) {
		return badPOP
	}
	o.Profile = fmt.Sprintf("LP-%x", sha256.Sum256([]byte(o.POP+"|"+o.Name+"|"+o.Mode+"|"+rate)))[:19]
	return nil
}
func (o Offer) syncPlan(ctx context.Context) error {
	t := currentTargets()[o.POP]
	p := o
	if p.prepare() != nil || p.Profile != o.Profile || p.Pool != o.Pool || p.Router != o.Router {
		return badPOP
	}
	rate, _ := o.rate()
	if t.ensure(ctx, "ip/pool", row{"name": t.Pool, "ranges": t.Ranges}) != nil {
		return badPOP
	}
	for _, v := range []row{
		{"name": blocked, "local-address": t.Gateway, "remote-address": t.Pool, "address-list": blocked, "use-ipv6": "no"},
		{"name": o.Profile, "local-address": t.Gateway, "remote-address": t.Pool, "rate-limit": rate},
	} {
		if t.ensure(ctx, "ppp/profile", v) != nil {
			return badPOP
		}
	}
	if o.Mode != "radius" {
		return nil
	}
	db, e := radiusDB(currentTargets()[o.Router])
	if e != nil {
		return radiusErr
	}
	defer db.Close()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return radiusErr
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7328501)"); e != nil {
		return radiusErr
	}
	groups := map[string]row{blocked: {"Mikrotik-Group": blocked}, o.Profile: {"Mikrotik-Group": o.Profile, "Mikrotik-Rate-Limit": rate}}
	for name, attrs := range groups {
		var n int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM radgroupreply WHERE groupname=$1", name).Scan(&n) != nil || n != 0 && n != len(attrs) {
			return radiusErr
		}
		for k, v := range attrs {
			if n == 0 {
				if _, e = tx.ExecContext(ctx, "INSERT INTO radgroupreply(groupname,attribute,op,value) VALUES($1,$2,':=',$3)", name, k, v); e != nil {
					return radiusErr
				}
			} else {
				var ok bool
				if tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM radgroupreply WHERE groupname=$1 AND attribute=$2 AND op=':=' AND value=$3)", name, k, v).Scan(&ok) != nil || !ok {
					return radiusErr
				}
			}
		}
	}
	if tx.Commit() != nil {
		return radiusErr
	}
	return nil
}
func (t targetConfig) sessions(ctx context.Context, name string) ([]row, error) {
	path := "ppp/active?.proplist=.id,name,address,uptime,service,radius"
	if name != "" {
		path += "&name=" + url.QueryEscape(name)
	}
	var rows []row
	if t.call(ctx, "GET", path, nil, &rows) != nil {
		return nil, badPOP
	}
	var list []row
	for _, r := range rows {
		if r["service"] == "pppoe" && (name == "" || name == r["name"]) {
			list = append(list, r)
		}
	}
	return list, nil
}
func (t targetConfig) secrets(ctx context.Context, name string) ([]row, error) {
	var rows []row
	e := t.call(ctx, "GET", "ppp/secret?.proplist=.id,name,comment,service,profile&name="+url.QueryEscape(name), nil, &rows)
	return rows, e
}
func changeAccess(a Account, want bool) error {
	t := currentTargets()[a.Offer.POP]
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if a.Status != "Terdaftar" || a.Offer.POP == "" || t.NAS == "" {
		return badPOP
	}
	active, e := t.sessions(ctx, a.Username)
	if e != nil || len(active) > 1 {
		return badPOP
	}
	rows, e := t.secrets(ctx, a.Username)
	if e != nil {
		return badPOP
	}
	if a.Offer.Mode == "radius" {
		r := currentTargets()[a.Offer.Router]
		if len(rows) != 0 || r.IsolateGroup != blocked || r.Auto && containsUser(r.AutoUsers, a.Username) {
			return errors.New("Periksa secret lokal, grup isolir atau kebijakan otomatis pelanggan")
		}
		db, e := radiusDB(r)
		if e != nil {
			return radiusErr
		}
		defer db.Close()
		if len(active) > 0 {
			var tracked bool
			if active[0]["radius"] != "true" || db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM radacct WHERE username=$1 AND host(nasipaddress)=$2 AND acctstoptime IS NULL AND coalesce(acctupdatetime,acctstarttime)>now()-interval '10 minutes')`, a.Username, t.NAS).Scan(&tracked) != nil || !tracked {
				return errors.New("Sesi RADIUS belum cocok dengan accounting. Periksa interim-update dan coba lagi.")
			}
		}
		if setAccess(ctx, db, r, a, want) != nil {
			return errors.New("Periksa grup RADIUS dan Disconnect-ACK. Perubahan mungkin tertunda, ulangi tindakan yang sama.")
		}
		return nil
	}
	if len(rows) != 1 || len(active) == 1 && active[0]["radius"] == "true" {
		return badPOP
	}
	s := rows[0]
	if !rosID.MatchString(s[".id"]) || s["name"] != a.Username || s["comment"] != "lintas-"+a.ID || s["service"] != "pppoe" || s["profile"] != blocked && s["profile"] != a.Offer.Profile {
		return badPOP
	}
	next := a.Offer.Profile
	if want {
		next = blocked
	}
	if s["profile"] != next && t.call(ctx, "PATCH", "ppp/secret/"+s[".id"], row{"profile": next}, nil) != nil {
		return badPOP
	}
	check, e := t.secrets(ctx, a.Username)
	if e != nil || len(check) != 1 || check[0]["profile"] != next || check[0][".id"] != s[".id"] {
		return badPOP
	}
	if len(active) == 1 {
		id := active[0][".id"]
		latest, e := t.sessions(ctx, a.Username)
		if e != nil || !rosID.MatchString(id) || len(latest) > 1 || len(latest) == 1 && latest[0][".id"] == id && t.call(ctx, "DELETE", "ppp/active/"+id, nil, nil) != nil {
			return errors.New("Profil berubah. Periksa sesi dan ulangi tindakan bila perlu")
		}
	}
	return nil
}
func containsUser(users []string, name string) bool {
	for _, u := range users {
		if u == name {
			return true
		}
	}
	return false
}
func monitor(b Book) map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result := map[string]string{}
	for id, t := range currentTargets() {
		if t.NAS == "" {
			continue
		}
		list, e := cachedRows(ctx, t, "ppp/active?.proplist=name,service,address,uptime", 20*time.Second)
		status := map[string]string{}
		for _, s := range list {
			if s["service"] != "pppoe" {
				continue
			}
			status[s["name"]] = "Online · " + s["address"] + " · " + s["uptime"]
		}
		result["pop:"+id] = "API terhubung"
		if e != nil {
			result["pop:"+id] = "API tidak terjangkau"
		}
		for _, a := range b.Accounts {
			if a.Offer.POP != id || a.Status != "Terdaftar" {
				continue
			}
			label := status[a.Username]
			if e != nil {
				label = "Sesi tidak diketahui"
			} else if label == "" {
				label = "Offline"
			}
			result[a.ID] = label
		}
	}
	return result
}

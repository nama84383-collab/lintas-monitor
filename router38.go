package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	ros "github.com/go-routeros/routeros/v3"
	"golang.org/x/sync/singleflight"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var targetMu sync.RWMutex
var settings38 = map[string]targetConfig{}
var baseTargets map[string]targetConfig
var routerFile = "routers38.json"

func currentTargets() map[string]targetConfig {
	targetMu.RLock()
	defer targetMu.RUnlock()
	return targets
}
func mergeTargets() {
	merged := maps.Clone(baseTargets)
	for id, v := range settings38 {
		merged[id] = v
		if r, ok := merged[v.Radius]; ok {
			r.CoA = maps.Clone(r.CoA)
			if r.CoA == nil {
				r.CoA = map[string]int{}
			}
			r.CoA[v.NAS] = 3799
			if r.IsolateGroup == "" {
				r.IsolateGroup = blocked
			}
			merged[v.Radius] = r
		}
	}
	targets = merged
}
func loadWebRouters() error {
	baseTargets = maps.Clone(targets)
	b, e := os.ReadFile(routerFile)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil || json.Unmarshal(b, &settings38) != nil || settings38 == nil {
		return badPOP
	}
	for id := range settings38 {
		if _, ok := baseTargets[id]; ok {
			return badPOP
		}
	}
	mergeTargets()
	return nil
}
func payloadMap(in any) row { v, _ := in.(map[string]string); return v }
func (t targetConfig) native(ctx context.Context, args ...string) ([]row, error) {
	u, e := url.Parse(t.URL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, badPOP
	}
	opt := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
	if t.CA != "" {
		opt.RootCAs = x509.NewCertPool()
		if !opt.RootCAs.AppendCertsFromPEM([]byte(t.CA)) {
			return nil, badPOP
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	d := tls.Dialer{Config: opt}
	conn, e := d.DialContext(ctx, "tcp", u.Host)
	if e != nil {
		return nil, badPOP
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	c, e := ros.NewClient(conn)
	if e != nil {
		return nil, badPOP
	}
	defer c.Close()
	if c.LoginContext(ctx, t.User, t.Password) != nil {
		return nil, badPOP
	}
	res, e := c.RunArgsContext(ctx, args)
	if e != nil {
		return nil, badPOP
	}
	list := []row{}
	for _, v := range res.Re {
		list = append(list, row(v.Map))
	}
	return list, nil
}
func nativeArgs(method, path string, in row) ([]string, error) {
	p, raw, _ := strings.Cut(path, "?")
	var id string
	if method == "PATCH" || method == "DELETE" {
		n := strings.LastIndexByte(p, '/')
		if n < 0 || !rosID.MatchString(p[n+1:]) {
			return nil, badPOP
		}
		id = p[n+1:]
		p = p[:n]
	}
	if !slices.Contains([]string{"ppp/active", "ppp/profile", "ppp/secret", "ip/pool", "ip/neighbor", "system/resource", "system/identity", "file"}, p) {
		return nil, badPOP
	}
	cmd := map[string]string{"GET": "print", "PATCH": "set", "PUT": "add", "DELETE": "remove"}[method]
	if cmd == "" {
		return nil, badPOP
	}
	args := []string{"/" + p + "/" + cmd}
	if id != "" {
		args = append(args, "=.id="+id)
	}
	q, _ := url.ParseQuery(raw)
	if fields := q.Get(".proplist"); fields != "" {
		args = append(args, "=.proplist="+fields)
	}
	for k, v := range in {
		args = append(args, "="+k+"="+v)
	}
	if name := q.Get("name"); name != "" {
		args = append(args, "?name="+name)
	}
	return args, nil
}
func (t targetConfig) nativeCall(ctx context.Context, method, path string, in row, out any) error {
	args, e := nativeArgs(method, path, in)
	if e != nil {
		return e
	}
	list, e := t.native(ctx, args...)
	if e != nil {
		return e
	}
	if out != nil {
		b, e := json.Marshal(list)
		if e != nil {
			return e
		}
		return json.Unmarshal(b, out)
	}
	return nil
}

type readSnapshot struct {
	Rows  []row
	Until time.Time
	Err   error
}

var snapshots = map[string]readSnapshot{}
var snapMu sync.Mutex
var flights singleflight.Group

func cachedRows(ctx context.Context, t targetConfig, path string, ttl time.Duration) ([]row, error) {
	k := digestToken(fmt.Sprintf("%s/%s/%s/%t/%s/%s", t.URL, t.User, t.Password, t.Native, t.CA, path))
	v, _, _ := flights.Do(k, func() (any, error) {
		snapMu.Lock()
		s, ok := snapshots[k]
		snapMu.Unlock()
		if ok && time.Now().Before(s.Until) {
			return s, nil
		}
		var rows []row
		err := t.call(ctx, "GET", path, nil, &rows)
		if err != nil {
			ttl = 4 * time.Second
		}
		s = readSnapshot{rows, time.Now().Add(ttl), err}
		snapMu.Lock()
		defer snapMu.Unlock()
		if len(snapshots) >= 64 {
			clear(snapshots)
		}
		snapshots[k] = s
		return s, nil
	})
	s := v.(readSnapshot)
	return s.Rows, s.Err
}

type RouterInput struct {
	Code, IP, User, Password, CA, Pool, Range, Gateway, Radius string
	Port                                                       int
	Native, Backup                                             bool
}

var popCode = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,23}$")

func (v RouterInput) config() (targetConfig, error) {
	ip, e := netip.ParseAddr(v.IP)
	g, ge := netip.ParseAddr(v.Gateway)
	a, b, ok := bounds(v.Range)
	if !popCode.MatchString(v.Code) || !popCode.MatchString(v.Pool) || !ok || !a.IsPrivate() || !b.IsPrivate() || ge != nil || !g.Is4() || !g.IsPrivate() || (!g.Less(a) && !b.Less(g)) || e != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip == g || !ip.Less(a) && !b.Less(ip) || v.Port < 1 || v.Port > 65535 || v.Password == "" || v.User == "" || len(v.CA) > 16384 {
		return targetConfig{}, badPOP
	}
	if v.CA != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(v.CA)) {
		return targetConfig{}, errors.New("Sertifikat CA PEM tidak valid")
	}
	if v.Radius != "" && currentTargets()[v.Radius].DSN == "" {
		return targetConfig{}, radiusErr
	}
	return targetConfig{Native: v.Native, Backup: v.Backup, URL: "https://" + net.JoinHostPort(v.IP, fmt.Sprint(v.Port)), User: v.User, Password: v.Password, CA: v.CA, POP: POP{v.IP, v.Pool, v.Range, v.Gateway, v.Radius}}, nil
}
func webRouter(action string, v RouterInput) (any, error) {
	bookLock.Lock()
	defer bookLock.Unlock()
	old, edit := settings38[v.Code]
	if action == "list" {
		list := []RouterInput{}
		rad := []string{}
		for code, t := range currentTargets() {
			if t.DSN != "" {
				rad = append(rad, code)
				continue
			}
			if t.NAS == "" {
				continue
			}
			u, _ := url.Parse(t.URL)
			port := 443
			if u != nil && u.Port() != "" {
				fmt.Sscan(u.Port(), &port)
			}
			user := ""
			if _, ok := settings38[code]; ok {
				user = t.User
			}
			list = append(list, RouterInput{code, t.NAS, user, "", "", t.Pool, t.Ranges, t.Gateway, t.Radius, port, t.Native, t.Backup})
		}
		return map[string]any{"Routers": list, "Radius": rad, "Postgres": billingDB != nil, "ACS": acsURL() != "", "Payment": paymentEnabled(), "Cloud": fileExists("cloud-status.json")}, nil
	}
	if _, ok := baseTargets[v.Code]; ok {
		return nil, errors.New("POP dari environment dilindungi. Gunakan kode baru.")
	}
	b, e := readBook()
	if e != nil {
		return nil, e
	}
	locked := false
	for _, o := range b.Offers {
		if o.POP == v.Code || o.Router == v.Code {
			locked = true
		}
	}
	if action == "remove" {
		if !edit || locked {
			return nil, errors.New("POP masih dipakai paket atau terkunci")
		}
	} else {
		if edit {
			if v.Password == "" {
				if v.IP != old.NAS || v.User != old.User || v.Native != old.Native || v.CA != "" || old.URL != fmt.Sprintf("https://%s:%d", v.IP, v.Port) {
					return nil, errors.New("Masukkan ulang password saat mengubah koneksi")
				}
				v.Password = old.Password
			}
			if v.CA == "" {
				v.CA = old.CA
			}
		}
		t, e := v.config()
		if e != nil {
			return nil, e
		}
		if locked && old.POP != t.POP {
			return nil, errors.New("POP terpakai. Pertahankan NAS, gateway, pool dan server RADIUS.")
		}
		for k, other := range currentTargets() {
			if k == v.Code || other.NAS == "" {
				continue
			}
			a, z, ok := bounds(other.Ranges)
			x, y, _ := bounds(t.Ranges)
			if other.NAS == t.NAS || ok && !z.Less(x) && !y.Less(a) {
				return nil, errors.New("IP NAS atau rentang pool bertabrakan")
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var identity []row
		if t.call(ctx, "GET", "system/identity?.proplist=name", nil, &identity) != nil || len(identity) != 1 {
			return nil, badPOP
		}
		if action == "test" {
			return identity[0]["name"], nil
		}
		if action != "save" {
			return nil, badPOP
		}
		old = t
	}
	targetMu.Lock()
	defer targetMu.Unlock()
	next := maps.Clone(settings38)
	if action == "remove" {
		delete(next, v.Code)
	} else {
		next[v.Code] = old
	}
	if atomicJSON(routerFile, next) != nil {
		return nil, invalidFinance
	}
	settings38 = next
	mergeTargets()
	return "Konfigurasi disimpan", nil
}
func fileExists(path string) bool { _, e := os.Stat(path); return e == nil }

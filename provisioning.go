package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	_ "github.com/lib/pq"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

// Only operator-configured targets can receive credentials. Never derive a URL from a form.
type targetConfig struct {
	Native bool
	Backup bool
	POP
	CA                                                   string
	AutoUsers                                            []string
	URL, User, Password, DSN, StatusSecret, IsolateGroup string
	CoA                                                  map[string]int
	Auto                                                 bool
	GraceDays                                            int
}

var targets = map[string]targetConfig{}
var noAccess = errors.New("activation unavailable")

func configured(o Offer) bool {
	t, ok := currentTargets()[o.Router]
	if !ok {
		return false
	}
	if o.Mode == "radius" {
		return t.DSN != ""
	}
	u, e := url.Parse(t.URL)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && t.User != "" && t.Password != ""
}
func loadTargets() {
	if value := os.Getenv("LP_TARGETS"); value != "" {
		var v map[string]targetConfig
		if json.Unmarshal([]byte(value), &v) == nil {
			targets = v
		}
	}
}

var provision = activateSubscriber

func activateSubscriber(a Account, password string) error {
	if !configured(a.Offer) {
		return noAccess
	}
	t := currentTargets()[a.Offer.Router]
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if a.Offer.POP != "" {
		if e := a.Offer.syncPlan(ctx); e != nil {
			return e
		}
		if a.Offer.Mode == "radius" {
			s, e := currentTargets()[a.Offer.POP].secrets(ctx, a.Username)
			if e != nil || len(s) > 0 {
				return badPOP
			}
		}
	}
	if a.Offer.Mode == "radius" {
		return addRadius(ctx, t, a, password)
	}
	return addRouter(ctx, t, a, password, routerClient(t))
}
func addRouter(ctx context.Context, t targetConfig, a Account, password string, client *http.Client) error {
	request := func(method, path string, payload any, result any) error {
		if t.Native {
			return t.call(ctx, method, "ppp/secret"+path, payloadMap(payload), result)
		}
		var buf bytes.Buffer
		if payload != nil {
			if err := json.NewEncoder(&buf).Encode(payload); err != nil {
				return err
			}
		}
		req, e := http.NewRequestWithContext(ctx, method, t.URL+"/rest/ppp/secret"+path, &buf)
		if e != nil {
			return e
		}
		req.SetBasicAuth(t.User, t.Password)
		req.Header.Set("Content-Type", "application/json")
		res, e := client.Do(req)
		if e != nil {
			return noAccess
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return noAccess
		}
		if result != nil {
			return json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(result)
		}
		return nil
	}
	marker := "lintas-" + a.ID
	query := "?name=" + url.QueryEscape(a.Username) + "&.proplist=name,profile,comment,service,disabled,remote-address"
	for attempt := 0; attempt < 2; attempt++ {
		var found []map[string]string
		if request("GET", query, nil, &found) != nil || len(found) > 1 {
			return noAccess
		}
		if len(found) == 1 {
			row := found[0]
			if row["name"] == a.Username && row["comment"] == marker && row["profile"] == a.Offer.Profile && row["service"] == "pppoe" && row["disabled"] == "false" && (a.IP == "" || row["remote-address"] == a.IP) {
				return nil
			}
			return noAccess
		}
		if attempt == 1 {
			break
		}
		data := map[string]string{"name": a.Username, "password": password, "service": "pppoe", "profile": a.Offer.Profile, "comment": marker}
		if a.IP != "" {
			data["remote-address"] = a.IP
		}
		if request("PUT", "", data, nil) != nil {
			return noAccess
		}
	}
	return noAccess
}
func addRadius(ctx context.Context, t targetConfig, a Account, password string) error {
	db, e := sql.Open("postgres", t.DSN)
	if e != nil {
		return e
	}
	defer db.Close()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext(lower($1)))", a.Username); e != nil {
		return e
	}
	var own, exists, group bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM lp_signup WHERE username=$1 AND customer_id=$2 AND plan_name=$3 AND ip=$4),
 EXISTS(SELECT 1 FROM radcheck WHERE lower(username)=lower($1) UNION ALL SELECT 1 FROM radusergroup WHERE lower(username)=lower($1) UNION ALL SELECT 1 FROM radreply WHERE lower(username)=lower($1)),
 EXISTS(SELECT 1 FROM radgroupreply WHERE groupname=$3)`, a.Username, a.ID, a.Offer.Profile, a.IP).Scan(&own, &exists, &group)
	if e != nil || !group || exists && !own {
		return noAccess
	}
	if !own {
		if _, e = tx.ExecContext(ctx, "INSERT INTO lp_signup(username,customer_id,plan_name,ip) VALUES($1,$2,$3,$4)", a.Username, a.ID, a.Offer.Profile, a.IP); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'Cleartext-Password',':=',$2)", a.Username, password); e != nil {
			return e
		}
		if a.Offer.POP != "" {
			if _, e = tx.ExecContext(ctx, "INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'NAS-IP-Address','==',$2)", a.Username, currentTargets()[a.Offer.POP].NAS); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO radusergroup(username,groupname,priority) VALUES($1,$2,1)", a.Username, a.Offer.Profile); e != nil {
			return e
		}
		if a.IP != "" {
			if _, e = tx.ExecContext(ctx, "INSERT INTO radreply(username,attribute,op,value) VALUES($1,'Framed-IP-Address',':=',$2)", a.Username, a.IP); e != nil {
				return e
			}
		}
	}
	var ok bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM radcheck WHERE username=$1 AND attribute='Cleartext-Password') AND EXISTS(SELECT 1 FROM radusergroup WHERE username=$1 AND groupname=$2) AND ($3::text='' OR EXISTS(SELECT 1 FROM radreply WHERE username=$1 AND attribute='Framed-IP-Address' AND value=$3))`, a.Username, a.Offer.Profile, a.IP).Scan(&ok)
	if e != nil || !ok {
		return noAccess
	}
	return tx.Commit()
}

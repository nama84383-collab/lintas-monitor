package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

// Only explicitly selected accounts with an initial invoice are eligible.
func autoReady(t targetConfig) bool {
	return t.Auto && t.DSN != "" && userPattern.MatchString(t.IsolateGroup) && t.GraceDays >= 0 && t.GraceDays <= 365 && len(t.AutoUsers) > 0
}
func policyLoop() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for range tick.C {
		for name, t := range currentTargets() {
			if !autoReady(t) {
				continue
			}
			db, e := radiusDB(t)
			if e != nil {
				continue
			}
			for _, u := range t.AutoUsers {
				if !bookLock.TryLock() {
					break
				}
				b, err := readBook()
				if err == nil {
					for _, a := range b.Accounts {
						if a.External || a.Isolated || a.AutoCut || a.Offer.Router != name || a.Username != u || a.Status != "Terdaftar" || a.Offer.Mode != "radius" || a.Invoice == "" {
							continue
						}
						ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
						err = applyPolicy(ctx, db, t, a, time.Now())
						cancel()
						if err != nil {
							log.Printf("RADIUS: periksa kebijakan atau sesi invoice %s", a.Invoice)
						}
						break
					}
				}
				bookLock.Unlock()
			}
			db.Close()
		}
	}
}
func applyPolicy(ctx context.Context, db *sql.DB, t targetConfig, a Account, now time.Time) error {
	due, e := time.ParseInLocation("2006-01-02", a.Due, wib)
	if e != nil || a.Offer.Profile == t.IsolateGroup {
		return noAccess
	}
	want := a.Paid == "" && !now.Before(due.AddDate(0, 0, 1+t.GraceDays))
	return setAccess(ctx, db, t, a, want)
}
func setAccess(ctx context.Context, db *sql.DB, t targetConfig, a Account, want bool) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var isolated bool
	var pending int64
	e = tx.QueryRowContext(ctx, "SELECT isolated,pending FROM lp_access WHERE customer_id=$1 FOR UPDATE", a.ID).Scan(&isolated, &pending)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if isolated == want && pending == 0 {
		return nil
	}
	var profile string
	e = tx.QueryRowContext(ctx, `SELECT (SELECT groupname FROM radusergroup WHERE username=$1) FROM lp_signup WHERE customer_id=$2 AND username=$1 AND plan_name=$3`, a.Username, a.ID, a.Offer.Profile).Scan(&profile)
	if e != nil || (!isolated && profile != a.Offer.Profile) || (isolated && profile != t.IsolateGroup) {
		return noAccess
	}
	if isolated != want {
		next := a.Offer.Profile
		if want {
			next = t.IsolateGroup
		}
		var ok bool
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM radgroupreply WHERE groupname=$1 AND ($2=false OR (lower(attribute)='mikrotik-group' AND value<>'')))`, next, want).Scan(&ok)
		if e != nil || !ok {
			return noAccess
		}
		var count int
		var ip string
		e = tx.QueryRowContext(ctx, `SELECT count(*),coalesce(max(radacctid),0),coalesce(max(host(nasipaddress)),'') FROM radacct WHERE username=$1 AND acctstoptime IS NULL AND coalesce(acctupdatetime,acctstarttime)>now()-interval '10 minutes'`, a.Username).Scan(&count, &pending, &ip)
		if e != nil || count > 1 || count == 1 && a.Offer.POP != "" && ip != currentTargets()[a.Offer.POP].NAS || count == 1 && t.CoA[ip] == 0 {
			return noAccess
		}
		res, e := tx.ExecContext(ctx, "UPDATE radusergroup SET groupname=$1 WHERE username=$2 AND groupname=$3", next, a.Username, profile)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			return noAccess
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO lp_access(customer_id,isolated,pending) VALUES($1,$2,$3) ON CONFLICT(customer_id) DO UPDATE SET isolated=excluded.isolated,pending=excluded.pending,changed=now()`, a.ID, want, pending)
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if isolated != want {
		log.Printf("RADIUS invoice %s isolir=%t", a.Invoice, want)
	}
	if pending == 0 {
		return nil
	}
	var active bool
	e = db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM radacct WHERE radacctid=$1 AND username=$2 AND acctstoptime IS NULL)", pending, a.Username).Scan(&active)
	if e != nil {
		return e
	}
	if active && !sendSession(ctx, db, t, pending, a.Username, "disconnect", "") {
		return noAccess
	}
	_, e = db.ExecContext(ctx, "UPDATE lp_access SET pending=0 WHERE customer_id=$1 AND pending=$2", a.ID, pending)
	return e
}

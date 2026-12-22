package main

import (
	"context"
	"errors"
	"time"
)

var planErr = errors.New("Periksa kepemilikan akun, status offline, POP, metode dan izin SQL. Bila profil sudah berubah, ulangi dengan paket tujuan yang sama.")

// Account ownership and the old or intended new profile must both match.
// Repeating after an interrupted local save therefore converges on the same plan.
func switchPackage(a Account, p Offer) error {
	old := a.Offer
	t := currentTargets()[old.POP]
	r := currentTargets()[old.Router]
	if a.External || a.Status != "Terdaftar" || a.Isolated || a.Held || a.AutoCut || a.Pending != "" || old.POP == "" || old.POP != p.POP || old.Mode != p.Mode || old.Router != p.Router || old.ID == p.ID || p.Disabled || a.Commission > p.Price || t.NAS == "" || r.Auto && containsUser(r.AutoUsers, a.Username) {
		return planErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if e := p.syncPlan(ctx); e != nil {
		return e
	}
	active, e := t.sessions(ctx, a.Username)
	if e != nil || len(active) != 0 {
		return errors.New("Pastikan API bisa dijangkau dan sesi pelanggan sudah offline")
	}
	rows, e := t.secrets(ctx, a.Username)
	if e != nil {
		return planErr
	}
	if p.Mode == "lokal" {
		if len(rows) != 1 {
			return planErr
		}
		s := rows[0]
		if !rosID.MatchString(s[".id"]) || s["comment"] != "lintas-"+a.ID || s["service"] != "pppoe" || s["name"] != a.Username || s["profile"] != old.Profile && s["profile"] != p.Profile {
			return planErr
		}
		if s["profile"] != p.Profile && t.call(ctx, "PATCH", "ppp/secret/"+s[".id"], row{"profile": p.Profile}, nil) != nil {
			return planErr
		}
		v, e := t.secrets(ctx, a.Username)
		if e != nil || len(v) != 1 || v[0][".id"] != s[".id"] || v[0]["profile"] != p.Profile {
			return planErr
		}
		return nil
	}
	if len(rows) > 0 {
		return planErr
	}
	db, e := radiusDB(r)
	if e != nil {
		return planErr
	}
	defer db.Close()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return planErr
	}
	defer tx.Rollback()
	var current string
	if tx.QueryRowContext(ctx, `SELECT plan_name FROM lp_signup WHERE username=$1 AND customer_id=$2 AND NOT EXISTS (SELECT 1 FROM lp_access WHERE customer_id=$2 AND (isolated OR pending<>0)) AND NOT EXISTS (SELECT 1 FROM radacct WHERE username=$1 AND acctstoptime IS NULL AND coalesce(acctupdatetime,acctstarttime)>now()-interval '10 minutes') FOR UPDATE`, a.Username, a.ID).Scan(&current) != nil || current != old.Profile && current != p.Profile {
		return planErr
	}
	var count int
	if tx.QueryRowContext(ctx, "SELECT count(*) FROM radusergroup WHERE username=$1", a.Username).Scan(&count) != nil || count != 1 {
		return planErr
	}
	res, e := tx.ExecContext(ctx, "UPDATE radusergroup SET groupname=$1 WHERE username=$2 AND groupname=$3", p.Profile, a.Username, current)
	if e != nil {
		return planErr
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return planErr
	}
	if _, e = tx.ExecContext(ctx, "UPDATE lp_signup SET plan_name=$1 WHERE username=$2 AND customer_id=$3", p.Profile, a.Username, a.ID); e != nil || tx.Commit() != nil {
		return planErr
	}
	return nil
}

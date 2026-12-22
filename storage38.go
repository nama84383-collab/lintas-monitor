package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var billingDB *sql.DB
var bookCache struct {
	sync.Mutex
	data  []byte
	until time.Time
}

func usePostgres() error {
	name := os.Getenv("LP_BILLING")
	if name == "" {
		if fileExists(".billing-pg") {
			return errors.New("LP_BILLING belum aktif")
		}
		return nil
	}
	db, e := radiusDB(currentTargets()[name])
	if e != nil {
		return e
	}
	if e = importBilling(db); e != nil {
		db.Close()
		return e
	}
	billingDB = db
	return os.WriteFile(".billing-pg", []byte(name), 0600)
}
func importBilling(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(8843901)"); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM lp_state WHERE name='book')").Scan(&exists); e != nil {
		return e
	}
	if exists {
		var n int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM lp_state WHERE name='staff'").Scan(&n); e != nil || n != 1 {
			return invalidFinance
		}
		return tx.Commit()
	}
	if fileExists(".billing-pg") {
		return invalidFinance
	}
	b, e := readBook()
	if e != nil {
		return e
	}
	m, e := readStaff()
	if e != nil {
		return e
	}
	for key, value := range map[string]any{"book": b, "staff": m} {
		data, e := json.Marshal(value)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO lp_state(name,payload) VALUES($1,$2::jsonb)", key, string(data)); e != nil {
			return e
		}
	}
	files, e := filepath.Glob(filepath.Join(filepath.Dir(bookFile), "qris-*.png"))
	if e != nil {
		return e
	}
	for _, file := range files {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "qris-"), ".png")
		if !idPattern.MatchString(id) {
			continue
		}
		data, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO lp_images(id,data) VALUES($1,$2)", id, data); e != nil {
			return e
		}
	}
	for _, a := range b.Accounts {
		if a.QR != "" && !fileExists(qrPath(a.QR)) {
			return invalidFinance
		}
	}
	return tx.Commit()
}
func stateRead(name, file string) ([]byte, error) {
	if billingDB == nil {
		return os.ReadFile(file)
	}
	if name == "book" {
		bookCache.Lock()
		defer bookCache.Unlock()
		if time.Now().Before(bookCache.until) {
			return bookCache.data, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var data []byte
	e := billingDB.QueryRowContext(ctx, "SELECT payload FROM lp_state WHERE name=$1", name).Scan(&data)
	if name == "book" && e == nil {
		bookCache.data = data
		bookCache.until = time.Now().Add(5 * time.Second)
	}
	return data, e
}
func stateSave(name string, value any) error {
	data, e := json.Marshal(value)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, e := billingDB.ExecContext(ctx, "UPDATE lp_state SET payload=$2::jsonb,updated=now() WHERE name=$1", name, string(data))
	if name == "book" {
		bookCache.Lock()
		bookCache.until = time.Time{}
		bookCache.Unlock()
	}
	if e != nil {
		return e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return invalidFinance
	}
	return nil
}
func saveStaff(m map[string]Staff) error {
	if billingDB == nil {
		return atomicJSON(staffFile, m)
	}
	return stateSave("staff", m)
}
func readImage(id string) ([]byte, error) {
	if billingDB == nil {
		return os.ReadFile(qrPath(id))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var raw []byte
	e := billingDB.QueryRowContext(ctx, "SELECT data FROM lp_images WHERE id=$1", id).Scan(&raw)
	return raw, e
}
func saveImage(id string, b []byte) error {
	if billingDB == nil {
		return os.WriteFile(qrPath(id), b, 0600)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_, e := billingDB.ExecContext(ctx, "INSERT INTO lp_images(id,data) VALUES($1,$2)", id, b)
	return e
}

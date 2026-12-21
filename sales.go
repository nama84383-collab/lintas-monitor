package main

import (
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"os"
	"time"
)

type salesSession struct {
	Name  string
	Until time.Time
}

var salesSessions = map[string]salesSession{}

func salesLogin(w http.ResponseWriter, r *http.Request, name, password string) bool {
	var hashes map[string]string
	if !userPattern.MatchString(name) || len(password) > 72 || json.Unmarshal([]byte(os.Getenv("LP_SALES")), &hashes) != nil || bcrypt.CompareHashAndPassword([]byte(hashes[name]), []byte(password)) != nil {
		return false
	}
	for k, s := range salesSessions {
		if time.Now().After(s.Until) || s.Name == name {
			delete(salesSessions, k)
		}
	}
	token := key()
	salesSessions[token] = salesSession{name, time.Now().Add(30 * time.Minute)}
	http.SetCookie(w, &http.Cookie{Name: "lp2", Value: token, Path: "/", HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode})
	failures = 0
	next = time.Time{}
	return true
}
func salesAllowed(b Book, q Order, name string) bool {
	if q.Action == "list" {
		return true
	}
	if q.Action != "draft" && q.Action != "submit" {
		return false
	}
	for _, a := range b.Accounts {
		if a.ID == q.Customer.ID {
			return a.Sales == name && a.Status == "Draf"
		}
	}
	return true
}

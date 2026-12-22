package main

import (
	"bytes"
	"crypto/subtle"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var bootstrap string
var idle time.Time
var failures int

func prepareLogin() error {
	if cfg.Hash != "" {
		os.Remove("first-login.txt")
		return nil
	}
	b, e := os.ReadFile("first-login.txt")
	if os.IsNotExist(e) {
		b = []byte(key()[:24] + "\n")
		e = os.WriteFile("first-login.txt", b, 0600)
	}
	if e != nil {
		return e
	}
	bootstrap = strings.TrimSpace(string(b))
	if len(bootstrap) < 12 {
		return os.ErrInvalid
	}
	return nil
}
func validPassword(p string) bool {
	if len(p) > 72 {
		return false
	}
	if cfg.Hash == "" {
		return bootstrap != "" && subtle.ConstantTimeCompare([]byte(p), []byte(bootstrap)) == 1
	}
	return bcrypt.CompareHashAndPassword([]byte(cfg.Hash), []byte(p)) == nil
}
func rejectLogin(w http.ResponseWriter) {
	failures++
	next = time.Now().Add(time.Second * time.Duration(1<<min(failures, 6)))
	http.Error(w, "Kredensial tidak sesuai.", 401)
}
func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://")
}
func allowed(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
		port = ""
	}
	if !strings.EqualFold(u.Hostname(), host) || (port != "" && port != u.Port()) {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1")
}
func newSession(w http.ResponseWriter, r *http.Request) {
	failures = 0
	next = time.Time{}
	session = key()
	until = time.Now().Add(8 * time.Hour)
	idle = time.Now().Add(30 * time.Minute)
	http.SetCookie(w, &http.Cookie{Name: "lp2", Value: session, Path: "/", HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode})
}
func clearLogin(w http.ResponseWriter, r *http.Request) {
	session = ""
	http.SetCookie(w, &http.Cookie{Name: "lp2", MaxAge: -1, Path: "/", Secure: secureRequest(r), HttpOnly: true, SameSite: http.SameSiteStrictMode})
}
func homepage(w http.ResponseWriter) {
	nonce := key()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'unsafe-inline'; worker-src 'self'; manifest-src 'self'; img-src 'self' data: https://tile.openstreetmap.org; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
	w.Write(bytes.ReplaceAll(page, []byte("<script>"), []byte("<script nonce=\""+nonce+"\">")))
}

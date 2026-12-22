package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

//go:embed console38.js
var consoleJS []byte

//go:embed console38.html
var consoleHTML []byte

const manifest = `{"name":"Lintas Persada Pelanggan","short_name":"Lintas","start_url":"/pelanggan","scope":"/pelanggan","display":"standalone","theme_color":"#4239b7","background_color":"#f7f9fc","icons":[{"src":"/app192.png","sizes":"192x192","type":"image/png"},{"src":"/app512.png","sizes":"512x512","type":"image/png"}]}`
const sw = `self.addEventListener('install',e=>e.waitUntil(self.skipWaiting()))
self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()))
self.addEventListener('fetch',e=>{
 if(e.request.mode==='navigate'&&new URL(e.request.url).pathname==='/pelanggan'){
 e.respondWith(fetch(e.request).catch(()=>new Response('<meta name="viewport" content="width=device-width, initial-scale=1"><body style="font:17px system-ui;padding:10%;color:#28246a"><h2>Lintas Persada</h2><p>Perangkat sedang offline. Sambungkan internet untuk melihat status terbaru.</p><a href="/pelanggan">Coba lagi</a>',{headers:{'Content-Type':'text/html; charset=utf-8'}})))
 }
})`

func appIcon(w http.ResponseWriter, n int) {
	p := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := color.RGBA{65, 55, uint8(145 + 80*y/n), 255}
			i, j := x*100/n, y*100/n
			if i >= 27 && i < 40 && j >= 21 && j < 77 || j >= 64 && j < 77 && i >= 27 && i < 75 {
				c = color.RGBA{255, 255, 255, 255}
			}
			if (i-65)*(i-65)+(j-34)*(j-34) < 96 {
				c = color.RGBA{81, 238, 202, 255}
			}
			p.SetRGBA(x, y, c)
		}
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public,max-age=86400")
	png.Encode(w, p)
}
func publicUI(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	switch r.URL.Path {
	case "/pelanggan":
		homepage(w)
	case "/manifest.webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Write([]byte(manifest))
	case "/customer-sw.js":
		w.Header().Set("Content-Type", "application/javascript")
		w.Write([]byte(sw))
	case "/app192.png":
		appIcon(w, 192)
	case "/app512.png":
		appIcon(w, 512)
	default:
		if r.Header.Get("X-Lintas") != "" || r.URL.Path == "/" || r.URL.Path == "/healthz" {
			return false
		}
		if r.URL.Path == "/api" && !strings.Contains(r.Header.Get("Accept"), "text/html") {
			return false
		}
		code, title, desc := 404, "Halaman tidak ditemukan", "Periksa alamat halaman atau kembali ke beranda."
		switch r.URL.Path {
		case "/403", "/finance", "/api", "/network", "/customers", "/staff", "/radius", "/tickets", "/history", "/gateway":
			code, title, desc = 403, "Akses terbatas", "Masuk menggunakan akun yang memiliki izin untuk halaman ini."
		case "/500", "/error":
			code, title, desc = 500, "Layanan sedang bermasalah", "Tunggu sebentar dan periksa status layanan sebelum mengulang transaksi."
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none';style-src 'unsafe-inline';frame-ancestors 'none'")
		w.WriteHeader(code)
		fmt.Fprintf(w, `<!doctype html><html lang=id><meta name=viewport content="width=device-width,initial-scale=1"><title>%d · Lintas Persada</title><style>body{margin:0;background:radial-gradient(ellipse at top,#e2e4ff,#f5f6fa 65%%);min-height:100vh;display:grid;place-items:center;color:#182038;font:16px system-ui}main{padding:40px;margin:16px;background:white;border-radius:26px;max-width:410px;box-shadow:0 18px 80px #35307818;animation:pop .35s ease}small{font-weight:800;letter-spacing:2px}b{font-size:clamp(64px,20vw,116px);display:block;color:#5046db;letter-spacing:-5px}h1{font-size:24px;margin:0}p{color:#646c84;line-height:1.65}a{display:inline-block;color:white;background:#5146da;border-radius:12px;padding:13px 18px;text-decoration:none;margin-top:8px}@keyframes pop{from{opacity:0;transform:translateY(12px)}}@media(prefers-reduced-motion:reduce){main{animation:none}}</style><main><small>LINTAS PERSADA</small><b>%d</b><h1>%s</h1><p>%s</p><a href="/">Kembali ke beranda →</a></main></html>`, code, code, title, desc)
	}
	return true
}

type graphEntry struct {
	data    []byte
	storage string
	until   time.Time
}

var graphs = map[string]graphEntry{}
var graphMu sync.Mutex

func cachedGraph(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if len(q.Get("n")) > 512 {
		http.Error(w, "Nama terlalu panjang", 400)
		return
	}
	id := "graph:" + digestToken(strings.Join([]string{q.Get("id"), q.Get("n"), q.Get("h")}, "\x00"))
	v, err, _ := flights.Do(id, func() (any, error) {
		graphMu.Lock()
		g, ok := graphs[id]
		graphMu.Unlock()
		if ok && time.Now().Before(g.until) {
			return g, nil
		}
		rec := httptest.NewRecorder()
		graph(rec, r)
		if rec.Code != 200 {
			return nil, noAccess
		}
		ttl := 10 * time.Second
		if q.Get("h") == "720" || q.Get("h") == "168" {
			ttl = time.Minute
		}
		g = graphEntry{bytes.Clone(rec.Body.Bytes()), rec.Header().Get("X-Storage"), time.Now().Add(ttl)}
		if len(g.data) < 512000 {
			graphMu.Lock()
			if len(graphs) >= 16 {
				clear(graphs)
			}
			graphs[id] = g
			graphMu.Unlock()
		}
		return g, nil
	})
	if err != nil {
		http.Error(w, "Grafik gagal dimuat", 400)
		return
	}
	g := v.(graphEntry)
	if g.storage != "" {
		w.Header().Set("X-Storage", g.storage)
	}
	w.Write(g.data)
}

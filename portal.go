package main

import (
	"log"
	"net/http"
	"time"
)

func portal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	w.Write([]byte(`<!doctype html><html lang="id"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Akses sementara dibatasi · Lintas Persada</title><style>body{margin:0;background:#f1f5fa;color:#152c4a;font:17px/1.6 system-ui;display:grid;min-height:100vh;place-items:center}main{max-width:27rem;margin:1rem;padding:2rem;background:white;border-radius:22px;box-shadow:0 10px 40px #132b4912}b{color:#08675a;letter-spacing:.15em;font-size:.8rem}h1{font-size:1.8rem;line-height:1.2}small{color:#456}</style><main><b>LINTAS PERSADA</b><h1>Akses internet sementara dibatasi</h1><p>Silakan hubungi admin Lintas Persada untuk memeriksa status layanan dan tagihan Anda.</p><small>Jika sudah membayar, siapkan nomor pelanggan dan bukti pembayaran. Jangan berikan password PPPoE kepada siapa pun.</small></main></html>`))
}
func startPortal() {
	for {
		s := http.Server{Addr: "172.16.50.6:5000", Handler: http.HandlerFunc(portal), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
		if s.ListenAndServe() != nil {
			log.Print("Portal tidak bisa mendengarkan di 172.16.50.6:5000. Periksa IP atau layanan lain.")
		}
		time.Sleep(time.Minute)
	}
}

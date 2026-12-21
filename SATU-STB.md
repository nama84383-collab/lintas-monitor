# Lintas Persada · satu STB, satu perintah

[Konfigurasi tambahan v3.6.0 dan upgrade dari v3.5.2](POP.md)

Untuk Armbian Debian 12 Bookworm ARM64 atau ARMHF dengan systemd. Paket ini menggabungkan panel Lintas v3.6.0, FreeRADIUS 3 dan PostgreSQL pada satu mesin. Proses tetap terpisah supaya pembaruan panel tidak ikut memulai ulang server autentikasi. MongoDB hanya digunakan untuk histori jika telah dikonfigurasi. Tidak diperlukan tag aplikasi baru untuk memasang layanan sistem ini.

## Sebelum mulai

- Cadangkan /etc/lintas-v2.env, /etc/lintas-github.env, /var/lib/lintas-v2 dan konfigurasi serta database RADIUS yang sudah ada secara privat. Jangan kirim isi file rahasia ke chat.
- Batasi UDP 1812 (autentikasi) dan 1813 (accounting) ke IP sumber router/NAS melalui LAN atau VPN. Jangan teruskan port itu ke internet. Gunakan IP STB yang stabil. Pastikan tidak ada server lain yang memakai port tersebut.
- Butuh internet untuk paket Debian. Instalasi pertama menambah PostgreSQL dan FreeRADIUS, membuat database lp_radius beserta akun SQL, mengatur SQL lokal, lalu memulai ulang panel. Jalankan saat pemeliharaan. Jika panel sudah ada, gunakan v3.5.0 atau lebih baru supaya menu RADIUS tersedia.
- Perintah dijalankan sebagai root. Ekstrak ZIP ke direktori baru agar file lama tidak tertimpa. Contoh di bawah mengasumsikan ZIP ada di /root.

## Instalasi

    cd /root
    unzip Lintas-STB-All-in-One.zip
    cd /root/lintas-stb
    bash install-all.sh --check
    bash install-all.sh

Pemeriksaan awal tidak memasang layanan. Untuk panel lama, skrip mempertahankan binary, akun dan konfigurasi lama. Jika belum ada panel, ZIP menyertakan binary ARM dan mengatur histori RAM serta repo nama84383-collab/lintas-monitor. Untuk login pertama saja, baca /var/lib/lintas-v2/first-login.txt di terminal pribadi dan ganti password awal. Gunakan HTTPS atau SSH tunnel untuk panel.

Jika FreeRADIUS, PostgreSQL dan Lintas **sudah terpasang dan terhubung di STB**, gunakan perintah berikut sebagai pengganti instalasi baru. Mode ini memasang target dan perintah kontrol, tanpa menimpa konfigurasi RADIUS atau database. Dibutuhkan freeradius-utils, pg_isready, Python 3 dan StatusSecret lokal untuk pemeriksaan lengkap.

    bash install-all.sh --existing

Jika hanya sebagian terpasang atau LP_TARGETS sudah berisi DSN, jangan hapus data lama. Ikuti RADIUS.md untuk menghubungkan layanan yang ada lebih dahulu. Jika pemasangan terhenti, periksa log dan cadangan /root/lintas-radius.* sebelum melanjutkan. Skrip tidak memulihkan perubahan paket secara otomatis.

## Pengoperasian

| Perintah | Efek |
| --- | --- |
| lintas start | Menyalakan seluruh layanan dan memeriksa kondisi |
| lintas status | Memeriksa unit, PostgreSQL lokal port 5432, healthz panel dan Status-Server UDP 1812 |
| lintas restart | Memulai ulang panel dan FreeRADIUS. Autentikasi dapat terhenti sebentar |
| lintas stop | Menghentikan panel dan FreeRADIUS. PostgreSQL dibiarkan hidup untuk layanan lain |
| systemctl restart lintas-v2 | Hanya memulai ulang panel |
| journalctl -u lintas-v2 -u freeradius -n 60 --no-pager | Melihat log lokal. Samarkan data pelanggan dan rahasia sebelum berbagi |

Target lintas.target aktif otomatis saat boot. Pemeriksaan Status-Server membaca StatusSecret untuk localhost dari LP_TARGETS di /etc/lintas-v2.env. Tes ini tidak menjamin konfigurasi NAS atau login pelanggan sudah benar. Jika tes gagal, cek systemctl status freeradius, jalankan Tes SQL dan Tes FreeRADIUS di panel. pg_isready memeriksa ketersediaan server, bukan izin akun SQL.

## Sambungkan satu router dahulu

1. Admin → RADIUS → rad1 → Tes SQL dan Tes FreeRADIUS.
2. Buka NAS → Tambah NAS. Gunakan IP sumber **router** dan shared secret unik yang sama di MikroTik. Misalnya router 172.16.50.1 mengirim ke STB 172.16.50.6 bila alamat tersebut masih sesuai. Validasi dengan freeradius -XC dan restart FreeRADIUS pada waktu pemeliharaan untuk memuat NAS.
3. Di router, atur server PPP RADIUS ke IP STB, port 1812/1813 dan accounting interim 1–5 menit. Hindari perubahan menyeluruh sebelum menguji satu akun. Periksa konflik PPP Secret lokal.
4. Buat grup dan paket, kemudian uji login, accounting Start, Interim dan Stop. Periksa sesi di panel. Isolir otomatis tetap nonaktif secara default. Lihat RADIUS.md sebelum mengaktifkannya.

File layanan terpasang di /etc/systemd/system/lintas.target dan dua berkas 50-lintas.conf di direktori freeradius.service.d serta lintas-v2.service.d. Perintah ada di /usr/local/sbin/lintas. Menu update GitHub hanya mengubah binary aplikasi. Installer ini dijalankan sekali dari ZIP atau checkout terkini.

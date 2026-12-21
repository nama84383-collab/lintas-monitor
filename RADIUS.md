# RADIUS · Lintas Persada v3.5.0

Masuk sebagai **Admin → RADIUS**. Menu tetap muncul saat belum ada database. Sales tidak diberi akses ke API ini. Nomor versi bisa diperiksa dengan `curl -sSI http://127.0.0.1:8088/healthz | grep -i x-version`. Demo HTML menggunakan data rekaan dan tidak mengirim paket ke jaringan.

## Lokasi file di STB

| Lokasi | Isi |
|---|---|
| /root/lintas-v3/ | Direktori bila ZIP diekstrak di /root. Berisi install-radius.sh, radius-signup.sql, sumber Go dan panduan ini. Clone lama bisa berada di /root/lintas-monitor/. |
| /etc/lintas-v2.env | Konfigurasi LP_TARGETS serta MONGO_URI atau LP_SALES bila ada. Batasi ke root dengan mode 600. |
| /etc/freeradius/3.0/mods-available/sql | Konfigurasi PostgreSQL dan read_clients untuk NAS |
| /etc/freeradius/3.0/clients.conf | Secret client localhost untuk Tes FreeRADIUS |
| /var/lib/lintas-v2/customers.json | Data pelanggan dan invoice awal |
| /var/lib/lintas-v2/versions.json | Versi aktif dan cadangan yang dikelola supervisor |

Update aplikasi melalui dashboard mengganti binary saja. Script pemasangan dan berkas SQL berada di ZIP atau checkout Git. Jangan menjalankan ulang install.sh pada layanan V3 yang sudah aktif. Cadangkan data, konfigurasi layanan dan PostgreSQL sebelum perubahan. Rollback aplikasi tidak memulihkan grup SQL, sesi atau konfigurasi FreeRADIUS.

## Instalasi satu perintah

Untuk panel dan server lokal dalam satu grup systemd gunakan [SATU-STB.md](SATU-STB.md). Petunjuk di bawah untuk memasang server terpisah tanpa target gabungan.

## STB baru tanpa FreeRADIUS dan tanpa LP_TARGETS

Khusus Debian 12 Bookworm dengan Lintas sudah terpasang dan systemd. Batasi akses UDP 1812 dan 1813 pada firewall ke NAS tepercaya melalui LAN atau VPN terlebih dahulu. Pastikan ruang disk dan RAM tersedia. Script menginstal paket PostgreSQL, FreeRADIUS dan radclient, membuat database baru lp_radius serta dua akun layanan dan merestart layanan Lintas. Jalankan pada waktu pemeliharaan. Belum diuji end-to-end pada STB fisik.

Dari folder paket sebagai root, jalankan pemeriksaan terlebih dahulu.

```bash
cd /root/lintas-v3
bash install-radius.sh
```

Jika pemeriksaan lolos dan mesin memang instalasi baru, jalankan

```bash
bash install-radius.sh --install
systemctl is-active freeradius postgresql lintas-v2
```

Buka RADIUS → rad1 → Tes SQL → Tes FreeRADIUS. Tes SQL memeriksa PostgreSQL. Tes FreeRADIUS mengirim Status-Server ke 127.0.0.1 port 1812 menggunakan secret localhost. Tes ini tidak memeriksa password pelanggan atau koneksi NAS. Periksa login satu akun lab dan Accounting Start, Interim serta Stop sebelum migrasi. Jika instalasi terputus, periksa log dan salinan konfigurasi di /root/lintas-radius.*. Jangan hapus instalasi lama untuk melewati pemeriksaan.

## Instalasi lama atau database terpisah

1. Pertahankan LP_TARGETS dan semua entri yang ada. Jika v3.4 sudah terhubung ke SQL, panel dapat membaca tabel standar tanpa menjalankan installer. Gunakan FreeRADIUS 3 dengan skema PostgreSQL standar. Untuk pendaftaran dan kebijakan invoice, jalankan radius-signup.sql terhadap database tersebut sebagai pengelola, misalnya `runuser -u postgres -- psql -v ON_ERROR_STOP=1 -d NAMA_DATABASE < radius-signup.sql`. Skrip hanya menambahkan tabel yang belum ada.
2. Akun panel memerlukan SELECT pada radacct, radgroupcheck, radusergroup, radgroupreply, radcheck, radreply, nas, lp_signup dan lp_access serta kolom username,reply,authdate di radpostauth. Beri INSERT pada nas, radgroupreply, radcheck, radreply, radusergroup, lp_signup, lp_access dan USAGE sequence terkait. Untuk edit NAS beri UPDATE nas. Isolir membutuhkan UPDATE radusergroup dan lp_access. Jangan gunakan akun superuser untuk aplikasi.
3. Untuk NAS SQL aktifkan read_clients di modul SQL. Pastikan situs aktif memanggil SQL di authorize, accounting, post-auth dan Post-Auth-Type REJECT. Hindari pencatatan password di radpostauth. Pasang freeradius-utils di STB untuk Status-Server, CoA dan Disconnect.
4. Contoh satu baris di /etc/lintas-v2.env untuk database lokal. Ganti semua nilai contoh. Gabungkan objek JSON jika telah ada LP_TARGETS. Jangan mengirim secret ke chat atau GitHub. Untuk database eksternal gunakan TLS verify-full. StatusSecret hanya diperlukan untuk tes layanan di localhost.

```ini
LP_TARGETS='{"rad1":{"DSN":"postgres://USER:PASSWORD@127.0.0.1:5432/DB?sslmode=disable&connect_timeout=4","StatusSecret":"GANTI_SECRET_LOCALHOST","CoA":{"172.16.50.1":3799}}}'
```

Setelah mengubah env jalankan `chmod 600 /etc/lintas-v2.env && systemctl restart lintas-v2`. Jika server RADIUS berada di mesin lain, Tes FreeRADIUS tetap menguji localhost saja.

## Urutan aktivasi

1. Pilih NAS → Tambah NAS. Isi IP sumber privat yang benar-benar dipakai router, nama singkat dan shared secret acak 16–128 karakter. Contoh pembuatan secret di STB dengan `openssl rand -hex 24`. Gunakan nilai yang sama di MikroTik. Mengosongkan secret saat edit mempertahankan nilai lama. Hindari duplikasi definisi statis di clients.conf.
2. Simpan, uji konfigurasi dengan `freeradius -XC` secara lokal dan restart FreeRADIUS saat pemeliharaan agar NAS SQL dimuat. Jangan bagikan output konfigurasi karena dapat memuat rahasia. Konfigurasikan PPP RADIUS dan accounting di NAS dengan interim 1–5 menit. Periksa akun lokal yang memiliki username sama.
3. Di Grup paket buat grup misalnya rumah20 dengan batas 5M/20M. Di Pelanggan → Kelola paket pilih FreeRADIUS, kode server rad1 dan profil rumah20. Buat satu akun uji melalui Tambah Cepat.
4. Sesi menampilkan baris radacct tanpa Stop, termasuk kemungkinan sesi usang. Hanya data dalam 10 menit terakhir diberi tanda Baru. Angka unggah dan unduh adalah total per sesi dari sisi pelanggan. Daftar dibatasi 500 baris dan 50 penolakan terakhir. Klik Muat ulang setelah perubahan.
5. Disconnect dan CoA membutuhkan alamat NAS di objek CoA dan port yang sama dengan incoming RADIUS pada NAS. Batasi akses incoming dari alamat STB. Gunakan secret dan IP NAS yang sesuai tabel nas. CoA hanya mengirim Mikrotik-Rate-Limit sementara. ACK berarti NAS menerima permintaan. Pastikan perubahan aktual lewat accounting dan router. Tidak ada perintah hapus PPP Secret.

## Isolir sukarela untuk invoice pertama

Nonaktif secara bawaan. Fitur ini belum menghasilkan tagihan bulanan berulang. Hanya pelanggan berstatus Terdaftar yang dibuat Lintas menggunakan FreeRADIUS dengan invoice pertama dan nama yang disebut eksplisit dapat diproses. Jangan mengaktifkan untuk pelanggan lama tanpa pemeriksaan.

- Siapkan profil akses terbatas di MikroTik termasuk aturan IPv4 dan IPv6 serta pengecualian portal pembayaran. Siapkan grup SQL khusus dengan balasan Mikrotik-Group yang menunjuk profil tersebut. Grup kecepatan biasa tidak cukup. Uji pembatasan dan pemulihan manual lebih dahulu.
- Untuk pilot satu pelanggan uji, tambahkan properti berikut di dalam objek rad1 di samping DSN dan CoA. Gunakan username lab yang benar.

```json
{"Auto":true,"AutoUsers":["uji-pppoe"],"GraceDays":2,"IsolateGroup":"isolir"}
```

- Pemeriksaan berjalan tiap menit. Jatuh tempo 10 Januari dengan dua hari tenggang mulai diproses pada 13 Januari pukul 00.00 WIB. Proses memeriksa pemilik akun, grup saat ini dan sesi yang masih baru. Jika terdapat beberapa sesi baru atau grup tidak sesuai, cek manual. Jika tidak ada sesi baru, grup berlaku pada login selanjutnya.
- Setelah pergantian grup, Disconnect hanya menargetkan ID sesi yang tercatat. Kegagalan ACK dicoba ulang saat pemeriksaan berikutnya. Periksa `journalctl -u lintas-v2 -n 50` untuk kesalahan. Ketika Admin mencatat lunas penuh, grup paket lama dipulihkan pada putaran berikutnya bagi pelanggan yang tetap terdaftar di AutoUsers. Perangkat pelanggan harus terkoneksi ulang.
- Mematikan Auto atau menghapus username dari daftar menghentikan pemeriksaan termasuk pemulihan. Pastikan grup normal telah kembali lebih dulu. Jika perlu hentikan otomatisasi segera, ubah Auto menjadi false dan restart lintas-v2, lalu periksa radusergroup serta lp_access secara manual.

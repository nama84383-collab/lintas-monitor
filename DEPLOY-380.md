# Lintas Persada v3.8.0 untuk STB

## Upgrade dari v3.6.0 atau v3.7.0

Sediakan waktu pemeliharaan dan ruang disk untuk dump PostgreSQL, salinan data lama serta dua binary ARM. Jangan jalankan install-all.sh di STB yang sudah aktif. Simpan cadangan eksternal dan hentikan input pembayaran selama migrasi. Cek IP LAN STB dan status awal.

```bash
lintas status
df -h /var/lib /root
curl -I http://172.16.50.6:5000/
```

**Jalur ZIP**. Salin Lintas-V3.8.0.zip lewat SFTP ke /root. Gunakan ZIP utuh yang berisi binary dan SHA256SUMS.

```bash
cd /root
dest=$(mktemp -d /root/lintas380.XXXXXX) &&
unzip -q Lintas-V3.8.0.zip -d "$dest" &&
cd "$dest/lintas-stb" &&
bash deploy-380.sh
```

**Jalur GitHub**. Sesudah tag v3.8.0 diterbitkan dan GitHub Actions selesai, perbarui binary dari panel lalu cek v3.8.0 aktif. Untuk mengaktifkan PostgreSQL jalankan satu kali sebagai root.

```bash
cd /root
git clone --depth 1 --branch v3.8.0 https://github.com/nama84383-collab/lintas-monitor.git lintas-setup380 &&
cd lintas-setup380 &&
bash deploy-380.sh
```

Updater web tidak memiliki izin membuat skema PostgreSQL. Sebelum skrip dijalankan billing masih memakai penyimpanan lama. Skrip mengharuskan rad1 lokal dari installer Lintas, membuat cadangan privat di /root/lintas380-backup.*, memasang tabel dan mengatur LP_BILLING=rad1. Cadangan dump pramigrasi mengecualikan sampel trafik untuk menghemat disk. Riwayat trafik yang ada tetap di server. Panel restart, password lama tetap digunakan. Tidak ada perintah mengubah MikroTik, FreeRADIUS, OLT, Nginx atau web Python port 5000 pada skrip ini.

## Verifikasi sebelum menerima pembayaran

```bash
lintas status
runuser -u postgres -- psql -d lp_radius -c "SELECT name,updated FROM lp_state"
runuser -u postgres -- psql -d lp_radius -c "SELECT count(*) FROM lp_images"
curl -I http://172.16.50.6:5000/
```

Cocokkan jumlah pelanggan dan invoice, uji akun staf, buka satu QRIS statis dan periksa menu Router & POP. Penyimpanan billing harus menunjukkan PostgreSQL. Pelanggan, paket, invoice, komisi, tiket, inventaris, peta, notifikasi dan audit masuk ke dokumen JSONB book. Akun staf ada di dokumen staff. Media masuk ke lp_images. Penulisan mengganti dokumen utuh, sehingga rancangan ini ditujukan untuk satu instance dan skala STB kecil. Konfigurasi admin, SNMP, koneksi dan rahasia integrasi disimpan terpisah di STB. Data transaksi lama di file tidak dihapus.

Jangan menonaktifkan LP_BILLING atau kembali ke versi lama setelah ada transaksi baru. Penanda .billing-pg mencegah aplikasi baru diam-diam memakai JSON lama saat database tidak tersedia. Periksa `journalctl -u lintas-v2 -n 60` bila gagal. Pulihkan dump di database terpisah untuk rekonsiliasi dahulu. Rollback binary lama tidak mengembalikan transaksi PostgreSQL. Pertahankan backup privat konfigurasi /etc/lintas-v2.env dan direktori /var/lib/lintas-v2 termasuk routers38.json. Jangan kirim file ini ke GitHub atau chat.

## Router dan POP

Masuk sebagai admin. Pilih Router & POP → Tambah POP. Masukkan kode unik, IP NAS yang bisa dijangkau STB, port, akun khusus, CA PEM bila sertifikat privat, gateway PPP, nama dan rentang pool yang belum dipakai. Gunakan API-SSL port 8729 untuk RouterOS 6/7 atau REST HTTPS port 443 untuk RouterOS 7. Siapkan layanan TLS di router dan pastikan sertifikat mencakup IP NAS. Batasi akses ke IP STB. RouterOS tanpa sertifikat atau dengan API plaintext tidak didukung. Jangan menempelkan private key.

Tes koneksi membaca identitas router. Simpan setelah cocok. Uji izin tulis dengan satu pelanggan uji. POP baru bisa dibuat, diedit dan dihapus melalui panel. POP yang masih digunakan paket terkunci untuk perubahan alamat dan pool. POP lama dari LP_TARGETS tetap dikelola environment. Penghapusan koneksi tidak menghapus akun atau profil di perangkat. Menautkan rad1 belum mendaftarkan NAS di database. Gunakan RADIUS → NAS untuk pengaturan shared secret dan siapkan AAA, accounting, Disconnect serta firewall sesuai POP.md. Jangan menimpa profil lama. Pastikan isolir dan pemulihan berjalan di satu akun sebelum aktivasi lebih luas.

Topologi membaca IP Neighbor pada router yang didaftarkan. Tampilan menunjukkan tetangga yang diketahui, tidak menebak sambungan pasif. Sesi PPPoE dicache 20 detik, topologi 120 detik, error router 4 detik, grafik 10–60 detik dan pembacaan dokumen billing 5 detik. Permintaan identik yang bersamaan digabung. Perubahan akses membaca ulang sesi langsung. SNMP tetap memakai interval masing-masing perangkat. Mulai dari 60 detik. Cache grafik maksimal 16 entri berukuran kurang dari 512 KB per entri.

## Peta, portal, tampilan

Di Peta fiber, pilih Tandai lokasi, pilih perangkat atau pelanggan, ketuk peta dan simpan. Untuk jalur, beri nama, ketuk beberapa titik lalu simpan. Estimasi jarak berasal dari koordinat dan perlu dikoreksi untuk slack dan kondisi lapangan. Peta dasar OpenStreetMap opsional. Browser memuat ubin sesuai area tampilan ketika pengguna menyalakan lapisan. Gunakan sesuai kebijakan https://operations.osmfoundation.org/policies/tiles/.

Gunakan Langganan → Kelola → Buat tautan. Buka tautan privat dengan HTTPS dari ponsel, pilih Ingat pada perangkat pribadi bila perlu lalu Tambahkan ke layar utama. PWA berada di /pelanggan. Pastikan proxy meneruskan /pelanggan, /manifest.webmanifest, /customer-sw.js, /app192.png dan /app512.png ke panel. Portal tidak menyimpan respons transaksi di cache offline. Tautan privat berlaku 30 hari dan bisa dicabut. Pada perangkat bersama jangan simpan tautan. Halaman /403, /404, /500 bisa dipakai untuk menguji UI. Animasi dibatasi bila pengguna memilih reduced motion.

## Integrasi opsional

Setiap integrasi di bawah membutuhkan layanan dan kredensial milik operator. Masukkan hanya variabel yang digunakan, satu baris NAMA=nilai per variabel di /etc/lintas-v2.env dengan izin 600. Restart panel melalui `systemctl restart lintas-v2`. Jangan menempelkan contoh sebagai rahasia nyata.

| Fungsi | Variabel |
|---|---|
| Telegram | LP_TG_TOKEN dan LP_TG_CHAT |
| Backup router | LP_BACKUP_PASSWORD minimal 16 karakter |
| GenieACS | LP_ACS_URL dan opsional LP_ACS_TOKEN untuk proxy Bearer |
| Adapter OLT | LP_OLT_BRIDGE dan LP_OLT_TOKEN |
| Penyebab gangguan | LP_ONU_CAUSE_OID, LP_LOS_CODE dan LP_GASP_CODE |
| QRIS dinamis | LP_MIDTRANS_SERVER_KEY dan LP_MIDTRANS_LIVE=yes |
| GOWA | LP_GOWA_USER, LP_GOWA_PASSWORD dan LP_GOWA_DEVICE |

**GenieACS**. Contoh NBI lokal http://127.0.0.1:7557 atau proxy HTTPS tepercaya. Verifikasi ID terhadap CPE fisik, serial dan pelanggan. Di ONU & WiFi ikat ke ID GenieACS yang tepat. Perintah reboot ditujukan ke CPE yang terdaftar. Profil TR-098 memakai WLANConfiguration.1 dan PreSharedKey.1.KeyPassphrase. TR-181 memakai WiFi.SSID.1 dan AccessPoint.1.Security.KeyPassphrase. Hanya radio pertama dan model yang mendukung jalur tersebut. Respons antrean bukan bukti perangkat telah menerapkan perubahan. Periksa pada perangkat. Lindungi NBI dan log GenieACS karena tugas berisi password WiFi.

**Registrasi ONU**. V1600GS belum memiliki driver tulis langsung dalam paket ini. Siapkan adapter milik operator yang tervalidasi untuk firmware perangkat, melalui loopback HTTP atau HTTPS. Panel memanggil POST /onu dengan Authorization Bearer dan JSON berisi action (register atau configure), serial, olt, pon, vlan, profile dan request_id. Adapter harus memeriksa serial dan port terhadap penemuan perangkat nyata, menolak konflik, menghindari duplikasi per request_id dan mengembalikan JSON misalnya `{"ok":true,"serial":"SERIAL-UJI","state":"registered"}`. Saat belum terdeteksi gunakan state waiting. Saat konfigurasi berhasil gunakan configured. Hanya binding yang diberi izin diperiksa kira-kira dua menit sekali. Kesalahan menghentikan percobaan otomatis pada serial tersebut. Tanpa adapter, gunakan monitoring SNMP baca saja. Jangan menebak perintah CLI untuk OLT produksi.

**Alarm**. Gunakan OID kolom penyebab gangguan dari MIB firmware yang indeksnya sama dengan tabel ONU. Nilai numerik dikonfigurasi setelah diverifikasi. Tidak ada asumsi bahwa seluruh offline berarti LOS. Perubahan disimpan maksimal 1.000 kejadian. Bila Telegram diaktifkan, sebagian identitas perangkat dan serial dikirim ke chat yang ditentukan. Pengiriman bersifat best effort.

**QRIS**. Konektor Midtrans Core API menggunakan endpoint produksi. Jangan aktifkan sebelum merchant siap. Pengguna portal meminta QRIS untuk invoice belum lunas. Panel memeriksa status dari server setiap sekitar satu menit. Hanya settlement dengan ID pesanan, nominal, mata uang IDR, metode QRIS dan status yang cocok dapat melunasi invoice. Pembayaran manual diblokir selama pesanan pending. Bila respons meragukan, periksa transaksi di dashboard merchant dahulu. Tidak ada penanganan otomatis refund atau chargeback. QRIS statis dan pencatatan manual tetap tersedia bila integrasi dimatikan. Tidak ada transaksi nyata yang dilakukan saat build.

**WhatsApp**. Gunakan GOWA loopback sesuai DEPLOY-370.md. Broadcast memerlukan persetujuan pelanggan, pilihan penerima serta konfirmasi admin. Maksimal 100 penerima, JPG/PNG 240 KB, sisi hingga 1600 piksel. Satu gambar dari antrean per siklus sekitar 30 detik. Pengiriman ambigu ditandai untuk pemeriksaan manual. Status diterima gateway tidak menjamin penerima membacanya.

**Backup MikroTik**. Centang backup otomatis pada POP web. Sistem meminta pembuatan backup terenkripsi di Files router sekitar pukul 02 WIB. Nama berputar menurut hari. Periksa izin dan kapasitas Files, serta uji pemulihan di perangkat terpisah. Simpan password pemulihan secara aman. Fitur ini tidak menyalin file router ke cloud.

**Backup database cloud**. Pasang restic dan siapkan repositori terenkripsi yang sudah diinisialisasi, misalnya S3 kompatibel. Buat /etc/lintas-cloud.env berisi RESTIC_REPOSITORY, RESTIC_PASSWORD_FILE dan kredensial backend yang diperlukan. Pastikan file password dan environment hanya dapat dibaca root. Jalankan `bash install-cloud.sh` setelah konfigurasi lengkap. Timer aktif sekitar pukul 03.15 WIB dengan jeda acak maksimal lima menit, dapat mengejar jadwal yang terlewat. Verifikasi melalui `systemctl list-timers lintas-cloud.timer` dan `journalctl -u lintas-cloud.service`. Backup mengalirkan pg_dump database lp_radius termasuk trafik, data billing dan kredensial autentikasi RADIUS ke restic. Cadangkan password repositori terpisah. Atur retensi di lingkungan operator dan uji restore di database terpisah. Tidak ada penghapusan snapshot otomatis.

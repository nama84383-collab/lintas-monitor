# Billing dan MikroTik untuk satu STB

Panduan v3.6.0 ini memakai STB 172.16.50.6, PostgreSQL lokal rad1 dan RouterOS 7 dengan REST HTTPS. Cadangkan konfigurasi router di WinBox sebelum memulai. Gunakan jendela pemeliharaan, karena panel dan FreeRADIUS akan restart. Siapkan akses lokal cadangan ke MikroTik.

## Dari v3.5.2

Ekstrak ZIP versi 3.6.0 di folder baru. Di dalam lintas-stb jalankan sebagai root.

```bash
lintas status
df -h /root /var/lib
bash upgrade-360.sh
lintas status
```

Script memeriksa checksum, membuat backup privat konfigurasi dan dump PostgreSQL, menambah tabel lp_traffic, dan meminta supervisor menjalankan binary ARM sesuai arsitektur. Akun admin dan pelanggan dipertahankan. Pastikan versi aktif v3.6.0. Jika sudah memakai pembaruan dari web versi ini, lewati upgrade-360.sh. Untuk STB baru gunakan install-all.sh sesuai SATU-STB.md. Setup POP di bawah juga memasang tabel trafik.

## Siapkan satu POP baru

1. Periksa IP LAN MikroTik dengan WinBox. Contoh 172.16.50.1 adalah gateway pada jaringan ini. Pastikan IP tersebut benar sebagai sumber RADIUS. Pastikan subnet 10.70.0.0/24 kosong di seluruh jaringan, termasuk VPN, DHCP dan route. Pilih subnet berbeda jika perlu. Skrip memakai alamat pertama sebagai gateway PPP dan alamat kedua hingga terakhir yang dapat dipakai sebagai pool.
2. Jalankan `python3 -I setup-pop.py`. Pilih kode POP misalnya pop1, NAS dan subnet. Ketik YA setelah memeriksa nilai. Pilih y untuk halaman isolir bawaan bila belum ada web di port 5000. Bila sudah ada, pilih T dan pastikan web lama menerima koneksi LAN. Cek `curl -I http://172.16.50.6:5000/`.
3. Wizard membuat sertifikat HTTPS untuk IP NAS (masa berlaku 730 hari), password acak, konfigurasi LP_TARGETS, NAS SQL dan izin Disconnect UDP 3799. Setiap POP memerlukan NAS tersendiri. NAS yang sudah terdaftar ditolak untuk mencegah penggantian secret tanpa sengaja. Batasi firewall STB untuk UDP 1812 dan 1813 hanya dari NAS dan localhost. Port 5000 harus dapat dijangkau pelanggan. Jangan teruskan PostgreSQL atau RADIUS ke internet.
4. File privat ada di /root/lintas-pop1/ untuk kode pop1. Salin hanya lintas.rsc dan lintas.p12 lewat SFTP ke komputer tepercaya, kemudian unggah ke Files di WinBox. Jangan kirim kedua file, before.env atau backup lewat chat maupun GitHub. Tinjau lintas.rsc sebelum impor. Template ditujukan untuk router tanpa layanan www-ssl aktif, RADIUS PPP lama atau incoming aktif. Jika salah satunya ada, pertahankan konfigurasi lama dan sesuaikan integrasi secara manual. Jangan menonaktifkan akses manajemen yang sedang digunakan.
5. Buka New Terminal WinBox. Aktifkan Safe Mode dengan Ctrl+X dan jalankan `/import file-name=lintas.rsc`. Periksa hasil tiap langkah. Impor dapat berhenti di tengah dan tidak bersifat atomik. Jika ada error, batalkan perubahan Safe Mode dan periksa konfigurasi sebelum mencoba lagi. Hapus kedua file dari Files dan komputer setelah berhasil. Simpan salinan privat di STB. Jadwalkan rotasi sebelum sertifikat berakhir.
6. Masuk ulang ke panel. Di Pelanggan pilih Pantau sesi. Pastikan pop1 menampilkan API terhubung. Periksa aturan LP-STB sebelum FastTrack, layanan REST dibatasi ke IP STB, serta jalur kembali ke pool melalui MikroTik. Pastikan server PPPoE, routing dan NAT internet sudah berjalan. Skrip tidak membuat server PPPoE atau mengubah WAN.
7. Untuk akun lokal, lanjutkan langsung ke pengujian pelanggan. Untuk FreeRADIUS, periksa kebijakan AAA terlebih dahulu. Kedua perintah berikut mengubah autentikasi PPP global. Jalankan hanya setelah siap.

```routeros
/radius enable [find where comment="LP-STB"]
/ppp aaa set use-radius=yes accounting=yes interim-update=1m
```

## Uji satu akun

- Pelanggan → Kelola paket → pilih POP dan autentikasi → beri nama unik, harga, download dan upload dalam Mbps, prioritas 1–8, minimum dan opsi burst dua arah. Contoh 20 Mbps turun, 10 Mbps naik, Rp150.000. Gunakan nol untuk seluruh parameter burst bila tidak dipakai. Pool dipakai bersama per POP. Saat paket disimpan, panel memeriksa atau membuat pool dan profil. Grup RADIUS mengembalikan Mikrotik-Group dan Mikrotik-Rate-Limit. Konflik tidak ditimpa. Jika proses terhenti, periksa objek yang sudah dibuat sebelum mencoba ulang.
- Tambah Cepat → isi nama, HP, alamat, POP, paket, jatuh tempo. Username dari nomor HP bisa diubah. IP kosong menggunakan pool. Buat password dan catat sebelum aktivasi. Pilih Aktifkan atau aktivasi dengan invoice awal. Hindari nama akun yang sudah ada di router atau RADIUS. Tidak ada migrasi otomatis pelanggan lama.
- Login satu modem uji. Tekan Pantau sesi untuk memperbarui status, IP dan uptime. Untuk RADIUS periksa juga accounting. Buka Detail → Isolir. Periksa sesi putus dan login ulang, profil LP-ISOLIR, daftar alamat dinamis, akses langsung ke http://172.16.50.6:5000/ dan blokir internet. Coba Buka isolir lalu uji kecepatan normal. Uji IPv6, FastTrack dan koneksi lama secara terpisah sebelum penerapan luas. Simpan perubahan Safe Mode setelah lolos uji.
- Hanya pelanggan terdaftar melalui paket POP yang memiliki kontrol baru. Label isolir manual menyimpan perintah sukses terakhir. Status sesi adalah hasil pemeriksaan saat tombol ditekan. Konfigurasi di luar panel bisa berbeda. Bila Disconnect gagal setelah perubahan profil, cek grup SQL dan sesi lalu ulangi tindakan yang sama. Penagihan otomatis RADIUS lama tetap mengikuti daftar opt-in di RADIUS.md. Catat lunas tidak membuka isolir manual.
- Aturan mengalihkan HTTP port 80 menggunakan dst-nat. HTTPS tidak dialihkan. DNS juga diblokir saat isolir sehingga nama situs baru bisa gagal sebelum pengalihan. Gunakan URL IP langsung. Web bawaan hanya berisi pemberitahuan umum. Jika memakai web eksternal, pastikan aset dapat dimuat tanpa internet. Jangan letakkan halaman admin di port 5000.

## Trafik dan pemulihan

LP_TRAFFIC=rad1 menyimpan sampel Mbps valid untuk interface, PPPoE dan total PPPoE ke PostgreSQL dengan kunci router dan waktu. Data di atas 30 hari dihapus bertahap setiap jam. Mulai dari interval 60 detik, pantau disk dan gunakan penyimpanan eksternal bila perlu. Saat PostgreSQL gagal, maksimal 30 polling terakhir per perangkat menunggu dalam RAM. Restart membuang antrean ini. Bila MongoDB sudah aktif, penulisan berjalan ke keduanya, grafik mengutamakan MongoDB dan memakai PostgreSQL saat kueri MongoDB gagal. Tidak ada penyalinan histori lama.

Jika perlu kembali ke versi sebelumnya, gunakan rollback di menu pembaruan bila tersedia. Rollback binary tidak membatalkan profil, NAS SQL, perubahan akses atau firewall. Pulihkan akses akun uji terlebih dahulu, lalu gunakan cadangan WinBox serta before.env bila diperlukan. Periksa layanan dengan lintas status. Hindari mengembalikan dump lama di atas transaksi pelanggan baru.

# Lintas Persada v3.7.0

## Jalur untuk STB yang sudah menjalankan v3.6.0

Versi ini mempertahankan konfigurasi login, Nginx, FreeRADIUS dan portal Python di 172.16.50.6 port 5000. Jangan menjalankan ulang install-all.sh pada server lama. Gunakan satu jalur di bawah. Jadwalkan jeda singkat untuk restart panel.

### Pembaruan GitHub

Sesudah tag v3.7.0 diterbitkan dan GitHub Actions selesai, buka Pembaruan GitHub, cek versi dan terapkan. Masuk kembali. Pembaruan web hanya mengganti binary. Saat startup, aplikasi menyalin customers.json lama ke customers.json.pre370-<hash>.bak, lalu memasukkan invoice awal dan pembayaran sebelumnya ke buku tagihan. Tagihan bulanan, isolir otomatis dan WhatsApp tidak diaktifkan oleh migrasi.

Untuk mengaktifkan penyimpanan trafik PostgreSQL jika sebelumnya belum tersedia dan memberi izin penggantian paket RADIUS, jalankan satu kali pada STB setelah versi web sudah v3.7.0.

```bash
cd /root
git clone --depth 1 --branch v3.7.0 https://github.com/nama84383-collab/lintas-monitor.git lintas-setup370
cd /root/lintas-setup370 && bash deploy-370.sh
```

### ZIP lengkap tanpa menunggu tag

Unggah Lintas-V3.7.0.zip ke /root lewat SFTP atau SCP. Periksa checksum dari sumber tepercaya. Jalankan di terminal STB sebagai root.

```bash
cd /root
dest=$(mktemp -d /root/lintas370.XXXXXX) &&
unzip -q Lintas-V3.7.0.zip -d "$dest" &&
cd "$dest/lintas-stb" &&
bash deploy-370.sh
lintas status
```

Skrip memeriksa v3.6.0 atau v3.7.0, memvalidasi kedua binary bila upgrade diperlukan, menyiapkan tabel lp_traffic dan izin UPDATE(plan_name) pada lp_signup untuk rad1 lokal. Skrip menyalin konfigurasi, data JSON dan gambar QRIS ke direktori cadangan privat sebelum restart. Simpan juga dump PostgreSQL terpisah. Script tidak me-restart FreeRADIUS atau mengubah router. Untuk instalasi baru, gunakan SATU-STB.md dan POP.md.

Periksa keluaran lintas status. Versi harus v3.7.0 dan pengujian RADIUS harus menerima Access-Accept. Konfirmasi tiga hal sebelum dipakai untuk transaksi.

1. Buka Pelanggan dan cocokkan nama, jumlah pelanggan serta invoice lama. Periksa ulang pembayaran yang ditandai Sebelumnya.
2. Uji satu pelanggan nonproduksi. Periksa portal dan kuitansi sebelum mengaktifkan fitur otomatis. Simpan cadangan di lokasi privat. Tidak ada tombol menghapus pembayaran yang sudah dikonfirmasi.
3. Cek bahwa web Python lama tetap menjawab dengan `curl -I http://172.16.50.6:5000/`. Jika POP belum terpasang, periksa IP router, pool, sertifikat, firewall dan layanan RADIUS yang sudah ada sebelum mengikuti POP.md. Pilih T saat ditawari portal bawaan. Jangan mengimpor skrip router ke jaringan produksi tanpa pemeriksaan.

## Alur kerja

- Pelanggan → Kelola paket dan Tambah Cepat untuk akun baru. Untuk akun yang sudah aktif, Billing bulanan → Impor membaca username dan profil PPP Secret lewat REST RouterOS 7 atau SQL FreeRADIUS. Pilih satu akun dan paket dari server yang sama. Impor hanya mendaftarkan billing dan invoice awal. Password serta profil sumber tidak diubah. Batas daftar RADIUS 1.000 entri.
- Langganan → Kelola memerlukan invoice awal. Aktifkan tagihan bulanan per akun. Sistem menerbitkan satu invoice per pelanggan dan bulan mulai bulan aktivasi, lalu tanggal 1 WIB. Hari jatuh tempo mengikuti tanggal awal. Tanggal 31 menjadi hari terakhir pada bulan yang lebih pendek. Jika server mati, bulan yang terlewat selama jadwal aktif diproses saat startup. Terbitkan bulan depan hanya jika memang ingin menagih lebih awal. Menonaktifkan jadwal tidak membatalkan invoice yang sudah ada.
- Isolir otomatis hanya untuk akun yang dibuat dan dikelola Lintas melalui POP. Periksa semua invoice belum lunas sebelum mengaktifkan. Setelah hari jatuh tempo dan tenggang berakhir, sistem mencoba memutus sesi dan mengubah akses. Pemeriksaan berulang setiap sekitar satu menit. Setelah seluruh tunggakan lunas, akses yang diisolir otomatis dipulihkan. Isolir manual harus dibuka manual. Pelanggan lama yang diatur AutoUsers mengikuti aturan lama. Jangan mengaktifkan dua kebijakan untuk akun yang sama.
- Perubahan paket memerlukan akun offline, POP dan metode yang sama serta isolir nonaktif. Harga baru berlaku untuk invoice berikutnya. Tidak ada prorata. Jika PostgreSQL menolak izin, jalankan deploy-370.sh dari paket ini. Jika profil berubah tetapi penyimpanan lokal terputus, ulangi tindakan ke paket tujuan yang sama.
- Pembayaran tunai, transfer dan QRIS dicatat penuh oleh admin setelah memeriksa dana. Transfer dan QRIS memerlukan referensi unik per metode. Tidak ada verifikasi mutasi bank otomatis. Laporan dihitung menurut periode invoice. Pembayaran menurut tanggal penerimaan. Ekspor CSV mengikuti filter. Kuitansi dapat dicetak atau disimpan sebagai PDF. Komisi memakai nilai tetap per invoice lunas dengan nama sales, pencairan dicatat manual.
- Portal pelanggan bersifat baca saja. Buat tautan privat melalui Langganan. Berlaku 30 hari. Siapa pun yang memegang tautan bisa melihat nama dan tagihan, jadi kirim langsung kepada pelanggan yang benar. Cabut jika bocor. Gunakan panel HTTPS. QRIS statis per pelanggan dapat diunggah sebagai PNG/JPEG hingga 250 KB. Periksa nama penerima dan pratinjau. Arsipkan menyembunyikan gambar, berkas lama tetap di disk.
- Akses staf dibuat admin. Sales membuat pengajuan, NOC mengatur tiket, teknisi hanya melihat tiket dengan username yang ditugaskan dan memperbarui status serta catatan. Masukkan username persis di kolom Teknisi. Cabut akses untuk mengakhiri sesi. Jangan gunakan kembali username untuk orang lain. Staf lama dari LP_SALES tetap diatur lewat environment.
- Inventaris menyimpan perangkat, upstream, kapasitas, IP, subnet dan VLAN. Untuk membuka lokasi di OpenStreetMap, isi koordinat dalam format lintang,bujur. Gunakan nama ODP unik karena penghitungan port memakai nama ODP. Entri inventaris tidak mengubah konfigurasi perangkat. Label ONU dan monitoring V1600GS tetap melalui menu OLT.
- Pantau sesi menggunakan API saat daftar Pelanggan terbuka. Pembaruan setiap 60 detik jika ada POP terhubung. Status sesi bukan bukti pembayaran atau validasi firewall.

## WhatsApp opsional

Tanpa gateway, tombol Buka WhatsApp pada invoice membuka teks siap ditinjau bagi pelanggan yang menyetujui pesan. Untuk QR admin, siapkan layanan GOWA kompatibel secara terpisah di loopback 127.0.0.1 port 3000 dengan Basic Auth. Gateway tidak dibundel dan memakai sumber daya tambahan. Rujukan proyek https://github.com/aldinokemal/go-whatsapp-web-multidevice dan kontrak API https://github.com/aldinokemal/go-whatsapp-web-multidevice/blob/main/docs/openapi.yaml.

Tambahkan LP_GOWA_USER, LP_GOWA_PASSWORD dan LP_GOWA_DEVICE sebagai tiga baris NAMA=nilai pada /etc/lintas-v2.env mode 600. Gunakan kredensial gateway sendiri, ID perangkat sederhana, dan jangan masukkan rahasia ke Git. Restart lintas-v2. Di WhatsApp pilih Daftarkan perangkat hanya jika slot belum ada. Scan QR dan cek status. Gunakan nomor uji terlebih dahulu. Konektor memakai /devices, /app/login, /app/status dan /send/message. Tidak ada pengiriman saat pemasangan.

Aktifkan pengiriman hanya pada penerima yang setuju. Antrean memproses maksimal satu pesan tiap 30 detik, 08.00–19.59 WIB. Pesan H-7, H-3, H-1 berdasarkan tanggal jatuh tempo. Pesan lunas dan isolir otomatis hanya diproses pada hari kejadian setelah fitur diaktifkan. Peristiwa malam hari bisa terlewat. Status Diterima gateway tidak memastikan pesan dibaca atau terkirim. Jika hasil ambigu, aplikasi menandai Periksa pengiriman dan tidak mencoba ulang otomatis untuk mencegah duplikat.

## Operasi dan batasan

Data transaksi, pelanggan, tiket dan inventaris disimpan atomik di customers.json, akun staf di staff.json dan gambar di qris-*.png dalam /var/lib/lintas-v2. Gunakan hanya satu instance. PostgreSQL untuk FreeRADIUS dan trafik, MongoDB untuk histori bila sudah dikonfigurasi. Cadangkan direktori data, environment dan database saat tidak ada transaksi. Jangan menulis data menggunakan v3.6.0 setelah migrasi karena versi itu tidak mengenal kolom baru. Untuk pemulihan tanpa transaksi baru, hentikan layanan, pulihkan backup yang sesuai dengan versi aplikasi dan jalankan kembali. Jika sudah ada transaksi baru, rekonsiliasi lebih dulu.

Rilis ini tidak mencakup API RouterOS 6, pemasangan GOWA, peta GIS terpadu, provisioning atau reboot ONU, backup router otomatis, maupun broadcast media. Uji perangkat fisik diperlukan terutama untuk aturan isolir, AAA, API MikroTik dan OLT.

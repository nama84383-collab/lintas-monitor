# Lintas Persada v3.4.0 · Tambah Cepat

Rilis ini menambahkan pendaftaran pelanggan PPPoE dan invoice pertama ke aplikasi Go. Alur terinspirasi [Quick Add Customer](https://github.com/agstrxyz/phpnuxbill-quickadd-customer). Kode Go, HTML dan JavaScript ditulis mandiri. Tidak perlu memasang PHP atau Node.js di STB.

## Mulai tanpa menyentuh jaringan

1. Jika V3 sudah berjalan, cadangkan konfigurasi serta data di luar STB. Gunakan **Pembaruan GitHub → Cek versi → Pasang rilis** setelah tag v3.4.0 selesai dibangun. Jangan menjalankan install.sh untuk menimpa instalasi V3. Password lama berlaku. Untuk pemasangan baru, ikuti README.md.
2. Masuk sebagai Admin. Buka **Pelanggan → Kelola paket**. Misalnya nama Rumah 20 Mbps, harga 150000, MikroTik lokal, kode server pop1, profil rumah20. Gunakan nama profil yang benar-benar tersedia saat mengaktifkan.
3. Klik **Kembali → Tambah Cepat**. Draf cukup nama dan nomor HP Indonesia. Untuk pengajuan, lengkapi alamat, paket, username dan tanggal jatuh tempo. Kolom tambahan memuat POP, OLT, PON, ODP, port, serial ONU, sales, komisi dan catatan. Pemetaan ini adalah catatan administratif dan tidak menulis ke OLT. Data draf juga memesan username dan port hingga dihapus.
4. Pilih **Ajukan pemasangan**. Hanya setelah instalasi siap, Admin membuka **Lanjutkan**, memeriksa akun dan paket, lalu mengisi password PPPoE. Pilih **Aktifkan paket** atau **Aktifkan + invoice**. Aksi ini membuat akun nyata jika server sudah disiapkan. Uji dahulu dengan pelanggan lab. Username lama tidak ditimpa. Periksa konflik akun lokal dan RADIUS secara terpisah sebelum aktivasi.
5. **Detail → Buat invoice awal** tersedia bila belum diterbitkan. Cetak melalui dialog browser atau simpan PDF. **Catat lunas** membutuhkan konfirmasi penerimaan penuh dan tidak dapat dibatalkan lewat UI. Nominal invoice adalah harga satu bulan penuh. Belum ada prorata, tagihan berkala, koreksi pembayaran, pencairan komisi atau isolir otomatis.
6. Bila pelanggan menyetujui pesan, Admin bisa membuka draf sambutan WhatsApp dari detail pelanggan terdaftar. Pengiriman tetap manual lewat WhatsApp. Gateway pairing QR belum termasuk.

## Menghubungkan server

Tanpa LP_TARGETS, pembuatan akun eksternal nonaktif. Menambahkan perangkat SNMP saja tidak memberi akses tulis. Pada STB sunting /etc/lintas-v2.env sebagai root. Pertahankan baris MONGO_URI yang ada. Tambahkan satu baris JSON berikut dengan konfigurasi asli di STB saja. Hapus entri yang tidak digunakan. Contoh ini memakai nama fiktif.

```ini
LP_TARGETS='{"pop1":{"URL":"https://router.example.invalid","User":"operator","Password":"GANTI_DI_STB"},"rad1":{"DSN":"postgres://lintas:GANTI_DI_STB@db.example.invalid/radius?sslmode=verify-full&connect_timeout=5"}}'
```

- **MikroTik lokal** memerlukan RouterOS 7 REST HTTPS dengan sertifikat tepercaya yang sesuai nama host, URL tanpa garis miring akhir dan akun khusus dengan akses minimum untuk membaca dan menambah PPP Secret. Batasi akses hanya dari jaringan manajemen. Backend mencari nama, menambahkan akun PPPoE bila kosong, lalu memeriksa penanda pelanggan dan profil. RouterOS 6 belum didukung untuk penulisan akun ini.
- **FreeRADIUS** memerlukan FreeRADIUS 3 yang sudah menggunakan skema SQL PostgreSQL dan membaca grup, termasuk radgroupreply. Jalankan radius-signup.sql sekali pada database tersebut sebagai pengelola database. Sediakan grup paket yang sudah diuji. Beri akun layanan hak SELECT pada radgroupreply serta SELECT dan INSERT pada lp_signup, radcheck, radreply dan radusergroup beserta USAGE sequence terkait. Gunakan koneksi TLS tervalidasi atau socket lokal yang dibatasi. Encode komponen URL DSN. Modul ini menulis Cleartext-Password ke radcheck untuk kompatibilitas PPPoE. Batasi akses database dan enkripsi cadangan. Jangan memakai kata sandi admin sebagai sandi PPPoE.
- Jalankan `chmod 600 /etc/lintas-v2.env && systemctl restart lintas-v2` sesudah konfigurasi. JSON tidak valid menyebabkan aktivasi tetap nonaktif. Jangan mengunggah file env atau data pelanggan ke repositori.
- **Terdaftar** berarti entri akun sudah diperiksa di server. Konfirmasi sesi online melalui monitoring. Jika koneksi terputus saat aktivasi, buka ulang daftar. Untuk status **Diperiksa**, cek kondisi aktual pada router atau SQL dahulu. Gunakan password semula di **Detail → Coba lagi**. Akun yang sudah terdaftar dengan penanda yang sama tidak diganti passwordnya. Bila ada konflik nama atau profil, hentikan percobaan dan lakukan rekonsiliasi manual. Jangan mengganti tujuan kode server yang sedang dipakai.

## Login Sales opsional

Buat hash dengan binary versi 3.4 dari ZIP pada STB, dari dalam folder lintas-v3. Perintah ini tidak mengubah akun Admin.

```bash
bin="./lintas-$(dpkg --print-architecture)"
chmod +x "$bin"
read -rsp 'Sandi Sales (12–72 byte) ' sandi
echo
printf '%s\n' "$sandi" | "$bin" sales-hash
unset sandi
```

Salin hasil hash bcrypt utuh ke /etc/lintas-v2.env dalam tanda petik tunggal seperti di bawah, lalu restart layanan. Gunakan nama login unik selain admin. Jangan memasukkan password langsung.

```ini
LP_SALES='{"budi":"GANTI_DENGAN_HASH_BCRYPT"}'
```

Sales login melalui halaman yang sama. Sesi berlaku 30 menit. Sales dapat membuat dan melanjutkan draf sendiri, mengajukannya dan melihat detail pelanggan miliknya. Setelah diajukan, hanya Admin bisa melanjutkan. Kolom Sales menentukan akses data, jadi verifikasi nama login sebelum menyimpan. Sales tidak bisa mengaktifkan, mencatat pembayaran, mengelola paket atau mengakses panel router.

## Data dan pengujian

- Paket, pelanggan dan invoice pertama disimpan di /var/lib/lintas-v2/customers.json secara atomik dengan izin 0600. Peruntukan satu proses dan skala awal 50 pelanggan. MongoDB tetap untuk histori monitoring. Cadangkan customers.json, config.json dan konfigurasi layanan secara terenkripsi. Rollback program tidak membatalkan perubahan di router atau SQL.
- Jalankan `go test ./...`, `go vet ./...` dan `bash build.sh`. Untuk tes SQL khusus pengembang, TestLocalRadius memerlukan instance PostgreSQL sekali pakai pada localhost port 25434 dengan database postgres, tanpa data produksi dan akun OS yang diizinkan. Hanya aktifkan LP_TEMP_PG=yes pada lingkungan uji tersebut.
- Demo offline memakai data simulasi dalam memori, login admin / admin dan tidak melakukan aktivasi nyata. Gunakan data contoh saja.

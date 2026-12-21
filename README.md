# Lintas Persada Monitor V3

[Panduan deploy v3.7.0, tagihan berulang, portal, staf dan WhatsApp](DEPLOY-370.md)

[Panduan upgrade v3.5.2, POP, paket, NAS, API MikroTik dan portal isolir](POP.md)

Dashboard Go untuk MikroTik dan OLT GLOBAL GPON, SNMP v2c dan histori MongoDB opsional. File Lintas-V3.7.0-Demo.html adalah simulasi lokal mandiri. Gunakan admin / admin pada demo, tanpa kredensial asli. Demo tidak melakukan koneksi SNMP dan perubahan hilang saat dimuat ulang.

## Rilis gabungan v3.7.0

Tag rilis membangun dua binary dan paket Lintas-STB-All-in-One.zip beserta checksum ZIP. Di STB simpan ZIP dan file .zip.sha256 dalam folder yang sama. Jalankan `sha256sum -c Lintas-STB-All-in-One.zip.sha256` sebelum ekstraksi. Pembaruan dari web hanya mengganti aplikasi. Untuk menambahkan server RADIUS pada STB gunakan installer dari ZIP sekali setelah membaca panduan di bawah.

## Satu STB untuk billing dan FreeRADIUS

[SATU-STB.md](SATU-STB.md) menjelaskan paket gabungan. Jalankan `bash install-all.sh` di Debian Bookworm ARM untuk instalasi baru dari ZIP lengkap atau menambahkan FreeRADIUS lokal ke panel yang sudah ada. Jika semuanya sudah terhubung, gunakan `bash install-all.sh --existing`. Setelah pemasangan, gunakan `lintas start` dan `lintas status`. Pembaruan panel saja tidak memasang layanan sistem.

## MikroTik SNMP v3.5.1

Menu Tambah dan Edit MikroTik menerima IPv4 privat maupun publik pada Uji SNMP dan Simpan. Isi alamat tanpa awalan URL, port atau CIDR. Port UDP diisi terpisah. Gunakan community khusus baca dan izinkan hanya alamat sumber STB yang terlihat di router setelah NAT. SNMP v2c tidak mengenkripsi community. Utamakan koneksi lewat VPN. OLT dan NAS RADIUS tetap memerlukan IPv4 privat.

## RADIUS v3.5.0

Menu Admin → RADIUS menampilkan NAS, sesi, trafik accounting, grup paket, akun dan penolakan login. Lihat [RADIUS.md](RADIUS.md) untuk konfigurasi, instalasi baru dan batasan isolir invoice pertama. Pemasangan FreeRADIUS dan pemutusan sesi tidak dijalankan otomatis oleh updater.

## Pelanggan dan paket v3.4.0

Buka **Pelanggan → Kelola paket → Kembali → Tambah Cepat**. Tersedia draf, pengajuan Sales, pendaftaran PPPoE oleh Admin dan invoice awal. Aktivasi memerlukan LP_TARGETS. Lihat [panduan lengkap dan batasan](TAMBAH-CEPAT.md) untuk MikroTik REST HTTPS, FreeRADIUS PostgreSQL dan login Sales.

## Dashboard v3.3.0

Tampilan terinspirasi [Clario Dashboard](https://github.com/kaunghtet20s/clario-dashboard), dibuat mandiri dengan HTML, CSS, SVG dan JavaScript yang tertanam di aplikasi Go. STB tidak membutuhkan Node.js atau CDN.

- Gunakan tombol menu untuk meringkas navigasi di desktop atau membukanya di HP. Ikon bulan atau matahari mengganti tema.
- Tekan Ctrl+K atau klik pencarian untuk menemukan perangkat, pelanggan PPPoE, interface dan ONU dari data yang sudah dimuat.
- Buka lonceng untuk memeriksa status perangkat dan kejadian. Arahkan penunjuk atau sentuh grafik untuk memeriksa trafik pada waktu tertentu.
- Tren kecil di kartu muncul setelah halaman menerima beberapa sampel. Riwayat grafik utama tetap memakai RAM atau MongoDB.

## OLT GPON · v3.2.0

Pembaruan dari v3.1.0 menggunakan menu Pembaruan GitHub setelah rilis tersedia. Akun dan router lama tetap tersimpan. Cadangkan config.json secara privat sebelum upgrade. Jika kembali ke v3.1.0, versi lama tidak mengenali tipe OLT dan bisa menghilangkan nama ONU ketika konfigurasi ditulis ulang. Hindari mengedit konfigurasi dari versi lama.

1. Buka OLT GPON → Tambah OLT. Isi nama, IPv4 privat manajemen, port UDP (umumnya 161), community SNMP v2c khusus baca dan interval 60 atau 300 detik. Batasi akses ke IP STB. Gunakan jaringan manajemen yang tepercaya karena SNMP v2c tidak terenkripsi.
2. Tekan Uji SNMP. Keberhasilan membaca sysDescr tidak menjamin tabel interface dan ONU tersedia. Simpan OLT, lalu tunggu dua polling sukses. Lihat waktu data terakhir ketika status SNMP gagal.
3. Klik port PON atau uplink di tabel interface. Nama port dari ifName atau ifDescr. Grafik RX dan TX memakai arah dari sisi OLT dan membutuhkan status aktif, sysUpTime serta counter IF-MIB 64-bit. Tanpa data andal, Mbps ditampilkan sebagai strip. Histori interface menggunakan MongoDB atau cache RAM yang sama dengan MikroTik.
4. Untuk model dengan sysDescr memuat V1600G, monitor membaca tabel vendor V1600G. Kolom yang dicoba meliputi jumlah terdaftar dan online, indeks ONU, serial, deskripsi serta daya RX dan TX dalam format asli. Lihat https://mibs.observium.org/mib/V1600G/ . Nilai optik adalah pembacaan saat ini. Firmware GLOBAL perlu diverifikasi dengan membandingkan nilai ini dengan panel OLT.
5. Status Online per ONU berasal dari tabel indeks online. Offline hanya disimpulkan bila jumlah indeks dan jumlah online konsisten dengan kedua total OLT. Data tidak lengkap diberi status Belum terbaca. Label Lokal berarti hanya ada catatan STB. Tidak ada pengukuran atau histori LOS dalam versi ini.
6. Pilih Nama untuk mengisi nama lokal dan username PPPoE atau gunakan Nama lokal untuk mendaftarkan indeks manual, misalnya 1.12. Penyimpanan mengikuti ID OLT dan indeks PON.ONU pada config.json. Bila serial lama dan baru terisi serta berbeda, label SN berubah meminta verifikasi ulang. Pastikan indeks cocok setelah penggantian ONU. Melepas OLT akan menghapus label lokalnya. Tidak ada SNMP SET atau perubahan konfigurasi pada OLT.

Pengujian menggunakan agen UDP simulasi. Belum ada validasi SNMP vendor pada OLT fisik.

## Perubahan v3.1.0

- Untuk instalasi v3.0.0, pastikan domain HTTPS atau SSH tunnel berfungsi sebelum update. Login web melalui HTTP biasa ke IP LAN dinonaktifkan. Gunakan HTTPS pada proxy dengan header Host domain asli dan jalur internal yang tepercaya. Pertahankan listener aplikasi di 127.0.0.1. Batasi dashboard ke VPN atau akses admin dan jangan mengekspos port SNMP.
- Buka Pembaruan GitHub, cek versi dan pasang setelah rilis tersedia. Login kembali dengan password lama. Jangan menjalankan installer baru di atas V3 yang sudah aktif. Layanan tetap bernama lintas-v2. Akun dapat mengganti password melalui menu Akun. Pengaturan lama tanpa Interval memakai 60 detik.
- Monitor membaca identitas, versi, suhu, waktu aktif SNMP, CPU rata-rata dan persentase RAM dari SNMP bila tersedia. Data kosong diberi tanda strip. Sensor suhu menggunakan pembacaan perangkat atau suhu prosesor jika data perangkat kosong. SNMP tidak menulis konfigurasi MikroTik.
- Daftar perubahan menampilkan hingga 30 kejadian dalam RAM dari perbandingan dua polling sukses. Riwayat dibersihkan saat router diedit atau aplikasi restart. Kejadian di antara polling dan ketika SNMP gagal bisa tidak tercatat. Total PPPoE hanya menjumlahkan sampel valid sejak v3.1.0. Status terakhir dapat kedaluwarsa jika perangkat tidak terjangkau.
- Pilih 10, 30, 60 atau 300 detik per router. Interval 10 detik dapat membuat penggunaan penyimpanan sekitar 6 kali lebih besar daripada 60 detik. Gunakan 60 detik untuk awal pada STB 2 GB.
- Uji pengembangan menggunakan simulasi SNMP dan MongoDB lokal. Untuk menghasilkan demo jalankan python3 demo.py.

## Mulai di V3

- Untuk STB gunakan Lintas-STB-All-in-One.zip. Jika mengunduh source langsung dari GitHub, jalankan bash build.sh dahulu pada komputer dengan Go, atau unduh lintas-arm64, lintas-armhf dan SHA256SUMS dari release untuk tag yang sama ke folder instalasi.
- Pengguna V2 cukup memasang V3 sekali dari ZIP. Installer memakai kembali nama service lintas-v2, folder data, password, URI dan koleksi samples_v2. Cadangkan konfigurasi V2 terlebih dahulu di lokasi privat. Jangan unggah isi /var/lib/lintas-v2 atau /etc/lintas-v2.env. Pada V3 yang sudah berjalan, gunakan menu web untuk update aplikasi.
- Rilis publik dari repo tepercaya menjadi sumber executable untuk STB. Hanya pemilik repo dan kolaborator tepercaya yang boleh menerbitkan rilis. Aktifkan autentikasi dua faktor dan proteksi tag. SHA-256 memeriksa kecocokan file dengan metadata GitHub, tanpa verifikasi tanda tangan pengembang yang terpisah.
- Update dari browser mencakup dashboard dan backend Go yang dikompilasi bersama. Perubahan launcher, installer, dependensi OS dan unit systemd membutuhkan pemeliharaan manual. Pertahankan kompatibilitas file konfigurasi dan skema database agar rollback aplikasi tetap memungkinkan.

## Siapkan GitHub satu kali

Buat repository publik kosong milik sendiri. Ekstrak Lintas-STB-All-in-One.zip, buka terminal di dalam folder lintas-stb yang berisi go.mod. Ganti OWNER dan REPO dengan nama sebenarnya. Pastikan file tersembunyi .github/workflows/release.yml ikut terkirim. Gunakan Git yang sudah terautentikasi dan memiliki izin menulis workflow.

    git init -b main
    git add .
    git status --short
    git commit -m "Lintas Monitor v3.7.0"
    git remote add origin https://github.com/OWNER/REPO.git
    git push -u origin main
    git tag v3.7.0
    git push origin v3.7.0

Periksa tab Actions hingga pekerjaan build dan publish selesai. Rilis awal memiliki nomor sama dengan aplikasi di ZIP. Setelah aplikasi berubah, commit dan gunakan nomor baru yang lebih tinggi.

    git add .
    git commit -m "Perbarui monitor"
    git push
    git tag v3.5.3
    git push origin v3.5.3

Hanya tag stabil vX.Y.Z yang digunakan. Push ke main saja tidak memicu pemasangan. Jangan mengubah tag yang sudah dirilis. Jika workflow gagal, periksa izin GitHub Actions untuk pembuatan release. Nama aset wajib lintas-arm64 dan lintas-armhf. Administrator STB mengikuti repo publik tanpa token. GitHub API yang dibatasi dapat meminta Anda menunggu sebelum mengecek lagi.

## Hubungkan dan perbarui dari web

Jika alamat repo belum diisi saat instalasi, dari folder paket di STB jalankan sebagai root

    bash set-repo.sh OWNER/REPO

Ini mengatur /etc/lintas-github.env dan merestart layanan. Jangan pakai alamat URL lengkap. Login kembali, klik Pembaruan GitHub → Cek versi → Pasang rilis → konfirmasi. Tunggu hingga halaman login muncul kembali. Paket diambil dari rilis stabil terbaru lewat HTTPS, sesuai arsitektur, maksimal 48 MiB. Periksa sumber repo sebelum menyetujui. Aplikasi tidak memperbarui diri tanpa konfirmasi.

Peluncur dalam service non-root memeriksa versi dan respons HTTP proses baru sebelum menetapkan versi aktif. Jika pemeriksaan awal gagal, peluncur mencoba versi yang sebelumnya aktif. Ini tidak menguji koneksi SNMP atau MongoDB. Menu Kembali menukar versi aktif dan satu versi cadangan. Konfigurasi dan database tidak dipulihkan dari snapshot. Riwayat RAM hilang setelah restart. Data versi disimpan di StateDirectory. Jangan hapus file build-* saat digunakan. Siapkan ruang kosong setidaknya 60 MiB dan pastikan partisi /var/lib mengizinkan eksekusi oleh service. Bila pemasangan gagal, periksa journalctl -u lintas-v2 dan status versi setelah login ulang.

## Instalasi Armbian

Gunakan STB arm64 atau armhf ARMv7 dengan systemd. Pastikan IP_STB adalah alamat STB saat ini melalui ip -br addr. Hindari konflik dengan alamat DHCP PC. Reservasi DHCP disarankan. Port lokal 8088 harus tersedia.

Jika sedang memakai V1, simpan konfigurasi lama di tempat aman, kemudian hentikan dengan systemctl disable --now lintas-monitor hanya ketika siap beralih. V3 tidak mengimpor konfigurasi atau histori V1. Tambahkan kembali router lewat browser. Koleksi lama tetap mengikuti TTL aslinya. Untuk kembali ke V1 hentikan V3 dengan systemctl disable --now lintas-v2 lalu systemctl enable --now lintas-monitor.

Kirim dari PowerShell di folder ZIP jika SSH root sudah tersedia.

    scp Lintas-STB-All-in-One.zip root@IP_STB:/root/

Di STB sebagai root jalankan

    cd /root
    apt update
    apt install -y unzip ca-certificates
    unzip Lintas-STB-All-in-One.zip
    cd lintas-stb
    bash install.sh

Masukkan nama repo GitHub publik OWNER/REPO, atau tekan Enter untuk melewati. Masukkan URI lengkap MongoDB saat diminta. Tekan Enter untuk memakai RAM saja. Installer tidak meminta password router. Saat dipasang ulang file env lama tetap digunakan.

## Buka panel

Di terminal PC jalankan dan biarkan terbuka

    ssh -N -L 8088:127.0.0.1:8088 root@IP_STB

Akun SSH lain yang mendukung forwarding juga bisa dipakai. Buka http://127.0.0.1:8088 di browser PC. Panel memakai loopback di STB. Hindari meneruskan port HTTP ke internet. Untuk instalasi baru gunakan username admin. Baca password awal sekali pakai sebagai root dengan perintah cat /var/lib/lintas-v2/first-login.txt. Jangan bagikan isinya. File dihapus sesudah password diganti. Buat password baru minimal 12 karakter, maksimal 72 byte. Hanya satu sesi aktif, berlaku maksimal 8 jam, kedaluwarsa setelah 30 menit tanpa aktivitas dan hilang saat layanan restart. Konfigurasi router tetap tersimpan.

## Daftarkan MikroTik

1. Di WinBox buka IP → SNMP. Tinjau akses community lama, batasi akses public sesuai kebutuhan. Buat community unik dengan Addresses IP_STB/32, Read Access aktif dan Write Access mati. Aktifkan SNMP. Pastikan firewall mengizinkan UDP 161 hanya dari alamat pengelola yang diperlukan. Pakai LAN manajemen terisolasi atau VPN, karena v2c tidak terenkripsi. Form web hanya mendaftarkan router ke monitor dan tidak mengubah RouterOS.
2. Pilih Tambah MikroTik. Isi nama, IPv4 privat atau publik, port UDP, community dan awalan nama interface PPPoE. Default pppoe- cocok untuk <pppoe-budi>. Tekan Uji SNMP lalu Simpan router. Saat edit kosongkan community untuk mempertahankannya jika alamat dan port sama. Uji membaca ulang tabel tanpa menyimpan.
3. Tunggu dua polling sukses sesuai interval router. Pilih router, klik baris PPPoE atau Interface untuk grafik. Tab Interface memuat interface nonpelanggan termasuk Ethernet, SFP, VLAN dan bridge yang mendukung counter 64-bit. Hindari menjumlahkan bridge dan port fisik karena trafik dapat terhitung ganda.
4. Pada interface umum RX/TX dari sudut pandang router. Pada PPPoE unduh pelanggan = TX router, unggah = RX. Hanya sesi yang terlihat di SNMP terdaftar. Nama tanpa kurung berawalan pppoe-out dianggap uplink. Data per pelanggan bergantung pada awalan nama. Peringkat memakai total dua arah dari sampel valid. Nilai Mbps adalah rata-rata interval, bukan angka billing. Counter reset dan pergantian indeks menimbulkan celah, reconnect di antara polling dapat luput.
5. Pilih Router SNMP untuk melihat, mengedit dan menghapus target. Hapus hanya melepas target monitor. Identitas grafik memakai ID router dan ifName lengkap. Gunakan entri baru untuk perangkat pengganti agar histori tidak bercampur. Nama atau IP MikroTik yang berubah dapat diedit pada entri yang sama.

## Database dan konfigurasi

Untuk STB S905X gunakan server MongoDB kompatibel terpisah atau Atlas. Gunakan akun readWrite khusus lintas_monitor, batasi akses jaringan ke sumber koneksi STB dan gunakan TLS. Jangan bagikan URI. Ganti password database yang pernah dikirim lewat chat. Gunakan URI driver dari penyedia, sertakan authSource yang benar. Encode karakter khusus pada username dan password.

    nano /etc/lintas-v2.env

Isi baris berikut dengan URI asli, atau biarkan kosong untuk RAM.

    MONGO_URI='mongodb+srv://USER:PASSWORD@HOST/lintas_monitor?authSource=admin'

    systemctl restart lintas-v2
    systemctl status lintas-v2
    journalctl -u lintas-v2 -n 50 --no-pager

Pada interval 60 detik, MongoDB menyimpan sekitar 43.200 snapshot per router per 30 hari di lintas_monitor.samples_v2. Indeks TTL 30 hari menghapus histori lama secara berkala. Pilihan grafik 1 jam, 6 jam, 24 jam, 7 hari dan 30 hari. MongoDB merata-ratakan data dalam kelompok 5 menit untuk 7 hari dan 30 menit untuk 30 hari. Jika URI kosong, grafik mengambil hingga satu jam dari RAM. Saat kueri MongoDB gagal, grafik juga beralih ke RAM. RAM hilang setelah restart atau pengeditan router. Sampel yang gagal ditulis tidak dikirim ulang. Status MongoDB gagal perlu dicek melalui URI, izin indeks, DNS, daftar IP dan TLS.

Unit systemd memakai DynamicUser. /var/lib/lintas-v2/config.json menyimpan hash bcrypt admin dan community dalam teks biasa dengan hak akses terbatas. File /etc/lintas-v2.env hanya untuk root. Lindungi kedua file dan cadangannya. Tidak ada kredensial MongoDB pribadi dalam paket.

## Pengujian dan build

Gunakan Go 1.24.6 atau lebih baru di Linux, lalu bash build.sh untuk uji dan kompilasi ulang. LP_TEST=1 go test -buildvcs=false -v . memerlukan MongoDB lokal khusus uji pada port 27977. Uji membuat dan menghapus koleksi sementara di lp_test. python3 demo.py membuat ulang demo. Pengujian pengembangan menggunakan simulasi SNMP UDP, MongoDB 7 dan browser Chromium. Installer systemd, binary ARM, akses Atlas, rilis GitHub publik dan router fisik belum diuji pada perangkat pengguna.

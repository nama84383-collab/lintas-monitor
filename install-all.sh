#!/bin/bash
# One-time setup for a dedicated Debian Bookworm STB.
set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
cd -- "$(dirname "$0")"
[[ $EUID == 0 && -d /run/systemd/system ]] || { echo 'Butuh root dan systemd aktif.'; exit 1; }
. /etc/os-release
[[ ${VERSION_CODENAME:-} == bookworm ]] || { echo 'Paket ini untuk Debian 12 Bookworm.'; exit 1; }
case "$(dpkg --print-architecture)" in arm64|armhf) ;; *) echo 'Gunakan STB ARM64 atau ARMHF.'; exit 1;; esac
exec 9>/run/lintas-install.lock
flock -n 9 || { echo 'Instalasi lain sedang berjalan.'; exit 1; }
mode=${1:---install}
case "$mode" in --check|--install|--existing) ;; *) echo 'Pilihan --check, --install atau --existing'; exit 2;; esac
for f in stack/{health.py,targets.py,lintas,lintas.target,radius.conf,panel.conf} install.sh install-radius.sh radius-signup.sql; do
 [[ -f $f ]] || { echo "File tidak lengkap: $f"; exit 1; }
done
envfile=/etc/lintas-v2.env
target=/etc/systemd/system/lintas.target
if [[ -e $target && -f /usr/local/lib/lintas/managed && $mode != --check ]]; then
 echo 'Paket sudah terpasang. Menyalakan layanan tanpa mengubah konfigurasi.'
 exec /usr/local/sbin/lintas start
fi
for f in "$target" /usr/local/sbin/lintas /usr/local/lib/lintas /etc/systemd/system/{lintas-v2,freeradius}.service.d/50-lintas.conf; do
 [[ ! -e $f && ! -L $f ]] || { echo "Konflik instalasi. Periksa $f"; exit 1; }
done
panel=no
if [[ -e /var/lib/lintas-v2/versions.json || -e /usr/local/bin/lintas-v2 || -f /etc/systemd/system/lintas-v2.service ]]; then
 [[ -x /usr/local/bin/lintas-v2 && -f $envfile ]] || { echo 'Periksa instalasi Lintas yang belum lengkap.'; exit 1; }
 panel=yes
else
 sha256sum -c SHA256SUMS || { echo 'Instalasi baru membutuhkan ZIP lengkap berisi binary ARM.'; exit 1; }
fi
if [[ $mode == --existing ]]; then
 [[ $panel == yes && -d /etc/freeradius/3.0 ]] && grep -q '^LP_TARGETS=' "$envfile" || { echo 'Butuh Lintas dan FreeRADIUS lokal yang telah terhubung.'; exit 1; }
 for cmd in pg_isready python3 radclient; do command -v "$cmd" >/dev/null || { echo "Belum ada $cmd"; exit 1; }; done
else
 if [[ -e /etc/freeradius ]] || command -v freeradius >/dev/null; then
   echo 'FreeRADIUS sudah ada. Konfigurasi dipertahankan. Jika sudah terhubung ke Lintas, jalankan bash install-all.sh --existing.'
   exit 1
 fi
 if [[ -f $envfile ]] && grep -Eq '^[[:space:]]*LP_TARGETS=' "$envfile"; then
   python3 -I stack/targets.py "$envfile" check
 fi
fi
echo "Panel lama: $panel. Batasi UDP 1812/1813 ke NAS tepercaya melalui LAN/VPN."
[[ $mode != --check ]] || exit 0
if [[ $panel == no ]];then
 LP_BUNDLE=1 bash install.sh
fi
if [[ $mode != --existing ]];then
 bash install-radius.sh --install
fi
install -d -m755 /usr/local/lib/lintas /etc/systemd/system/{freeradius,lintas-v2}.service.d
install -m644 stack/health.py /usr/local/lib/lintas/
install -m755 stack/lintas /usr/local/sbin/lintas
install -m644 stack/radius.conf /etc/systemd/system/freeradius.service.d/50-lintas.conf
install -m644 stack/panel.conf /etc/systemd/system/lintas-v2.service.d/50-lintas.conf
install -m644 stack/lintas.target "$target"
systemctl daemon-reload
systemctl enable lintas.target
touch /usr/local/lib/lintas/managed
/usr/local/sbin/lintas start
if [[ $mode != --existing && $panel == no ]];then bash deploy-380.sh;fi

#!/bin/bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $EUID == 0 ]] || { echo "Jalankan sebagai root"; exit 1; }
case "$(dpkg --print-architecture)" in
 arm64) bin=lintas-arm64;;
 armhf) bin=lintas-armhf;;
 *) echo "Hanya Armbian arm64 atau armhf"; exit 1;;
esac
sha256sum -c SHA256SUMS
if systemctl is-active --quiet lintas-monitor.service; then
 echo "Versi lama masih aktif di port 8088. Lihat panduan migrasi README.md."
 exit 1
fi
if [[ -f /var/lib/lintas-v2/versions.json ]]; then
 echo 'V3 sudah terpasang. Gunakan menu Pembaruan GitHub atau bash set-repo.sh OWNER/REPO.'
 exit 1
fi
if [[ ! -f /etc/lintas-github.env ]]; then
 if [[ ${LP_BUNDLE:-} == 1 ]]; then repo=nama84383-collab/lintas-monitor; else
 read -rp 'Repo publik GitHub OWNER/REPO (Enter untuk atur nanti): ' repo
  fi
 if [[ -n $repo ]]; then
  [[ "$repo" =~ ^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$ ]] || { echo 'Format OWNER/REPO tidak valid';exit 1; }
  (umask 077; printf 'GITHUB_REPO=%s\n' "$repo" > /etc/lintas-github.env)
 fi
fi
cfg=/etc/lintas-v2.env
if [[ ! -e $cfg ]]; then
 if [[ ${LP_BUNDLE:-} == 1 ]]; then uri=''; else
 read -rsp 'URI MongoDB (tekan Enter untuk mode RAM): ' uri; echo
 fi
 if [[ -n $uri && ! $uri =~ ^mongodb(\+srv)?://.+ ]] || [[ $uri == *"'"* ]]; then
  echo "URI tidak valid. Gunakan %27 untuk petik tunggal."; exit 1
 fi
 (umask 077; printf "MONGO_URI='%s'\n" "$uri" >"$cfg")
fi
chmod 600 "$cfg"
install -m755 "$bin" /usr/local/bin/lintas-v2.new
mv -f /usr/local/bin/lintas-v2.new /usr/local/bin/lintas-v2
install -m644 lintas-v2.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable lintas-v2
systemctl restart lintas-v2
sleep 2
systemctl is-active lintas-v2
echo 'Akses melalui SSH tunnel ke 127.0.0.1:8088. Instalasi baru menggunakan admin dan kode sekali pakai. Upgrade memakai password lama.'
if [[ -f /var/lib/lintas-v2/first-login.txt ]]; then
 echo 'Baca password awal sebagai root dengan cat /var/lib/lintas-v2/first-login.txt lalu segera ganti.'
fi

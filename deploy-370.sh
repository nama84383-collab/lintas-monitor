#!/bin/bash
# Upgrade supervisor v3.6.0 or finish local SQL setup after web update.
set -euo pipefail
cd -- "$(dirname -- "$0")"
if grep -q "v3.8.0" build.sh;then echo "Untuk paket ini gunakan bash deploy-380.sh";exit 1;fi
[[ $EUID == 0 ]] || { echo 'Jalankan sebagai root';exit 1; }
d=/var/lib/lintas-v2
cfg=/etc/lintas-v2.env
[[ -s "$d/versions.json" && ! -e "$d/pending.json" && -f "$cfg" ]] || { echo 'Periksa instalasi dan pembaruan tertunda.';exit 1; }
version=$(curl --max-time 5 -fsSI http://127.0.0.1:8088/healthz | awk 'tolower($1)=="x-version:"{gsub(/\r/,"",$2);print $2}')
case "$version" in
 v3.6.0)
  arch=$(dpkg --print-architecture)
  [[ $arch == arm64 || $arch == armhf ]] || exit 1
  sha256sum -c SHA256SUMS
  ;;
 v3.7.0) echo 'Aplikasi sudah diperbarui. Hanya periksa database trafik.' ;;
 *) echo "Versi $version di luar jalur pembaruan ini"; exit 1;;
esac
umask 077
backup=$(mktemp -d /root/lintas-370-backup.XXXXXX)
echo "Cadangan privat $backup"
cp "$cfg" "$backup/"
sql=0
if grep -q '^LP_TARGETS=.*"rad1".*@127\.0\.0\.1:5432/lp_radius' "$cfg";then
 runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -1 -d lp_radius < traffic.sql
 runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d lp_radius -c "GRANT UPDATE(plan_name) ON lp_signup TO lp_radpanel"
 if ! grep -q '^LP_TRAFFIC=' "$cfg";then sql=1;fi
else
 echo 'Target rad1 lokal tidak terdeteksi. Konfigurasi PostgreSQL dipertahankan.'
fi
if [[ $version == v3.7.0 && $sql == 0 ]];then lintas status;exit 0;fi
systemctl stop lintas-v2
trap 'systemctl start lintas-v2' EXIT
[[ ! -e "$d/pending.json" ]]
cp "$d"/*.json "$backup/"
find -H "$d" -maxdepth 1 -type f -name 'qris-*.png' -exec cp -t "$backup/" -- {} +
if [[ $sql == 1 ]];then printf '\nLP_TRAFFIC=rad1\n' >>"$cfg";fi
if [[ $version == v3.6.0 ]];then
 slot=build-$(date +%s%N)
 install -o "$(stat -c %u "$d/versions.json")" -g "$(stat -c %g "$d/versions.json")" -m700 "lintas-$arch" "$d/$slot"
 printf '{"Path":"./%s","Tag":"v3.7.0"}\n' "$slot" >"$d/.next"
 chown --reference="$d/versions.json" "$d/.next"
 mv "$d/.next" "$d/pending.json"
fi
systemctl start lintas-v2
trap - EXIT
for n in {1..25};do
 if curl -fsSI --max-time 2 http://127.0.0.1:8088/healthz 2>/dev/null | grep -iq '^X-Version: v3\.7\.0[[:space:]]*$';then
  lintas status
  exit 0
 fi
 sleep 1
done
echo 'Versi v3.7.0 belum aktif. Periksa lintas status dan journalctl -u lintas-v2.'
exit 1

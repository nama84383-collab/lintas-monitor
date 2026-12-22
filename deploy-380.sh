#!/bin/bash
# Armbian STB with Lintas supervisor, local FreeRADIUS and PostgreSQL.
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $EUID == 0 ]] || { echo 'Jalankan sebagai root'; exit 1; }
umask 077
d=/var/lib/lintas-v2
cfg=/etc/lintas-v2.env
[[ -s "$d/versions.json" && ! -e "$d/pending.json" && -s "$cfg" ]]
version=$(curl --max-time 5 -fsSI http://127.0.0.1:8088/healthz | awk 'tolower($1)=="x-version:"{gsub(/\r/,"",$2);print $2}')
case "$version" in
 v3.6.0|v3.7.0)
  arch=$(dpkg --print-architecture)
  [[ $arch == arm64 || $arch == armhf ]]
  sha256sum -c SHA256SUMS
  ;;
 v3.8.0) echo 'Versi sudah aktif. Periksa migrasi PostgreSQL.' ;;
 *) echo 'Butuh v3.6.0, v3.7.0 atau v3.8.0';exit 1;;
esac
python3 -I - "$cfg" <<'PY'
import sys,json,urllib.parse
from pathlib import Path
lines=Path(sys.argv[1]).read_text().splitlines()
entry,=[s.split('=',1)[1].strip().strip("'") for s in lines if s.startswith("LP_TARGETS=")]
url=urllib.parse.urlsplit(json.loads(entry)["rad1"]["DSN"])
if (url.hostname,url.username,url.port,url.path)!=('127.0.0.1','lp_radpanel',5432,'/lp_radius'):
    sys.exit("Butuh rad1 dari installer lokal.")
if any(l.startswith("LP_BILLING=") and l!="LP_BILLING=rad1" for l in lines):
    sys.exit("Periksa LP_BILLING sebelum melanjutkan.")
PY
backup=$(mktemp -d /root/lintas380-backup.XXXXXX)
echo "Cadangan privat $backup"
cp "$cfg" "$backup/"
runuser -u postgres -- pg_dump -Fc --exclude-table-data=lp_traffic lp_radius > "$backup/lp_radius.dump"
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -1 -d lp_radius <traffic.sql
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -1 -d lp_radius <billing38.sql
check_panel(){
 for n in {1..25};do
  if curl -fsSI --max-time 2 http://127.0.0.1:8088/healthz 2>/dev/null | grep -iq '^X-Version: v3\.8\.0[[:space:]]*$';then return 0;fi
  sleep 1
 done
 echo 'Aplikasi belum siap. Periksa journalctl -u lintas-v2.'
 return 1
}
systemctl stop lintas-v2
trap 'systemctl start lintas-v2' EXIT
[[ ! -e "$d/pending.json" ]]
cp "$d"/*.json "$backup/"
find -H "$d" -maxdepth 1 -type f -name 'qris-*.png' -exec cp -t "$backup/" -- {} +
if [[ $version != v3.8.0 ]];then
 slot=build-$(date +%s%N)
 install -o "$(stat -c %u "$d/versions.json")" -g "$(stat -c %g "$d/versions.json")" -m700 "lintas-$arch" "$d/$slot"
 printf '{"Path":"./%s","Tag":"v3.8.0"}\n' "$slot" >"$d/.next"
 chown --reference="$d/versions.json" "$d/.next"
 mv "$d/.next" "$d/pending.json"
 systemctl start lintas-v2
 check_panel
 systemctl stop lintas-v2
fi
if [[ ! -e "$d/.billing-pg" ]] && [[ $(runuser -u postgres -- psql -X -At -d lp_radius -c "SELECT count(*) FROM lp_state") != 0 ]];then
 echo 'Data PostgreSQL sudah ada tanpa penanda migrasi. Periksa sebelum melanjutkan.';exit 1
fi
grep -q '^LP_TRAFFIC=' "$cfg" || printf '\nLP_TRAFFIC=rad1\n' >>"$cfg"
grep -q '^LP_BILLING=' "$cfg" || printf '\nLP_BILLING=rad1\n' >>"$cfg"
systemctl start lintas-v2
trap - EXIT
check_panel
[[ -f "$d/.billing-pg" ]]
runuser -u postgres -- psql -X -d lp_radius -c "SELECT jsonb_array_length(payload->'Accounts') AS pelanggan, jsonb_array_length(coalesce(nullif(payload->'Bills','null'::jsonb),'[]'::jsonb)) AS tagihan FROM lp_state WHERE name='book'"
lintas status

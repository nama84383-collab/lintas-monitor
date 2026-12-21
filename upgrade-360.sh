#!/bin/bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $EUID == 0 ]] || exit 1
if ! grep -q "v3.6.0" build.sh;then echo "Gunakan ZIP v3.6.0 untuk upgrade dari v3.5.2."; exit 1;fi
sha256sum -c SHA256SUMS
arch=$(dpkg --print-architecture)
[[ $arch == arm64 || $arch == armhf ]] || exit 1
d=/var/lib/lintas-v2
[[ -s $d/versions.json && ! -e $d/pending.json ]]
curl -fsSI http://127.0.0.1:8088/healthz | grep -iq '^X-Version: v3\.5\.2[[:space:]]*$' || { echo 'Khusus upgrade dari v3.5.2';exit 1; }
umask 077
backup=$(mktemp -d /root/lintas-backup.XXXXXX)
cp /etc/lintas-v2.env "$backup/"
runuser -u postgres -- pg_dump -Fc lp_radius >"$backup/radius.dump"
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -1 -d lp_radius < traffic.sql
echo "Cadangan privat di $backup"
systemctl stop lintas-v2
trap 'systemctl start lintas-v2' EXIT
cp "$d"/*.json "$backup/"
slot=build-$(date +%s%N)
install -o "$(stat -c %u "$d/versions.json")" -g "$(stat -c %g "$d/versions.json")" -m700 "lintas-$arch" "$d/$slot"
printf '{"Path":"./%s","Tag":"v3.6.0"}\n' "$slot" >"$d/.next"
chown --reference="$d/versions.json" "$d/.next"
mv "$d/.next" "$d/pending.json"
if ! grep -q '^LP_TRAFFIC=' /etc/lintas-v2.env;then printf '\nLP_TRAFFIC=rad1\n' >> /etc/lintas-v2.env;fi
systemctl start lintas-v2
trap - EXIT
sleep 3
lintas status
curl -fsSI http://127.0.0.1:8088/healthz | grep -i '^X-Version: v3\.6\.0'

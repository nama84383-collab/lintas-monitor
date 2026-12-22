#!/bin/bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
[[ $EUID == 0 && -f /etc/lintas-cloud.env && -e /var/lib/lintas-v2/.billing-pg ]] || { echo 'Periksa migrasi PostgreSQL dan /etc/lintas-cloud.env'; exit 1; }
command -v restic >/dev/null || { echo 'Pasang restic terlebih dahulu';exit 1; }
chown root:root /etc/lintas-cloud.env
chmod 600 /etc/lintas-cloud.env
install -D -m700 stack/cloud-backup.sh /usr/local/lib/lintas/cloud-backup.sh
install -m644 stack/lintas-cloud.{timer,service} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now lintas-cloud.timer
systemctl list-timers lintas-cloud.timer

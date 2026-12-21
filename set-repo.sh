#!/bin/bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo 'Jalankan sebagai root'; exit 1; }
repo=${1:-}
[[ "$repo" =~ ^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$ ]] || { echo 'Gunakan bash set-repo.sh OWNER/REPO';exit 1; }
umask 077
printf 'GITHUB_REPO=%s\n' "$repo" > /etc/lintas-github.env
chmod 600 /etc/lintas-github.env
if systemctl is-active --quiet lintas-v2;then
 systemctl restart lintas-v2
fi
echo "Sumber rilis https://github.com/$repo"

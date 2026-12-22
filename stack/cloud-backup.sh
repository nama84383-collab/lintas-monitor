#!/bin/bash
set -euo pipefail
umask 077
: "${RESTIC_REPOSITORY:?Siapkan repositori restic}"
: "${RESTIC_PASSWORD_FILE:?Tentukan file password restic}"
[[ -r "$RESTIC_PASSWORD_FILE" && -e /var/lib/lintas-v2/.billing-pg ]]
export GOMAXPROCS=1 GOMEMLIMIT=128MiB
# Never prune automatically. A failed pg_dump must not be reported as successful.
runuser -u postgres -- pg_dump -Fc lp_radius | restic --no-cache backup --stdin --stdin-filename lp_radius.dump --tag lintas-db
notice=$(mktemp /var/lib/lintas-v2/.cloud-XXXXXX)
printf '{"last":"%s"}\n' "$(date -Is)" > "$notice"
chown --reference=/var/lib/lintas-v2/versions.json "$notice"
mv "$notice" /var/lib/lintas-v2/cloud-status.json

#!/bin/bash
# Dedicated fresh Debian 12 host with Lintas already installed. Never overwrite an existing RADIUS setup.
set -euo pipefail
umask 077
cd -- "$(dirname "$0")"
[[ $EUID == 0 ]] || { echo 'Jalankan sebagai root'; exit 1; }
. /etc/os-release
[[ ${VERSION_CODENAME:-} == bookworm ]] || { echo 'Otomatis hanya untuk Debian Bookworm'; exit 1; }
envfile=/etc/lintas-v2.env
root=/etc/freeradius/3.0
[[ -f "$envfile" && -f radius-signup.sql ]] || { echo 'Pasang Lintas dan ekstrak ZIP lengkap dahulu'; exit 1; }
if [[ -e /etc/freeradius ]] || command -v freeradius >/dev/null; then
 echo 'Sudah ada FreeRADIUS. Gunakan bagian instalasi lama di RADIUS.md.'
 exit 1
fi
if grep -Eq '^[[:space:]]*LP_TARGETS=' "$envfile"; then
 python3 -I stack/targets.py "$envfile" check
fi
if [[ ${1:-} != --install ]]; then
 echo 'Pemeriksaan awal lolos. Batasi UDP 1812/1813 dari LAN manajemen sebelum menjalankan bash install-radius.sh --install.'
 exit 0
fi
if [[ -e /etc/systemd/system/freeradius.service || -L /etc/systemd/system/freeradius.service || -L /run/systemd/system/freeradius.service ]]; then
 echo 'Periksa unit FreeRADIUS lama terlebih dahulu.'; exit 1
fi
apt-get update
# Prevent a package post-install hook from starting the stock server before setup.
systemctl mask --runtime freeradius.service
trap 'systemctl unmask --runtime freeradius.service' EXIT
DEBIAN_FRONTEND=noninteractive apt-get install -y postgresql freeradius freeradius-postgresql freeradius-utils python3 openssl
systemctl unmask --runtime freeradius.service
trap - EXIT
systemctl stop freeradius
systemctl enable --now postgresql
schema="$root/mods-config/sql/main/postgresql/schema.sql"
test -f "$schema"
pg(){ (cd / && runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 "$@"); }
dbpw=$(openssl rand -hex 24)
webpw=$(openssl rand -hex 24)
statuskey=$(openssl rand -hex 24)
backup=$(mktemp -d /root/lintas-radius.XXXXXX)
cp -a "$root" "$envfile" "$backup/"
echo "Cadangan awal $backup"
pg postgres <<SQL
CREATE ROLE lp_freeradius LOGIN PASSWORD '$dbpw';
CREATE ROLE lp_radpanel LOGIN PASSWORD '$webpw';
CREATE DATABASE lp_radius OWNER lp_freeradius;
SQL
{ echo 'SET ROLE lp_freeradius;'; cat "$schema"; echo; cat radius-signup.sql; } | pg -1 lp_radius
pg lp_radius <<'SQL'
GRANT USAGE ON SCHEMA public TO lp_radpanel;
GRANT SELECT ON radacct,radgroupcheck TO lp_radpanel;
GRANT SELECT(username,reply,authdate) ON radpostauth TO lp_radpanel;
GRANT SELECT,INSERT ON radgroupreply,radcheck,radreply,lp_signup TO lp_radpanel;
GRANT UPDATE(plan_name) ON lp_signup TO lp_radpanel;
GRANT SELECT,INSERT,UPDATE ON nas,radusergroup,lp_access TO lp_radpanel;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO lp_radpanel;
SQL
export LP_DB_PASS="$dbpw" LP_STATUS="$statuskey"
python3 - "$root" <<'PY'
import os,re,sys,pathlib
root=pathlib.Path(sys.argv[1])
p=root/'mods-available/sql'
s=p.read_text()
for k,v in dict(dialect='"postgresql"',driver='"rlm_sql_postgresql"',server='"127.0.0.1"',port='5432',login='"lp_freeradius"',password='"'+os.environ['LP_DB_PASS']+'"',radius_db='"lp_radius"',read_clients='yes').items():
 pat=r'^#?\s*'+k+r'\s*=.*$'
 s,n=re.subn(pat,'\t'+k+' = '+v,s,count=1,flags=re.M)
 if n!=1:sys.exit('Konfigurasi tidak dikenal: '+k)
p.write_text(s)
p=root/'clients.conf'
s,n=re.subn(r'^(\s*secret\s*=\s*)testing123\s*$',lambda m:m[1]+os.environ['LP_STATUS'],p.read_text(),flags=re.M)
if not n:sys.exit('Periksa secret localhost')
p.write_text(s)
p=root/'mods-config/sql/main/postgresql/queries.conf'
s=p.read_text()
token='%{%{User-Password}:-%{Chap-Password}}'
if token not in s:sys.exit('Periksa query postauth')
p.write_text(s.replace(token,''))
PY
unset LP_DB_PASS LP_STATUS
chown root:freerad "$root/mods-available/sql" "$root/clients.conf"
chmod 640 "$root/mods-available/sql" "$root/clients.conf"
ln -s ../mods-available/sql "$root/mods-enabled/sql"
freeradius -XC > "$backup/validation.log" 2>&1 || { echo "Periksa $backup/validation.log secara lokal"; exit 1; }
systemctl enable --now freeradius
systemctl is-active --quiet freeradius
chmod 600 "$envfile"
LP_WEB_PASSWORD="$webpw" LP_LOCAL_SECRET="$statuskey" python3 -I stack/targets.py "$envfile" write
systemctl restart lintas-v2
echo 'Masuk ulang sebagai Admin. Pilih RADIUS → rad1 → Tes SQL dan Tes FreeRADIUS. Isolir otomatis nonaktif.'

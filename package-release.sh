#!/bin/bash
set -euo pipefail
cd -- "$(dirname "$0")"
sha256sum -c SHA256SUMS
for f in stack/cloud-backup.sh install*.sh upgrade-*.sh deploy-*.sh stack/lintas; do bash -n "$f"; done
python3 demo.py
python3 - <<'PY'
from pathlib import Path
from subprocess import check_output
from zipfile import ZipFile, ZIP_DEFLATED
import re
demo=Path(re.search(r"Path\('(Lintas-[^']+-Demo.html)'\)",Path("demo.py").read_text()).group(1))
files=check_output(["git","ls-files","-z"]).decode().strip("\0").split("\0")
files.extend(["lintas-arm64","lintas-armhf","SHA256SUMS",demo.name])
archive="Lintas-STB-All-in-One.zip"
with ZipFile(archive,"w",ZIP_DEFLATED) as z:
    for name in files:
        path=Path(name)
        if path.is_symlink() or not path.is_file() or path.suffix in {".env",".key",".pem"} or path.name in {"config.json","customers.json","first-login.txt"}:
            raise SystemExit("Periksa isi paket "+name)
        z.write(path,"lintas-stb/"+name)
with ZipFile(archive) as z:
    if z.testzip() is not None:
        raise SystemExit("ZIP rusak")
    for name in ["deploy-380.sh","DEPLOY-380.md","billing38.sql","console38.js","stack/cloud-backup.sh","deploy-370.sh","DEPLOY-370.md","finance.go","finance.html","finance.js","install-all.sh","stack/lintas","stack/targets.py","stack/health.py","install-radius.sh","radius-signup.sql","SATU-STB.md"]:
        z.getinfo("lintas-stb/"+name)
PY
sha256sum Lintas-STB-All-in-One.zip > Lintas-STB-All-in-One.zip.sha256

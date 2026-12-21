"""Append local RADIUS while preserving supported LP_TARGETS definitions."""
import json
import os
from pathlib import Path
import re
import sys
import tempfile

def merge(path, write=False):
    original=path.read_text() if path.exists() else ""
    lines=original.splitlines(keepends=True)
    indices=[i for i,line in enumerate(lines) if re.match(r"^\s*LP_TARGETS\s*=",line)]
    if len(indices)>1:
        raise ValueError()
    targets={}
    if indices:
        value=lines[indices[0]].split("=",1)[1].strip()
        if value.startswith("'") and value.endswith("'"):
            value=value[1:-1]
        elif value and not value.startswith("{"):
            raise ValueError()
        targets=json.loads(value or "{}")
    if not isinstance(targets,dict) or "rad1" in targets or any(not isinstance(t,dict) or t.get("DSN") for t in targets.values()):
        raise ValueError()
    if not write:
        return
    pw=os.environ["LP_WEB_PASSWORD"]
    key=os.environ["LP_LOCAL_SECRET"]
    targets["rad1"]={"DSN":"postgres://lp_radpanel:"+pw+"@127.0.0.1:5432/lp_radius?sslmode=disable&connect_timeout=4","StatusSecret":key}
    encoded=json.dumps(targets,separators=(",",":")).replace("'","\\u0027")
    new="LP_TARGETS='"+encoded+"'\n"
    if indices:
        lines[indices[0]]=new
    else:
        lines.append("\n"+new)
    with tempfile.NamedTemporaryFile(dir=path.parent,mode="w",delete=False) as f:
        f.writelines(lines)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name,path)

if __name__=="__main__":
    try:
        merge(Path(sys.argv[1]),sys.argv[2]=="write")
    except (OSError, ValueError, KeyError, TypeError):
        sys.exit("Periksa LP_TARGETS. Jika sudah ada RADIUS gunakan --existing. Konfigurasi tidak ditimpa.")

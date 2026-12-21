"""Read-only checks for a local installation. Never print connection strings."""
import http.client
import json
import os
import pathlib
import re
import subprocess
import time

def panel():
    for _ in range(12):
        connection = http.client.HTTPConnection("127.0.0.1", 8088, timeout=2)
        try:
            connection.request("HEAD", "/healthz")
            reply = connection.getresponse()
            version = reply.getheader("X-Version", "")
            if reply.status == 204 and re.fullmatch(r"v\d+\.\d+\.\d+", version):
                print("Lintas 8088              siap", version)
                return True
        except (OSError, http.client.HTTPException):
            pass
        finally:
            connection.close()
        time.sleep(0.5)
    print("Lintas 8088              /healthz gagal")
    return False

def status_test(secret):
    if not re.fullmatch(r"[A-Za-z0-9_@+=./:-]{16,128}",secret):
        return False
    r,w = os.pipe()
    with os.fdopen(r,"rb") as rd:
        with os.fdopen(w,"wb") as wr:
            wr.write((secret+"\n").encode())
        result=subprocess.run(["/usr/bin/radclient","-t","2","-r","1","-S",
            "/proc/self/fd/"+str(rd.fileno()),"127.0.0.1:1812","status"],
            pass_fds=(rd.fileno(),),input=b"Message-Authenticator = 0x00\n",
            capture_output=True,timeout=5)
        return result.returncode==0 and b"Received Access-Accept" in result.stdout

def radius():
    try:
        lines=pathlib.Path("/etc/lintas-v2.env").read_text().splitlines()
        line=next(x for x in reversed(lines) if x.startswith("LP_TARGETS="))
        targets=json.loads(line.split("=",1)[1].strip().strip("'"))
        key=next(t["StatusSecret"] for t in targets.values() if t.get("DSN") and t.get("StatusSecret"))
        return status_test(key)
    except (OSError,StopIteration,ValueError,TypeError,AttributeError,subprocess.SubprocessError):
        return False

if __name__=="__main__":
    ok=panel()
    result=radius()
    print("RADIUS 1812              "+("Access-Accept" if result else "belum terverifikasi, cek StatusSecret lokal dan radclient"))
    raise SystemExit(0 if ok and result else 1)

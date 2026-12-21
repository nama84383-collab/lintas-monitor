#!/usr/bin/env python3
"""STB lokal, dijalankan root setelah upgrade. Tidak login ke router."""
from pathlib import Path
from ipaddress import IPv4Address, IPv4Network
import os, json, re, secrets, subprocess, tempfile, sys
base=Path(__file__).resolve().parent
server="172.16.50.6"

def save(path,txt):
    with tempfile.NamedTemporaryFile(mode='w',dir=path.parent,delete=False) as f:
        f.write(txt)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name,path)

def ask(prompt,default):
    return input(f'{prompt} [{default}] ').strip() or default

def check(ok,msg):
    if not ok:
        sys.exit(msg)

def run(args,**kw):
    return subprocess.run(args,check=True,**kw)

def setup():
    check((base/"traffic.sql").exists(),"Ekstrak seluruh isi paket")
    check(os.geteuid()==0,"Jalankan sebagai root")
    os.umask(0o077)
    cfg=Path('/etc/lintas-v2.env')
    lines=cfg.read_text().splitlines()
    idx,=[i for i,l in enumerate(lines) if l.startswith('LP_TARGETS=')]
    ts=json.loads(lines[idx].split('=',1)[1].strip().strip("'"))
    rad=ts["rad1"]
    check(rad["DSN"].startswith('postgres://lp_radpanel:') and '@127.0.0.1:5432/lp_radius?' in rad['DSN'],'Butuh rad1 lokal dari install-all.sh')
    check(rad.get('IsolateGroup','LP-ISOLIR')=='LP-ISOLIR','Grup isolir lama berbeda')
    code=ask("Kode POP baru","pop1")
    check(re.fullmatch('[A-Za-z][A-Za-z0-9_-]{0,14}',code) and code not in ts,'Kode tidak valid atau sudah ada')
    nas=str(IPv4Address(ask("IP sumber NAS MikroTik","172.16.50.1")))
    check(IPv4Address(nas).is_private and nas!=server and nas not in rad.get('CoA',{}) and not any(t.get('NAS')==nas for t in ts.values()),"Gunakan IP LAN NAS baru")
    net=IPv4Network(ask("Subnet baru khusus PPPoE, pastikan kosong","10.70.0.0/24"))
    check(net.is_private and 16<=net.prefixlen<=29 and not net.overlaps(IPv4Network('172.16.50.0/29')) and IPv4Address(nas) not in net,'Subnet tidak sesuai')
    for t in ts.values():
        if t.get('Gateway'):
            check(IPv4Address(t['Gateway']) not in net and net.network_address not in IPv4Network(t.get('Subnet',t['Gateway']+'/32')),'Pool POP bertumpuk')
    path=Path('/root')/('lintas-'+code)
    check(not path.exists(),'Folder tujuan sudah ada')
    check(input(f'Buat NAS {nas}, pool {net}, dan restart FreeRADIUS + panel? Ketik YA: ')=='YA','Dibatalkan')
    path.mkdir(mode=0o700)
    secret,password,keypass=[secrets.token_hex(24) for _ in range(3)]
    run(['openssl','req','-new','-x509','-newkey','rsa:2048','-nodes','-days','730','-keyout','key.pem','-out','ca.pem','-subj','/CN=lintas-'+code,'-addext','subjectAltName=IP:'+nas,'-addext','extendedKeyUsage=serverAuth'],cwd=path,stderr=subprocess.DEVNULL)
    run(['openssl','pkcs12','-export','-inkey','key.pem','-in','ca.pem','-name','lintas-'+code,'-out','lintas.p12','-passout','stdin'],cwd=path,input=(keypass+'\n').encode())
    (path/'key.pem').unlink()
    ts[code]=dict(NAS=nas,URL='https://'+nas,User='lintas-'+code,Password=password,CA=(path/'ca.pem').read_text(),Gateway=str(net[1]),Subnet=str(net),Ranges=str(net[2])+'-'+str(net[-2]),Pool='LP-'+code,Radius='rad1')
    rad.setdefault('CoA',{})[nas]=3799
    rad['IsolateGroup']='LP-ISOLIR'
    lines[idx]="LP_TARGETS='"+json.dumps(ts,separators=(',',':')).replace("'","\\u0027")+"'"
    if not any(l.startswith("LP_PORTAL=") for l in lines) and input("Aktifkan halaman bawaan jika port 5000 kosong? [y/T] ").lower()=="y":
        import socket
        with socket.socket() as test:
            try:
                test.bind((server,5000))
                lines.append("LP_PORTAL=1")
            except OSError:
                print("Alamat tidak tersedia, web bawaan dilewati.")
    if not any(l.startswith('LP_TRAFFIC=') for l in lines):
        lines.append('LP_TRAFFIC=rad1')
    script=(base/'router.rsc.in').read_text()
    for k,v in dict(NAS=nas,POP=code,KEYPASS=keypass,PASSWORD=password,SECRET=secret).items():
        script=script.replace('@'+k+'@',v)
    save(path/'lintas.rsc',script)
    save(path/'before.env',cfg.read_text())
    sql=(base/'traffic.sql').read_text()+f"""
LOCK TABLE nas IN SHARE ROW EXCLUSIVE MODE;
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM nas WHERE nasname='{nas}' OR shortname='{code}') THEN
 RAISE EXCEPTION 'NAS duplikat';
 END IF;
 INSERT INTO nas(nasname,shortname,type,secret) VALUES('{nas}','{code}','mikrotik','{secret}');
END $$;
"""
    run(['runuser','-u','postgres','--','psql','-X','-1','-v','ON_ERROR_STOP=1','-d','lp_radius'],input=sql.encode(),stderr=subprocess.DEVNULL)
    save(cfg,'\n'.join(lines)+'\n')
    print('File privat untuk WinBox di',path,'lintas.p12 dan lintas.rsc. Jangan unggah ke GitHub.')
    run(['freeradius','-XC'],stdout=subprocess.DEVNULL)
    run(['systemctl','restart','freeradius','lintas-v2'])
    run(['lintas','status'])

if __name__=='__main__':
    try:
        setup()
    except (OSError,ValueError,KeyError,subprocess.CalledProcessError):
        sys.exit('Periksa konfigurasi lokal, duplikasi NAS dan status layanan. Periksa folder /root/lintas-<POP> sebelum mengulangi.')

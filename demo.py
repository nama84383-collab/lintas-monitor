from pathlib import Path
s=Path('index.html').read_text()
s=s[:s.index('async function api')] + """
$('demo').hidden=false
let auth=false,ver='v3.0.0',prev=''
function generate(d){
let list=Array.from({length:55},(_,i)=>({Name:i<50?'<'+d.Prefix+'solo-'+String(i+1).padStart(3,'0')+'>':['ether1-WAN','ether2-LAN','ether3','sfp1','bridge'][i-50],PPP:i<50,Up:i!=52,Valid:i!=52,Tx:i<50?16*Math.exp(-i*.12):55+i,Rx:i<50?3*Math.exp(-i*.1):80+i}))
return {...d,Community:'',Ports:list,Status:'Online',DB:'Simulasi',At:Date.now()}
}
let simulated=[generate({ID:'demo',Name:'POP Colomadu',Host:'172.16.50.1',Port:161,Prefix:'pppoe-'})]
async function api(path,obj){
 if(path==='login'&&obj.User==='admin'&&obj.Pass==='admin'){auth=true;return false}
 if(!auth)throw Error('Demo menggunakan admin / admin')
 if(['version','check','apply','rollback'].includes(path)){
 if(path==='apply'||path==='rollback'){prev=ver;ver=obj.Tag;return {Simulation:true}}
 return {Version:ver,Previous:prev,Repo:'contoh/lintas-monitor',Arch:'arm64',Enabled:true,Latest:path==='check'?'v3.1.0':'',New:path==='check'&&ver==='v3.0.0',Note:'Simulasi GitHub · tanpa unduhan.'}
 }
 if(path==='api')return [...simulated]
 if(path==='test')return 55
 if(path==='save'){let d=generate({...obj,ID:obj.ID||String(Date.now())});simulated=simulated.filter(v=>v.ID!==d.ID);simulated.push(d);return d.ID}
 if(path==='delete'){simulated=simulated.filter(d=>d.ID!==obj.ID);return true}
 if(path==='logout')return true
 let q=new URLSearchParams(path.split('?')[1]),p=simulated.find(v=>v.ID===q.get('id')).Ports.find(p=>p.Name===q.get('n')),m=60*Number(q.get('h'))
 return !p?.Valid?[]:Array.from({length:m},(_,i)=>[Date.now()-(m-1-i)*60000,p.Rx*(1+.38*Math.sin(i*.63)+.5*Math.random()),p.Tx*(1+.2*Math.cos(i*.34)+.3*Math.sin(i*.18)+.35*Math.random())])
}
""" +s[s.index("$('login').onsubmit"):]
Path('Lintas-V3-Demo.html').write_text(s)

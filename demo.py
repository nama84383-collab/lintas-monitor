from pathlib import Path
s=Path('index.html').read_text().replace('<!--customers-->',Path('customers.html').read_text()+Path('console38.html').read_text()+Path('finance.html').read_text()+Path('radius.html').read_text()).replace('/*customers*/',Path('customers.js').read_text().replace('if(a.Consent)','if(false)')+Path('console38.js').read_text()+Path('finance.js').read_text()+Path('radius.js').read_text())
s=s[:s.index('async function api')] + """
$('demo').hidden=false
let auth=false,ver='v3.8.0',prev=''
let book={POPs:{pop1:{NAS:'172.16.50.1',Pool:'LP-pop1',Ranges:'10.70.0.2-10.70.0.254',Radius:'rad1'}},Offers:[{ID:'demo-offer',Name:'Rumah 20 Mbps',Profile:'rumah20',POP:'pop1',Pool:'LP-pop1',Down:20,Up:10,Price:150000,Router:'pop1',Mode:'lokal'}],Accounts:[]}
book.Today=new Date().toISOString().slice(0,10)
book.Accounts=['Ayu · Demo','Bagus · Demo','Dian · Demo'].map((Name,i)=>({ID:'demo-id-'+i,Name,Username:'demo'+(i+1),Phone:'08••••',Offer:book.Offers[0],POP:'pop1',Status:'Terdaftar',Due:book.Today.slice(0,8)+['01','15','28'][i],Monthly:true,Invoice:'LP-DEMO-00'+(i+1),Paid:i===1?book.Today:'',Commission:10000,Sales:'Tim Demo'}))
book.Bills=book.Accounts.map(a=>({ID:a.Invoice,Customer:a.ID,Name:a.Name,Plan:a.Offer.Name,Amount:a.Offer.Price,Due:a.Due,Period:a.Due.slice(0,7),Paid:a.Paid,Method:a.Paid?'Transfer':'',Commission:a.Commission,Sales:a.Sales}))
book.Assets=[{ID:'gp1',Name:'GPON',Kind:'OLT',Location:'-7.5300,110.7500'},{ID:'odp1',Name:'ODP 01',Kind:'ODP',Location:'-7.5280,110.7550',Capacity:8}]
book.Fibers=[{ID:'f1',Name:'Feeder 01',Path:[{Lat:-7.53,Lon:110.75},{Lat:-7.528,Lon:110.751},{Lat:-7.528,Lon:110.755}]}]
book.Alarms=[{At:'08.20 WIB',Device:'GPON',Serial:'DEMO-001',State:'LOS'},{At:'08.12 WIB',Device:'GPON',Serial:'DEMO-002',State:'Dying gasp'}]
book.Coordinates={'demo-id-1':{Lat:-7.534,Lon:110.756}}
let demoRouters=[{Code:'pop1',IP:'172.16.50.1',User:'demo',Port:8729,Native:true,Pool:'LP-pop1',Range:'10.70.0.2-10.70.0.254',Gateway:'10.70.0.1',Radius:'rad1'}]
function simulate(q){
 let a=q.Customer||{},i=book.Accounts.findIndex(x=>x.ID===a.ID),v=book.Accounts[i],k=q.Action
 if(k==='monitor')return {'pop:pop1':'Simulasi',...Object.fromEntries(book.Accounts.map(x=>[x.ID,'Demo · online']))}
 if(k==='isolate'||k==='restore'){v.Isolated=k==='isolate';return book}
 if(k==='offer'&&q.Offer.POP){q.Offer.Pool='LP-pop1';q.Offer.Profile='LP-demo'}
 if(k==='offer')book.Offers.push({...q.Offer,ID:String(Date.now())})
 else if(k==='toggle')book.Offers.find(o=>o.ID===q.Offer.ID).Disabled=q.Offer.Disabled
 else if(k==='discard')book.Accounts.splice(i,1)
 else if(k==='bill')v.Invoice='DEMO-'+Date.now()
 else if(k==='paid')v.Paid=new Date().toLocaleDateString('id-ID')
 else if(k!=='list'){
  let offer=book.Offers.find(o=>o.ID===a.PlanID&&!o.Disabled)
  if(k!=='draft'&&(!offer||!a.Username||!a.Address||!a.Due))throw Error('Lengkapi paket, username, alamat dan jatuh tempo.')
  if(a.Username&&book.Accounts.some(x=>x.ID!==a.ID&&x.Username===a.Username))throw Error('Username sudah dipakai.')
  let row={...a,Offer:offer,Status:k==='draft'?'Draf':k==='submit'?'Pengajuan':'Terdaftar',Invoice:k==='invoice'?'DEMO-'+Date.now():''}
  if(v)book.Accounts[i]=row;else book.Accounts.push(row)
 }
 return book
}
function generate(d){
if(d.OLT)return {...d,Community:'',Interval:60,Status:'Online',DB:'Simulasi',At:Date.now(),Health:{Identity:'POP Demo',Model:'V1600GS',Uptime:94324},Ports:['GPON0/1','GE0/1','GE0/2'].map((Name,i)=>({Name,Up:i<2,Valid:i<2,Rx:i?145:29,Tx:i?29:145})),Optical:{Total:4,Online:3,Rows:Array.from({length:4},(_,i)=>({Index:'1.'+(i+1),Description:'Rumah '+(i+1),Serial:'DEMO000'+i,Status:i===3?'Offline':'Online',RX:i===3?'':(-19.6-i)+' dBm',TX:i===3?'':'2.1 dBm'}))}}

let list=Array.from({length:55},(_,i)=>({Name:i<50?'<'+d.Prefix+'solo-'+String(i+1).padStart(3,'0')+'>':['ether1-WAN','ether2-LAN','ether3','sfp1','bridge'][i-50],PPP:i<50,Up:i!=52,Valid:i!=52,Tx:i<50?16*Math.exp(-i*.12):55+i,Rx:i<50?3*Math.exp(-i*.1):80+i}))
return {...d,Interval:d.Interval||60,Health:{Identity:d.Name,Model:'RB5009UG+S+',RouterOS:'7.x',CPU:24,Memory:36,Temperature:41.2,Uptime:1678901},Events:[{At:Date.now()-60100,Name:'<pppoe-solo-017>',Status:'Tersambung ulang'},{At:Date.now()-181000,Name:'ether3',Status:'Link down'}],Community:'',Ports:list,Status:'Online',DB:'Simulasi',At:Date.now()}
}
let simulated=[generate({ID:'demo',Name:'POP Colomadu',Host:'172.16.50.1',Port:161,Prefix:'pppoe-'})]
simulated.push(generate({OLT:true,ID:'olt',Host:'192.168.1.8',Name:'GLOBAL GPON 1 PON',Port:161}))
let radDemo={Targets:['rad-demo'],Message:'Simulasi lokal',Accounts:50,Open:48,Fresh:47,Auto:false,
NAS:[{id:'1',name:'POP-Solo',ip:'172.16.50.1',type:'other'}],Groups:[{name:'rumah20',attribute:'Mikrotik-Rate-Limit',value:'5M/20M'}],
Users:Array.from({length:50},(_,i)=>({username:'solo-'+(i+1),profile:'rumah20'})),Rejects:[{username:'demo-51',reply:'Access-Reject',stamp:'10.42 WIB'}]}
radDemo.Sessions=radDemo.Users.slice(0,48).map((u,i)=>({...u,id:String(i+1),ip:'10.0.1.'+(i+1),nas:'172.16.50.1',seen:'10.45',state:i===47?'Periksa':'Baru',up:8200000*(i+1),down:37000000*(i+1)}))
async function api(path,obj){
 if(path==='login'&&obj.User==='admin'&&obj.Pass==='admin'){auth=true;return false}
 if(!auth)throw Error('Demo menggunakan admin / admin')
 if(path==='network'){
  const n=obj.Network
  if(n.Action==='list')return {Routers:demoRouters,Radius:['rad1'],Postgres:true}
  if(n.Action==='neighbors')return [{from:'pop1',to:'Switch Colomadu',ip:'172.16.50.2',port:'ether2'},{from:'pop1',to:'POP Utara',ip:'172.16.50.3',port:'ether3'}]
  if(n.Action==='point'){const a=book.Assets.find(x=>x.ID===n.ID),p=n.Fiber.Path[0];if(a)a.Location=p.Lat+','+p.Lon;else book.Coordinates[n.ID]=p}
  else if(n.Action==='fiber')book.Fibers.push({...n.Fiber,ID:String(Date.now())})
  else if(n.Action==='deleteFiber')book.Fibers=book.Fibers.filter(v=>v.ID!==n.ID)
  else if(n.Action==='bind'){book.Bindings??={};book.Bindings[n.ID]={...n.Binding,State:'simulasi'}}
  else if(n.Action==='save'||n.Action==='remove'){demoRouters=demoRouters.filter(v=>v.Code!==n.Router.Code);if(n.Action==='save')demoRouters.push({...n.Router,Password:'',CA:''})}
  else if(n.Action==='test')return 'POP simulasi'
  else throw Error('Hanya simulasi. Tidak ada perintah yang dikirim.')
  return 'Data demo tersimpan sementara.'
 }
 if(path==='radius'){
 let q=obj.Radius
 if(q.Action==='nas'){let id=String(q.ID||radDemo.NAS.length+1);radDemo.NAS=radDemo.NAS.filter(n=>n.id!==id).concat({id,name:q.Name,ip:q.IP,type:'other'})}
 if(q.Action==='group')radDemo.Groups.push({name:q.Group,attribute:'Mikrotik-Rate-Limit',value:q.Rate})
 return radDemo
 }
 if(path==='customers')return simulate(obj.Order)
 if(path==='staff'&&obj.Finance.Action==='list')return {}
 if(path==='existing'&&obj.Order.Action==='sources')return {}
 if(['gateway','staff','existing'].includes(path))throw Error('Gunakan server STB untuk integrasi ini.')
 if(path==='finance'||path==='qris'){
 const q=obj.Finance
 book.Today=new Date().toISOString().slice(0,10);book.Bills??=[];book.Result=''
 for(const a of book.Accounts)if(a.Invoice&&!book.Bills.some(v=>v.ID===a.Invoice))book.Bills.push({ID:a.Invoice,Customer:a.ID,Name:a.Name,Plan:a.Offer.Name,Amount:a.Offer.Price,Due:a.Due,Period:a.Due.slice(0,7),Paid:'',Sales:a.Sales,Commission:a.Commission})
 const a=book.Accounts.find(x=>x.ID===q.ID),v=book.Bills.find(x=>x.ID===q.ID)
 if(q.Action==='pay'){Object.assign(v,{Paid:book.Today,Method:q.Method,Reference:q.Reference});book.Accounts.find(x=>x.ID===v.Customer).Paid=v.Paid}
 else if(q.Action==='schedule')Object.assign(a,{Monthly:q.Monthly,AutoCut:q.AutoCut,Grace:q.Grace})
 else if(q.Action==='settle')v.Settled=book.Today
 else if(q.Action==='ticket'){book.Tickets??=[];book.Tickets=book.Tickets.filter(t=>t.ID!==q.Ticket.ID);book.Tickets.push({...q.Ticket,ID:q.Ticket.ID||String(Date.now()),Updated:book.Today})}
 else if(q.Action==='asset'){book.Assets??=[];book.Assets.push({...q.Asset,ID:String(Date.now())})}
 else if(q.Action!=='list')throw Error('Fungsi ini tersedia di server STB.')
 return book
 }
 if(['version','check','apply','rollback'].includes(path)){
 if(path==='apply'||path==='rollback'){prev=ver;ver=obj.Tag;return {Simulation:true}}
 return {Version:ver,Previous:prev,Repo:'contoh/lintas-monitor',Arch:'arm64',Enabled:true,Latest:path==='check'?'v3.9.0':'',New:path==='check'&&ver==='v3.8.0',Note:'Simulasi GitHub · tanpa unduhan.'}
 }
 if(path==='password')throw Error('Password tidak dapat diganti pada demo.')
 if(path==='api')return [...simulated]
 if(path==='onu'){let d=simulated.find(d=>d.ID===obj.ID);d.Labels??={};if(obj.Remove)delete d.Labels[obj.Label.Index];else d.Labels[obj.Label.Index]=obj.Label;return true}
 if(path==='test')return obj.OLT?{Model:'V1600GS',Interfaces:3,ONUs:4}:55
 if(path==='save'){let d=generate({...simulated.find(i=>i.ID===obj.ID),...obj,ID:obj.ID||String(Date.now())});simulated=simulated.filter(v=>v.ID!==d.ID);simulated.push(d);return d.ID}
 if(path==='delete'){simulated=simulated.filter(d=>d.ID!==obj.ID);return true}
 if(path==='logout')return true
 let q=new URLSearchParams(path.split('?')[1]),p=simulated.find(v=>v.ID===q.get('id')).Ports.find(p=>p.Name===q.get('n')),m=60*Number(q.get('h'))
 if(q.get('n')===allName)p={Valid:true,Rx:30,Tx:140}
 return !p?.Valid?[]:Array.from({length:m},(_,i)=>[Date.now()-(m-1-i)*60000,p.Rx*(1+.38*Math.sin(i*.63)+.5*Math.random()),p.Tx*(1+.2*Math.cos(i*.34)+.3*Math.sin(i*.18)+.35*Math.random())])
}
""" +s[s.index("$('login').onsubmit"):]
Path('Lintas-V3.8.0-Demo.html').write_text(s)

function showProblem(code,text){
 const p=$('problem')
 $('problemCode').textContent=code||'Offline'
 $('problemTitle').textContent=code===403?'Akses terbatas':code===404?'Tidak ditemukan':'Permintaan gagal'
 $('problemDetail').textContent=text
 $('problemOk').onclick=()=>p.close()
 if(!p.open)p.showModal()
}
const network38=q=>api('network',{Network:q})
function field38(box,label,value='',type='text',max=160){
 let l=uiNode('label',label),f=uiNode(type==='textarea'?'textarea':Array.isArray(type)?'select':'input')
 if(Array.isArray(type))for(const x of type){let [v,t]=Array.isArray(x)?x:[x,x];f.add(new Option(t,v))}
 else if(type!=='textarea')f.type=type
 if(type==='checkbox')f.checked=!!value
 else if(value!==null)f.value=value??''
 f.autocomplete='off';if(!Array.isArray(type))f.maxLength=max
 l.append(f);box.append(l);return f
}
let hubVersion=0,closeHubView=()=>{}
async function hub38(section){
 closeHubView();closeHubView=()=>{}
 const version=++hubVersion,dialog=$('hub'),body=$('hubContent')
 $('hubTitle').textContent=section
 $('hubClose').onclick=()=>dialog.close()
 $('hubRefresh').onclick=()=>hub38(section)
 dialog.onclose=()=>{++hubVersion;closeHubView();body.replaceChildren()}
 const info=(msg='',bad=false)=>{if(version!==hubVersion)return;$('hubInfo').textContent=msg;$('hubInfo').className=bad?'error':'green'}
 if(!dialog.open)dialog.showModal()
 dialog.scrollTop=0;body.replaceChildren();info('Memuat…')
 let busy=false
 async function run(q,refresh=true){
  if(busy||version!==hubVersion)return
  busy=true;info('Memproses…')
  try{let result=await network38(q);if(version!==hubVersion)return
   if(refresh){await hub38(section);if(dialog.open)$('hubInfo').textContent=result}else info(result)
   return result
  }catch(e){info(e.message,true);dialog.scrollTop=0}finally{busy=false}
 }
 try{
  if(section==='Router & POP'){
   const d=await network38({Action:'list'})
   if(version!==hubVersion)return
   info()
   ledgerCards(body,[['POP terdaftar',String(d.Routers.length),'Konfigurasi tersimpan'],['Billing',d.Postgres?'PostgreSQL':'JSON lokal',d.Payment?'QRIS Midtrans aktif':'Pembayaran manual'],['GenieACS',d.ACS?'Terkonfigurasi':'Belum diatur',d.Cloud?'Log backup tersedia':'Periksa backup cloud']])
   function edit(r={}){
    body.replaceChildren();info('Gunakan API-SSL dengan sertifikat yang sesuai IP. Pengaturan RADIUS dan firewall diperiksa terpisah.')
    let fields=uiNode('div','','deskGrid'),tools=uiNode('div','','group');body.append(fields,tools)
    const code=field38(fields,'Kode POP',r.Code||'pop1'),ip=field38(fields,'IP NAS',r.IP||'172.16.50.1'),mode=field38(fields,'Protokol',r.Native===false?'rest':'native',[['native','RouterOS 6 / 7 · API-SSL'],['rest','RouterOS 7 · REST HTTPS']]),port=field38(fields,'Port',r.Port||8729,'number'),user=field38(fields,'Username API',r.User),pass=field38(fields,r.Code?'Password baru (kosong jika tetap)':'Password API','','password'),gateway=field38(fields,'Gateway PPP',r.Gateway||'10.70.0.1'),pool=field38(fields,'Nama pool',r.Pool||'LP-pop1'),range=field38(fields,'Rentang IPv4',r.Range||'10.70.0.2-10.70.0.254'),rad=field38(fields,'Server RADIUS',r.Radius||'',[['','Lokal saja'],...d.Radius]),ca=field38(fields,'CA PEM (kosong jika tetap / CA publik)','','textarea',16384),backup=field38(fields,'Backup otomatis pukul 02 WIB',r.Backup,'checkbox')
    code.readOnly=!!r.Code;pass.autocomplete='new-password';mode.onchange=()=>port.value=mode.value==='native'?8729:443
    const make=Action=>({Action,Router:{Code:code.value.trim(),IP:ip.value.trim(),User:user.value.trim(),Password:pass.value,Gateway:gateway.value.trim(),Pool:pool.value.trim(),Range:range.value.trim(),CA:ca.value.trim(),Native:mode.value==='native',Port:Number(port.value),Radius:rad.value,Backup:backup.checked}})
    action(tools,'Tes koneksi',async()=>{let name=await run(make('test'),false);if(name)info('Terhubung ke '+name)})
    action(tools,'Tes & simpan',()=>run(make('save')),'primary')
    action(tools,'Kembali',()=>hub38(section))
   }
   action(body,'＋ Tambah POP',()=>edit(),'primary')
   for(let r of d.Routers){
    let t=ledgerLine(body,r.Code+' · '+r.IP,[r.Native?'API-SSL':'REST HTTPS',r.Pool,r.Range,r.Backup?'Backup aktif':'',r.User?'':'Dikelola environment'].filter(Boolean).join(' · '))
    if(r.User){action(t,'Edit',()=>edit(r));action(t,'Hapus',()=>{if(confirm('Hapus koneksi '+r.Code+' dari panel?'))run({Action:'remove',Router:{Code:r.Code}})})}
    action(t,'Backup sekarang',()=>{if(confirm('Buat backup terenkripsi di router?'))run({Action:'backup',ID:r.Code},false)})
   }
   return
  }
  if(section==='Topologi'){
   const edges=await network38({Action:'neighbors'})||[]
   if(version!==hubVersion)return
   info('Tetangga yang dilaporkan MikroTik · cache 2 menit. Jalur fisik perlu diverifikasi.')
   if(!edges.length)body.append(uiNode('p','Tambahkan POP di Router & POP untuk membaca tetangga.'))
   for(const id of new Set(edges.map(x=>x.from))){
    let card=uiNode('article'),group=edges.filter(x=>x.from===id)
    card.append(uiNode('h2',id))
    let links=group.filter(x=>!x.state)
    if(links.length){
     let svg=document.createElementNS('http://www.w3.org/2000/svg','svg'),h=links.length*58+24
     svg.setAttribute('viewBox','0 0 600 '+h);svg.style.width='100%';svg.style.maxWidth='780px'
     const plot=(kind,attrs,label='')=>{const e=document.createElementNS(svg.namespaceURI,kind);for(let k in attrs)e.setAttribute(k,attrs[k]);e.textContent=label;svg.append(e)}
     links.forEach((v,i)=>{let y=i*58+42;plot('path',{d:'M140 '+h/2+' C240 '+h/2+' 240 '+y+' 330 '+y,fill:'none',stroke:'#9494e7','stroke-width':2});plot('rect',{x:330,y:y-21,width:255,height:42,rx:10,fill:'var(--tint)'});plot('text',{x:345,y:y+5,fill:'currentColor'},String(v.to||v.ip||v.mac).slice(0,27))})
     plot('rect',{x:5,y:h/2-21,width:140,height:42,rx:10,fill:'#5045c9'});plot('text',{x:75,y:h/2+5,fill:'white','text-anchor':'middle'},id.slice(0,15));card.append(svg)
    }
    for(const v of group)ledgerLine(card,v.state||('↳ '+(v.to||v.ip||v.mac)),[v.port,v.mac].filter(Boolean).join(' · '),v.ip)
    body.append(card)
   }
   return
  }
  const data=await api('finance',{Finance:{Action:'list'}})
  if(version!==hubVersion)return
  info()
  const accounts=data.Accounts.filter(a=>a.Status==='Terdaftar')
  if(section==='Peta fiber'){closeHubView=map38(body,data,run,info);return}
  if(section==='Alarm'){
   info('Perubahan sejak pemantauan aktif. Dying gasp dan LOS memerlukan OID penyebab yang sesuai firmware.')
   const alarms=(data.Alarms||[]).slice().reverse()
   ledgerCards(body,['LOS','Dying gasp','SNMP gagal'].map(s=>[s,String(alarms.filter(x=>x.State===s).length),'Kejadian tersimpan']))
   for(const e of alarms.slice(0,150))ledgerLine(body,e.Device+' · '+e.Serial,e.At,e.State)
  }
  if(section==='ONU & WiFi'){
   if(!accounts.length){info('Daftarkan pelanggan terlebih dahulu.');return}
   const select=field38(body,'Pelanggan',accounts[0].ID,accounts.map(a=>[a.ID,a.Name+' · '+a.Username])),area=uiNode('article');body.append(area)
   select.onchange=()=>{
    let a=accounts.find(a=>a.ID===select.value),v=data.Bindings?.[a.ID]
    area.replaceChildren();let f=uiNode('div','','deskGrid'),t=uiNode('div','','group');area.append(f,t)
    let device=field38(f,'Device ID GenieACS',v?.Device),model=field38(f,'Model data',v?.Model||'TR098',['TR098','TR181']),olt=field38(f,'Kode OLT',v?.OLT||a.OLT),pon=field38(f,'PON',v?.PON||Number(a.PON)||1,'number'),sn=field38(f,'Serial ONU',v?.Serial||a.Serial),profile=field38(f,'Profil ONU',v?.Profile),vlan=field38(f,'VLAN',v?.VLAN||0,'number'),auto=field38(f,'Izinkan registrasi otomatis serial ini',v?.Auto,'checkbox')
    info(v?'Status registrasi · '+v.State:'Cocokkan ID CPE, serial, OLT dan PON. Perubahan memerlukan adapter atau GenieACS.')
    action(t,'Simpan binding',()=>{if(!confirm('Pastikan serial dan ID perangkat milik '+a.Name+'. Simpan'+(auto.checked?' dan izinkan registrasi otomatis':'')+'?'))return
     run({Action:'bind',ID:a.ID,Binding:{Device:device.value.trim(),Model:model.value,OLT:olt.value.trim(),PON:Number(pon.value),Serial:sn.value.trim(),Profile:profile.value.trim(),VLAN:Number(vlan.value),Auto:auto.checked}})},'primary')
    if(!v)return
    const q={ID:a.ID,Binding:v}
    if(v.Serial)action(t,'Terapkan konfigurasi ONU',()=>{if(confirm('Terapkan profil '+v.Profile+' dan VLAN '+v.VLAN+' ke '+v.Serial+'?'))run({...q,Action:'configure'},false)})
    if(v.Device){
     area.append(uiNode('p','Target tersimpan · '+v.Device+' · '+v.Model+' · radio pertama'))
     const w=uiNode('div','','deskGrid'),buttons=uiNode('div','','group');area.append(w,buttons)
     const ssid=field38(w,'SSID baru','','text',32),pw=field38(w,'Password WiFi baru','','password',63)
     action(buttons,'Ganti WiFi',async()=>{if(confirm('Perangkat WiFi pelanggan '+a.Name+' akan terputus. Lanjutkan?')){await run({...q,Action:'wifi',SSID:ssid.value,Pass:pw.value},false);pw.value=''}})
     action(buttons,'Reboot via ACS',()=>{if(confirm('Reboot perangkat '+v.Device+' sekarang?'))run({...q,Action:'reboot'},false)})
    }
   };select.onchange()
  }
  if(section==='Broadcast'){
   info('Hanya pelanggan yang telah menyetujui pesan. Tidak ada penerima terpilih otomatis.')
   let file=field38(body,'Gambar PNG/JPEG · maksimal 240 KB, 1600 piksel','','file'),text=field38(body,'Pesan','','textarea',900)
   file.accept='image/png,image/jpeg'
   const recipients=accounts.filter(a=>a.Consent).map(a=>[a.ID,field38(body,a.Name+' · '+a.Phone,false,'checkbox')])
   action(body,'Antrekan broadcast',()=>{
    const ids=recipients.filter(x=>x[1].checked).map(x=>x[0]),img=file.files[0]
    if(!ids.length||!img||img.size>240000||!text.value.trim())return info('Periksa penerima, gambar dan pesan.',true)
    if(!confirm('Kirim gambar dan pesan ini ke '+ids.length+' pelanggan?'))return
    const reader=new FileReader()
    reader.onload=()=>run({Action:'broadcast',Recipients:ids,Text:text.value,Image:reader.result.split(',')[1]})
    reader.readAsDataURL(img)
   },'primary')
   for(const n of (data.Outbox||[]).slice(-100).reverse())ledgerLine(body,accounts.find(a=>a.ID===n.Customer)?.Name||'Pelanggan',n.At,n.State)
  }
 }catch(e){info(e.message,true)}
}
for(const b of document.querySelectorAll('[data-hub]'))b.onclick=()=>hub38(b.dataset.hub)
function map38(body,data,run,info){
 const items=(data.Assets||[]).filter(a=>!['IP','Subnet','VLAN'].includes(a.Kind)).map(v=>{
  const [Lat,Lon]=v.Location.split(',').map(Number)
  return {...v,xy:Number.isFinite(Lat)&&Number.isFinite(Lon)&&Math.abs(Lat)<=85&&Math.abs(Lon)<=180?{Lat,Lon}:null}
 }).concat(data.Accounts.map(a=>({ID:a.ID,Name:a.Name,Kind:'Pelanggan',xy:data.Coordinates?.[a.ID]})))
 const bar=uiNode('div','','group'),map=uiNode('div','','map38'),summary=uiNode('small'),tools=uiNode('div','','group')
 body.append(bar,map,summary,tools)
 const mode=field38(bar,'Mode','pan',[['pan','Geser peta'],['mark','Tandai lokasi'],['line','Gambar kabel']])
 const target=field38(bar,'Perangkat / pelanggan',null,items.map(v=>[v.ID,v.Kind+' · '+v.Name]))
 const name=field38(bar,'Nama kabel','','text',70)
 const layer=field38(bar,'Peta OpenStreetMap',false,'checkbox')
 const fibers=data.Fibers||[]
 let center=items.find(v=>v.xy)?.xy||fibers[0]?.Path[0]||{Lat:-7.53,Lon:110.75},zoom=14,points=[],drag,dirty=false
 const size=()=>2**zoom*256,project=p=>[size()*(p.Lon+180)/360,size()*(1-Math.asinh(Math.tan(p.Lat*Math.PI/180))/Math.PI)/2]
 const inverse=([x,y])=>({Lat:Math.max(-85,Math.min(85,Math.atan(Math.sinh(Math.PI*(1-2*y/size())))*180/Math.PI)),Lon:Math.max(-180,Math.min(180,x/size()*360-180))})
 const length=ps=>Math.round(ps.slice(1).reduce((s,p,i)=>s+111195*Math.hypot(p.Lat-ps[i].Lat,(p.Lon-ps[i].Lon)*Math.cos(p.Lat*Math.PI/180)),0))
 function render(){
  let [x,y]=project(center),w=map.clientWidth,h=map.clientHeight
  x-=w/2;y-=h/2
  const view=p=>{const [a,b]=project(p);return [a-x,b-y]}
  const frag=document.createDocumentFragment()
  if(layer.checked){
   for(let i=Math.floor(x/256);i<=Math.floor((x+w)/256);i++)for(let j=Math.floor(y/256);j<=Math.floor((y+h)/256);j++){
    if(i<0||j<0||i>=2**zoom||j>=2**zoom)continue
    const tile=new Image();tile.alt='';tile.referrerPolicy='origin';tile.src='https://tile.openstreetmap.org/'+zoom+'/'+i+'/'+j+'.png';tile.style.left=(256*i-x)+'px';tile.style.top=(256*j-y)+'px';frag.append(tile)
   }
  }
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
  function path(ps,stroke){
   const line=document.createElementNS(svg.namespaceURI,'polyline');line.setAttribute('points',ps.map(p=>view(p).join(',')).join(' '));line.setAttribute('fill','none');line.setAttribute('stroke',stroke);line.setAttribute('stroke-width','4');line.setAttribute('stroke-linejoin','round');svg.append(line)
  }
  for(let i=0;i<w;i+=48){let line=document.createElementNS(svg.namespaceURI,'line');line.setAttribute('x1',i);line.setAttribute('x2',i);line.setAttribute('y2',h);line.setAttribute('stroke','#64748b22');if(!layer.checked)svg.append(line)}
  for(const f of fibers)path(f.Path,'#5141dd')
  path(points,'#ed751c')
  for(const p of points){const [a,b]=view(p),dot=document.createElementNS(svg.namespaceURI,'circle');dot.setAttribute('cx',a);dot.setAttribute('cy',b);dot.setAttribute('r',6);dot.setAttribute('fill','#ed751c');svg.append(dot)}
  frag.append(svg)
  for(let v of items.filter(v=>v.xy)){
   let [a,b]=view(v.xy),mark=uiNode('button',v.Name,v.Kind==='Pelanggan'?'client38':'')
   mark.style.left=a+'px';mark.style.top=b+'px';mark.title=v.Kind+' · '+v.Name
   mark.onclick=()=>{target.value=v.ID;info(mark.title+' · '+v.xy.Lat+', '+v.xy.Lon)}
   frag.append(mark)
  }
  if(layer.checked){let link=uiNode('a','© OpenStreetMap contributors');link.href='https://www.openstreetmap.org/copyright';link.target='_blank';link.rel='noopener noreferrer';frag.append(link)}
  map.replaceChildren(frag)
  summary.textContent='Zoom '+zoom+' · '+center.Lat.toFixed(5)+', '+center.Lon.toFixed(5)+' · '+points.length+' titik · ± '+length(points)+' m'
 }
 mode.onchange=()=>{target.parentElement.hidden=mode.value!=='mark';name.parentElement.hidden=mode.value!=='line';points=[];render()}
 mode.onchange();layer.onchange=render
 action(tools,'−',()=>{zoom=Math.max(4,zoom-1);render()})
 action(tools,'＋',()=>{zoom=Math.min(19,zoom+1);render()})
 action(tools,'Ke koordinat',()=>{const raw=prompt('Lintang, bujur',center.Lat+', '+center.Lon);if(!raw)return;const [Lat,Lon]=raw.split(',').map(Number);if(Math.abs(Lat)<=85&&Math.abs(Lon)<=180){center={Lat,Lon};render()}})
 action(tools,'Urungkan titik',()=>{points.pop();render()})
 action(tools,'Simpan',()=>{
  if(mode.value==='mark'&&target.value&&points.length===1){if(confirm('Simpan lokasi '+target.selectedOptions[0].text+'?'))run({Action:'point',ID:target.value,Fiber:{Path:points}})}
  else if(mode.value==='line'&&points.length>=2&&name.value.trim())run({Action:'fiber',Fiber:{Name:name.value.trim(),Path:points}})
  else info('Pilih tujuan dan ketuk peta, atau beri nama kabel dan pilih minimal dua titik.',true)
 },'primary')
 map.onpointerdown=e=>{if(e.target.closest('button,a'))return;map.setPointerCapture(e.pointerId);drag=[e.clientX,e.clientY]}
 map.onpointerup=e=>{
  if(!drag)return
  let [a,b]=project(center),dx=e.clientX-drag[0],dy=e.clientY-drag[1];drag=null
  if(Math.hypot(dx,dy)>6)center=inverse([a-dx,b-dy])
  else if(mode.value!=='pan'){
   let r=map.getBoundingClientRect(),p=inverse([a+e.clientX-r.left-r.width/2,b+e.clientY-r.top-r.height/2])
   if(mode.value==='line')points.push(p);else points=[p]
  }
  render()
 }
 map.onpointercancel=()=>drag=null
 for(let v of fibers){
  let t=ledgerLine(body,v.Name,v.Path.length+' titik','± '+length(v.Path)+' m')
  action(t,'Lihat',()=>{center=v.Path[0];render()})
  action(t,'Hapus',()=>{if(confirm('Hapus jalur ini dari peta?'))run({Action:'deleteFiber',ID:v.ID})})
 }
 info('Aktifkan peta dasar untuk memuat ubin lokasi dari OpenStreetMap. Geser untuk berpindah dan ketuk untuk menambahkan titik.')
 let ro=new ResizeObserver(render);ro.observe(map);return ()=>ro.disconnect()
}
// Fallback picker on browsers without customizable selects. Leave keyboard and touch native.
if(!CSS.supports('appearance','base-select'))document.addEventListener('mousedown',e=>{
 const s=e.target
 if(s.tagName!=='SELECT'||s.multiple||s.disabled||s.size>1||!s.options.length||s.options.length>80||e.button!==0||matchMedia('(pointer:coarse)').matches)return
 e.preventDefault()
 const panel=uiNode('dialog','','drop38')
 panel.setAttribute('aria-label',s.getAttribute('aria-label')||'Pilih opsi')
 for(const o of s.options){
  let b=uiNode('button',o.textContent,o.selected?'active':'');b.disabled=o.disabled
  b.onclick=()=>{s.selectedIndex=o.index;panel.close();s.dispatchEvent(new Event('input',{bubbles:true}));s.dispatchEvent(new Event('change',{bubbles:true}))}
  panel.append(b)
 }
 document.body.append(panel)
 panel.onclose=()=>{panel.remove();s.focus()}
 panel.onclick=ev=>{if(ev.target===panel)panel.close()}
 panel.showModal();const rect=s.getBoundingClientRect();panel.style.margin="0";panel.style.left=Math.max(5,Math.min(rect.left,innerWidth-panel.offsetWidth-5))+"px";panel.style.top=Math.max(5,Math.min(rect.bottom+5,innerHeight-panel.offsetHeight-5))+"px";panel.querySelector('.active')?.focus()
})

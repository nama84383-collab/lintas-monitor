const rupiah=n=>'Rp'+Number(n||0).toLocaleString('id-ID')
const uiNode=(tag,value='',cls='')=>{let n=document.createElement(tag);n.textContent=value;n.className=cls;return n}
const tally=(items,key='Amount')=>items.reduce((s,v)=>s+Number(v[key]||0),0)
const dayText=v=>v?String(v).slice(0,10).split('-').reverse().join('/'):'—'
function ledgerLine(box,title,sub='',right=''){
 const line=uiNode('div','','row deskRow'),left=uiNode('div'),tools=uiNode('div','','group')
 left.append(uiNode('b',title),uiNode('small',sub))
 if(right)tools.append(uiNode('b',right))
 line.append(left,tools);box.append(line);return tools
}
function ledgerCards(box,items){
 const cards=uiNode('div','','moneyGrid')
 for(const [name,value,detail] of items){
  let card=uiNode('article');card.append(uiNode('small',name),uiNode('h2',value),uiNode('small',detail));cards.append(card)
 }
 box.append(cards)
}
async function showCustomerPortal(){
 const page=$('myPortal'),token=location.hash.slice(5)||localStorage.getItem("lp-portal")||""
 $('gate').hidden=true;$('app').hidden=true;page.hidden=false
 page.replaceChildren(uiNode('small','LINTAS PERSADA　 /　 PORTAL PELANGGAN'))
 try{
  if('serviceWorker' in navigator)navigator.serviceWorker.register('/customer-sw.js',{scope:'/pelanggan'}).catch(()=>{})
  if(!token){
   const inp=uiNode('input');inp.type='password';inp.placeholder='Tempel tautan pelanggan';page.append(inp)
   action(page,'Buka tagihan',()=>{const value=inp.value.split('#pay/').pop().trim();if(/^[a-f0-9]{48}$/.test(value)){location.hash='pay/'+value;showCustomerPortal()}})
   return
  }
  const d=await api('customer-view',{Finance:{Token:token}})
  const due=d.Bills.filter(x=>!x.Paid)
  page.append(uiNode('h1',d.Name),uiNode('p',d.Held?'Akses dibatasi. Hubungi admin setelah pembayaran.':'Riwayat tagihan layanan internet'))
  ledgerCards(page,[['Belum dibayar',rupiah(tally(due)),due.length+' tagihan'],['Lunas',String(d.Bills.length-due.length),'Pembayaran tercatat']])
  if(d.QR&&due.length&&!d.Payment){let img=new Image();img.alt='QRIS pembayaran';img.src=d.QR;page.append(img,uiNode('p','Periksa nama penerima dan nominal di aplikasi pembayaran. Pembayaran diverifikasi admin.'))}
  for(const v of d.Bills.sort((a,b)=>b.Due.localeCompare(a.Due))){
   let tools=ledgerLine(page,v.Plan+' · '+v.ID,'Jatuh tempo '+dayText(v.Due)+' · '+(v.Paid?'Lunas '+dayText(v.Paid):'Belum dibayar'),rupiah(v.Amount))
   if(d.Payment&&!v.Paid)action(tools,'Bayar QRIS',async()=>{
    try{const src=await api('pay-qr',{Finance:{ID:v.ID,Token:token}});let img=new Image();img.src=src;img.alt='QRIS '+v.ID;tools.replaceChildren(img,uiNode('small','Periksa nominal dan nama merchant. Setelah membayar, muat ulang dalam 1–2 menit.'))}catch(e){tools.append(uiNode('small',e.message,'error'))}
   },'primary')
  }
  action(page,'Muat ulang',showCustomerPortal)
  if(localStorage.getItem('lp-portal')!==token)action(page,'Ingat pada perangkat pribadi',()=>{if(confirm('Pemilik perangkat bisa melihat tagihan sampai tautan kedaluwarsa. Simpan?')){localStorage.setItem('lp-portal',token);showCustomerPortal()}})
  action(page,'Lupakan perangkat',()=>{localStorage.removeItem('lp-portal');location.replace('/pelanggan')})
  page.append(uiNode('small','Untuk memasang aplikasi, pilih Tambahkan ke Layar Utama dari menu browser.'))
  action(page,'Cetak riwayat',()=>window.print())
 }catch(e){page.append(uiNode('p',e.message,'error'))}
}
function openFinance(tab='Tagihan',customer='',role=''){
 const dialog=$('ledger'),body=$('ledgerBody'),msg=$('ledgerMsg'),tabs=$('ledgerTabs')
 let data,busy=false,period='',filter='',needle='',method='',status='',sub=''
 const titles=role?['Tiket']:['Tagihan','Langganan','Impor','Pembayaran','Laporan','Komisi','Tiket','Inventaris','Aktivitas','Staf','WhatsApp']
 const tell=(s='',bad=false)=>{msg.textContent=s;msg.className=bad?'error':'green'}
 const get=id=>data.Accounts.find(a=>a.ID===id)
 const bills=()=>data.Bills||[]
 const pending=v=>v.Paid?'Lunas':v.Due<data.Today?'Terlambat':'Belum lunas'
 const opts=(pairs,value='')=>{let el=uiNode('select');for(const p of pairs){let [k,t]=Array.isArray(p)?p:[p,p];el.add(new Option(t,k))}if(value!==undefined&&Array.from(el.options).some(x=>x.value===value))el.value=value;return el}
 function input(type,value='',max=100){let el=uiNode('input');el.type=type;el.value=value;el.maxLength=max;return el}
 function field(box,name,el){const l=uiNode('label',name);l.append(el);box.append(l);return el}
 function page(title){
  $('ledgerTitle').textContent=title;body.replaceChildren();tabs.replaceChildren();tell()
  for(const t of titles)action(tabs,t,()=>{if(busy)return;tab=t;customer='';needle='';filter='';status='';period='';sub='';send()},tab===t?'primary':'')
  dialog.scrollTop=0
 }
 async function send(q={Action:'list'},done=paint,path=role?'tickets':tab==='Staf'?'staff':'finance'){
  if(busy)return
  busy=true;tell('Memproses…')
  try{
   const d=await api(path,{Finance:q})
   if(!dialog.open)return
   data=d;tell();done(d.Result)
  }catch(e){tell(e.message,true);dialog.scrollTop=0}
  finally{busy=false}
 }
 function form(title,go){
  const f=uiNode('form','','deskGrid'),btn=uiNode('button',title,'primary')
  const area=uiNode('article');area.append(f,btn);body.append(area)
  btn.onclick=()=>f.requestSubmit();f.onsubmit=e=>{e.preventDefault();go()};return f
 }
 function receipt(v){
  page(v.Paid?'Kuitansi':'Invoice')
  const paper=uiNode('article','','receipt'),a=get(v.Customer)
  paper.append(uiNode('small','LINTAS PERSADA　 /　 '+(v.Paid?'KUITANSI PEMBAYARAN':'TAGIHAN INTERNET')),uiNode('h2',v.Name),uiNode('p',v.ID))
  for(const [k,val] of [['Paket',v.Plan],['Periode',v.Period],['Jatuh tempo',dayText(v.Due)],['Status',pending(v)],['Tanggal bayar',v.Paid?dayText(v.Paid):''],['Metode',v.Method],['Referensi',v.Reference],['Total',rupiah(v.Amount)]])if(val)ledgerLine(paper,k,'',val)
  body.append(paper)
  const buttons=uiNode('div','','group noprint');body.append(buttons)
  action(buttons,'Kembali',paint);action(buttons,'Cetak / PDF',()=>window.print())
  if(a?.Consent)action(buttons,'Buka WhatsApp',()=>window.open('https://wa.me/'+a.Phone+'?text='+encodeURIComponent('Halo '+v.Name+', '+(v.Paid?'pembayaran sudah kami terima.':'berikut tagihan Anda.')+' '+v.ID+' · '+v.Plan+' · '+v.Period+' · '+rupiah(v.Amount)+(v.Paid?' · Lunas '+dayText(v.Paid):' · Jatuh tempo '+dayText(v.Due))+'. Terima kasih, Lintas Persada.'),'_blank','noopener,noreferrer'))
  if(v.PayStatus==='pending')body.append(uiNode('p','QRIS Midtrans sedang diverifikasi. Periksa status sebelum menerima metode lain.'))
  if(!v.Paid&&v.PayStatus!=='pending'){
   let f=form('Konfirmasi lunas',()=>{
    if(Number(amount.value)!==v.Amount)return tell('Nominal harus sesuai tagihan.',true)
    if(confirm('Dana '+rupiah(v.Amount)+' sudah diterima untuk '+v.Name+' melalui '+kind.value+'?'))send({Action:'pay',ID:v.ID,Amount:v.Amount,Method:kind.value,Reference:ref.value},()=>receipt(bills().find(x=>x.ID===v.ID)))
   })
   f.parentElement.classList.add('noprint')
   let kind=field(f,'Metode',opts(['Tunai','Transfer','QRIS'])),amount=field(f,'Nominal diterima (Rp)',input('number',v.Amount)),ref=field(f,'Referensi transaksi',input('text','',80))
   amount.required=true;kind.onchange=()=>ref.required=kind.value!=='Tunai'
  }
 }
 function subscription(id){
  const a=get(id);page(a.Name)
  const tools=ledgerLine(body,a.Username,[a.POP,a.Offer.Name,rupiah(a.Offer.Price),a.AutoCut?'Isolir otomatis':'Manual'].filter(Boolean).join(' · '))
  action(tools,'Semua tagihan',()=>{tab='Tagihan';customer=id;period='';filter='';needle='';paint()})
  if(a.AutoCut)action(tools,'Hentikan isolir otomatis',()=>{if(confirm('Pulihkan akses bila perlu dan hentikan isolir otomatis? Tagihan tetap tersimpan.'))send({Action:'recover',ID:id,Revision:a.Revision},()=>subscription(id))})
  const alternatives=data.Offers.filter(p=>!p.Disabled&&p.POP===a.Offer.POP&&p.Mode===a.Offer.Mode&&p.Router===a.Offer.Router&&p.ID!==a.Offer.ID)
  if(!a.External&&a.Offer.POP&&!a.Held&&!a.Isolated&&!a.AutoCut&&alternatives.length){
   let planBox=form('Ganti paket saat offline',()=>{if(confirm('Ganti profil saat akun offline? Harga baru berlaku untuk invoice berikutnya. Tagihan yang sudah terbit tetap.'))send({Action:'plan',ID:id,Revision:a.Revision,Reference:newPlan.value},()=>subscription(id))})
   const newPlan=field(planBox,'Paket baru',opts(alternatives.map(v=>[v.ID,v.Name+' · '+rupiah(v.Price)])))
  }
  if(a.LastError)body.append(uiNode('p',a.Pending+' tertunda · '+a.LastError,'error'))
  if(a.Invoice){
   let f=form('Simpan jadwal',()=>{
    if(!confirm('Saat bulanan diaktifkan, tagihan periode berjalan akan dibuat bila belum ada.'+(auto.checked?' Semua tunggakan yang melewati tenggang dapat memutus sesi PPPoE.':'')+' Lanjutkan?'))return
    send({Action:'schedule',ID:id,Revision:a.Revision,Monthly:monthly.checked,AutoCut:auto.checked,Grace:Number(grace.value)},()=>{subscription(id);tell('Jadwal tersimpan.')})
   })
   let monthly=field(f,'Tagihan bulanan',input('checkbox')),auto=field(f,'Isolir otomatis',input('checkbox')),grace=field(f,'Tenggang (hari)',input('number',a.Grace||0))
   monthly.checked=a.Monthly;auto.checked=a.AutoCut;auto.disabled=a.External||!a.Offer.POP;grace.min=0;grace.max=90;grace.required=true
   body.append(uiNode('p','Terbit setiap tanggal 1 WIB. Jatuh tempo mengikuti tanggal awal '+dayText(a.Due)+'. Isolir otomatis memerlukan paket POP.'))
  }else body.append(uiNode('p','Buat invoice awal di Pelanggan → Detail untuk mengatur tagihan bulanan.'))
  const portal=ledgerLine(body,'Portal pelanggan',a.AccessUntil?'Tautan terakhir berlaku sampai '+dayText(a.AccessUntil):'Tautan pribadi berlaku 30 hari')
  action(portal,'Buat tautan',()=>{if(confirm('Tautan lama akan dicabut. Buat tautan privat baru?'))send({Action:'portal',ID:id},token=>{
   subscription(id);let v=input('text',location.origin+'/pelanggan#pay/'+token);v.readOnly=true;body.prepend(v);v.select();tell('Salin sekarang. Hanya bagikan kepada pemilik tagihan.')
  })})
  if(a.AccessUntil)action(portal,'Cabut',()=>send({Action:'revoke',ID:id},()=>subscription(id)))
  const qr=ledgerLine(body,'QRIS statis','PNG atau JPEG · maksimal 250 KB · 1600 piksel')
  let upload=input('file');upload.accept='image/png,image/jpeg';qr.append(upload)
  upload.onchange=()=>{let file=upload.files[0];if(!file)return;if(file.size>250000)return tell('Maksimal 250 KB',true)
   let reader=new FileReader();reader.onload=()=>{if(confirm('Gunakan QRIS ini untuk '+a.Name+'?'))send({Action:'uploadQR',ID:id,Image:reader.result.split(',')[1]},()=>subscription(id),'qris')};reader.readAsDataURL(file)}
  if(a.QR){
   action(qr,'Lihat QRIS',()=>send({Action:'preview',ID:id},src=>{subscription(id);let img=new Image();img.src=src;img.alt='QRIS '+a.Name;body.append(img)},'qris'))
   action(qr,'Arsipkan',()=>{if(confirm('Sembunyikan QRIS dari portal?'))send({Action:'removeQR',ID:id},()=>subscription(id),'qris')})
  }
 }
 function exportList(rows){
  const cells=v=>{let s=String(v??'');return '"'+(/^[\s=+@-]/.test(s)?"'":'')+s.replaceAll('"','""')+'"'}
  const values=[['Invoice','Pelanggan','Periode','Jatuh tempo','Nominal','Dibayar','Metode','Referensi','Sales','Komisi','Dicairkan'],...rows.map(v=>[v.ID,v.Name,v.Period,v.Due,v.Amount,v.Paid,v.Method,v.Reference,v.Sales,v.Commission,v.Settled])]
  let a=uiNode('a');a.href=URL.createObjectURL(new Blob(['\ufeff'+values.map(x=>x.map(cells).join(';')).join('\r\n')],{type:'text/csv;charset=utf-8'}));a.download='Lintas-'+tab+'-'+(period||'semua')+'.csv';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),2000)
 }
 function paint(){
  page(tab)
  if(tab==='Impor'){
   const box=uiNode('div');body.append(uiNode('p','Impor hanya untuk billing. Akun, password, profil dan koneksi yang sedang aktif di router tetap dipertahankan. Isolir lewat panel dinonaktifkan untuk akun ini.'),box)
   api('existing',{Order:{Action:'sources'}}).then(s=>{
    const source=field(box,'Sumber akun',opts(Object.entries(s).map(([k,v])=>[k,v+' · '+k])))
    if(!source.value){tell('Hubungkan RADIUS atau POP terlebih dahulu.',true);return}
    const list=uiNode('div')
    action(box,'Periksa akun',async()=>{
     const src=source.value
     try{
      const rows=await api('existing',{Order:{Action:'preview',Offer:{Router:src}}})
      list.replaceChildren(uiNode('p',rows.length+' akun belum terdaftar.'))
      for(const v of rows){
       const tools=ledgerLine(list,v.User,v.Profile)
       action(tools,'Pilih',()=>{
        page('Impor '+v.User)
        const plans=data.Offers.filter(o=>o.Router===src&&!o.Disabled&&o.Mode===(s[src]==='FreeRADIUS'?'radius':'lokal'))
        if(!plans.length)return tell('Buat paket untuk server ini dahulu.',true)
        const f=form('Impor dan buat invoice awal',async()=>{
         if(!confirm('Tambahkan '+v.User+' ke billing dengan invoice awal?'))return
         try{await api('existing',{Order:{Action:'import',Offer:{Router:src},Customer:{Username:v.User,Name:name.value,Phone:ph.value,Address:address.value,PlanID:plan.value,Due:due.value}}});tab='Tagihan';send()}catch(e){tell(e.message,true)}
        })
        const name=field(f,'Nama',input('text',v.User)),ph=field(f,'Nomor HP',input('tel')),address=field(f,'Alamat',input('text')),due=field(f,'Jatuh tempo',input('date',data.Today)),plan=field(f,'Paket penagihan',opts(plans.map(o=>[o.ID,o.Name+' · '+rupiah(o.Price)])))
        for(const item of f.elements)item.required=true
       })
      }
     }catch(e){tell(e.message,true)}
    })
    box.append(list)
   }).catch(e=>tell(e.message,true))
   return
  }
  if(tab==='WhatsApp'){
   const tools=ledgerLine(body,'WhatsApp Gateway','GOWA lokal · Pengiriman H-7, H-3, H-1, lunas dan isolir otomatis pukul 08.00–19.59 WIB')
   const result=uiNode('div');body.append(result)
   async function gateway(actionName){
    try{result.textContent='Memproses…';let response=await api('gateway',{Finance:{Action:actionName}})
     if(response.startsWith('data:image/png;base64,')){let img=new Image();img.src=response;img.alt='Pindai dari perangkat tertaut WhatsApp';result.replaceChildren(img)}else result.textContent=response
    }catch(e){result.textContent=e.message}
   }
   action(tools,'Status',()=>gateway('status'))
   action(tools,'Daftarkan perangkat',()=>{if(confirm('Buat slot perangkat baru di GOWA?'))gateway('register')})
   action(tools,'Scan QR',()=>gateway('qr'),'primary')
   body.append(uiNode('h2','Penerima yang menyetujui pesan'))
   for(const a of data.Accounts.filter(x=>x.Status==='Terdaftar'&&x.Consent)){
    const t=ledgerLine(body,a.Name,a.Phone,a.Notify?'Aktif':'Nonaktif')
    action(t,a.Notify?'Hentikan':'Aktifkan',()=>{if(confirm('Ubah izin pengiriman otomatis untuk '+a.Name+'?'))send({Action:'notify',ID:a.ID,Monthly:!a.Notify})})
   }
   body.append(uiNode('h2','Riwayat pengiriman'))
   for(const n of [...(data.Notices||[])].reverse().slice(0,100))ledgerLine(body,get(n.Customer)?.Name,n.ID+' · '+n.At,n.Status)
   return
  }
  if(tab==='Staf'){
   const f=form('Tambah staf',()=>send({Action:'create',ID:name.value,Method:roleInput.value,Token:pw.value}))
   const name=field(f,'Username',input('text','',63)),roleInput=field(f,'Peran',opts(['sales','noc','teknisi'])),pw=field(f,'Password staf',input('password','',72))
   name.required=pw.required=true;pw.minLength=12;pw.autocomplete='new-password'
   body.append(uiNode('p','Gunakan username teknisi saat menugaskan tiket. Staf tidak bisa mengakses keuangan.'))
   for(const u of Object.values(data)){let tools=ledgerLine(body,u.Name,u.Role);action(tools,'Cabut akses',()=>{if(confirm('Cabut akses '+u.Name+'?'))send({Action:'remove',ID:u.Name})})}
   return
  }
  if(tab==='Aktivitas'){for(const e of [...(data.Events||[])].reverse())ledgerLine(body,e.Action,e.At,e.Target);return}
  if(tab==='Tiket'||tab==='Inventaris')return operations()
  const bar=uiNode('div','','group noprint'),list=uiNode('div'),stats=uiNode('div')
  body.append(stats,bar,list)
  let search=input('search',needle);search.placeholder='Cari pelanggan, invoice, sales…';search.oninput=()=>{needle=search.value;drawList()};bar.append(search)
  if(tab!=='Langganan'){
   const byCash=tab==='Pembayaran'||tab==='Komisi'
   const months=[...new Set([data.Today.slice(0,7),...bills().map(x=>byCash?x.Paid?.slice(0,7):x.Period).filter(Boolean)])].sort().reverse()
   const cycle=opts([['','Semua periode'],...months],period)
   cycle.onchange=()=>{period=cycle.value;drawList()};bar.append(cycle)
   if(tab==='Tagihan'){
    let state=opts([['','Semua status'],'Belum lunas','Terlambat','Lunas'],filter);state.onchange=()=>{filter=state.value;drawList()};bar.append(state)
    const now=data.Today.slice(0,7),d=new Date(now+'-01T00:00:00Z');d.setUTCMonth(d.getUTCMonth()+1)
    const next=d.toISOString().slice(0,7)
    action(bar,'Terbitkan '+next,()=>{if(confirm('Terbitkan tagihan bulan depan untuk seluruh pelanggan dengan jadwal bulanan aktif?'))send({Action:'generate',Period:next},r=>{period=next;paint();tell(r)})})
   }
   action(bar,'Ekspor CSV',()=>exportList(filtered()))
   action(bar,'Cetak',()=>window.print())
  }
  if(customer)action(bar,'Semua pelanggan',()=>{customer='';paint()})
  function match(...texts){return texts.join(' ').toLowerCase().includes(needle.trim().toLowerCase())}
  function filtered(){return bills().filter(v=>{
   const cash=tab==='Pembayaran'||tab==='Komisi'
   return (!cash||v.Paid)&&(!period||(cash?v.Paid.slice(0,7):v.Period)===period)&&(!filter||pending(v)===filter)&&(!customer||customer===v.Customer)&&match(v.Name,v.ID,v.Plan,v.Sales,v.Reference,get(v.Customer)?.Username)&&(tab!=='Komisi'||v.Commission&&v.Sales)
  }).sort((a,b)=>(tab==='Pembayaran'?b.Paid.localeCompare(a.Paid):b.Due.localeCompare(a.Due)))}
  function drawList(){
   list.replaceChildren();stats.replaceChildren()
   if(tab==='Langganan'){
    for(const a of data.Accounts.filter(x=>x.Status==='Terdaftar'&&match(x.Name,x.Username,x.POP,x.Offer.Name))){
     const tools=ledgerLine(list,a.Name,[a.Username,a.Offer.Name,a.Monthly?'Bulanan':'Manual',a.Pending?a.Pending+' tertunda':a.Held||a.Isolated?'Diisolir':a.AutoCut?'Isolir otomatis aktif':''].filter(Boolean).join(' · '),rupiah(a.Offer.Price))
     action(tools,'Kelola',()=>subscription(a.ID))
    }
   }else{
    const rows=filtered(),paid=rows.filter(v=>v.Paid),unpaid=rows.filter(v=>!v.Paid),late=unpaid.filter(v=>v.Due<data.Today)
    if(tab==='Komisi'){
     const wait=rows.filter(v=>!v.Settled)
     ledgerCards(stats,[['Komisi',rupiah(tally(rows,'Commission')),rows.length+' invoice lunas'],['Belum cair',rupiah(tally(wait,'Commission')),wait.length+' transaksi']])
    }else if(tab==='Pembayaran')ledgerCards(stats,[['Dana diterima',rupiah(tally(rows)),rows.length+' pembayaran · bulan penerimaan']])
    else ledgerCards(stats,[['Nilai tagihan',rupiah(tally(rows)),rows.length+' invoice'],['Sudah lunas',rupiah(tally(paid)),paid.length+' tagihan'],['Piutang',rupiah(tally(unpaid)),late.length+' terlambat · '+rupiah(tally(late))]])
    if(tab==='Laporan'){
     list.append(uiNode('p','Ringkasan berdasarkan periode tagihan. Lihat Pembayaran untuk arus kas berdasarkan bulan penerimaan.'))
     for(const k of ['Tunai','Transfer','QRIS','Sebelumnya']){let part=paid.filter(x=>x.Method===k);ledgerLine(list,k,part.length+' pembayaran',rupiah(tally(part)))}
     list.append(uiNode('h2','Piutang per pelanggan'))
     for(const id of new Set(unpaid.map(v=>v.Customer))){let part=unpaid.filter(v=>v.Customer===id);ledgerLine(list,part[0].Name,part.length+' tagihan',rupiah(tally(part)))}
    }else for(const v of rows){
     if(tab==='Komisi'){
      let tools=ledgerLine(list,v.Sales+' · '+v.Name,v.ID+' · '+(v.Settled?'Dicairkan '+dayText(v.Settled):'Belum cair'),rupiah(v.Commission))
      if(!v.Settled)action(tools,'Catat pencairan',()=>{if(confirm('Komisi '+v.Sales+' sebesar '+rupiah(v.Commission)+' sudah dibayarkan?'))send({Action:'settle',ID:v.ID,Amount:v.Commission})})
     }else{
      let tools=ledgerLine(list,v.Name+' · '+v.Plan,v.ID+' · '+(v.Paid?v.Method+' '+dayText(v.Paid):'Tempo '+dayText(v.Due)),rupiah(v.Amount))
      tools.append(uiNode('small',pending(v),v.Paid?'green':v.Due<data.Today?'danger':''))
      action(tools,v.Paid?'Kuitansi':'Bayar / cetak',()=>receipt(v))
     }
    }
   }
   if(!list.childElementCount)list.append(uiNode('p','Belum ada data untuk pilihan ini.'))
  }
  drawList()
 }
 function operations(){
  if(tab==='Tiket'){
   if(role!=='teknisi')action(body,'＋ Tiket baru',()=>editTicket())
   for(const t of [...(data.Tickets||[])].reverse()){
    const tools=ledgerLine(body,t.Title,[get(t.Customer)?.Name,get(t.Customer)?.Address,get(t.Customer)?.Phone,t.Tech,dayText(t.Updated),t.Note].filter(Boolean).join(' · '),t.State)
    action(tools,'Perbarui',()=>editTicket(t))
   }
  }else{
   let f=form('Simpan perangkat atau alokasi',()=>send({Action:'asset',Asset:{Name:name.value,Kind:kind.value,Parent:parent.value,Capacity:Number(cap.value),Location:locationField.value,IP:ip.value}}))
   let kind=field(f,'Jenis',opts(['POP','OLT','PON','OTB','ODP','VLAN','Subnet','IP'])),name=field(f,'Nama',input('text','',64)),parent=field(f,'Upstream',opts([['','Tanpa upstream'],...(data.Assets||[]).map(v=>[v.ID,v.Kind+' · '+v.Name])])),cap=field(f,'Jumlah port / ID VLAN',input('number',0)),locationField=field(f,'Alamat / koordinat',input('text','',128)),ip=field(f,'Alamat IP atau CIDR',input('text'))
   name.required=true
   for(const v of data.Assets||[]){
    const assigned=v.Kind==='ODP'?data.Accounts.filter(a=>a.ODP?.toLowerCase()===v.Name.toLowerCase()&&a.Port&&a.Status==='Terdaftar'):[]
    let tools=ledgerLine(body,v.Kind+' · '+v.Name,[(data.Assets||[]).find(x=>x.ID===v.Parent)?.Name,v.Location,v.IP].filter(Boolean).join(' / '),v.Capacity?(v.Kind==='VLAN'?'VLAN '+v.Capacity:(v.Kind==='ODP'?assigned.length+' / ':'')+v.Capacity+' port'):'')
    if(assigned.length)tools.append(uiNode('small',assigned.map(a=>'#'+a.Port+' '+a.Name).join(' · ')))
    if(/^-?\d+(\.\d+)? *, *-?\d+(\.\d+)?$/.test(v.Location)){
     const [lat,lon]=v.Location.split(',').map(Number)
     if(Math.abs(lat)<=90&&Math.abs(lon)<=180)action(tools,'Peta',()=>window.open('https://www.openstreetmap.org/?mlat='+lat+'&mlon='+lon+'#map=17/'+lat+'/'+lon,'_blank','noopener,noreferrer'))
    }
   }
  }
 }
 function editTicket(t={}){
  page(t.ID?'Perbarui tiket':'Tiket baru')
  let f=form('Simpan tiket',()=>send({Action:'ticket',Ticket:{...t,Customer:owner.value,Title:title.value,Tech:tech.value,State:state.value,Note:note.value}}))
  const owner=field(f,'Pelanggan',opts([['','Gangguan jaringan'],...data.Accounts.map(a=>[a.ID,a.Name+' · '+a.Username])],t.Customer)),title=field(f,'Keluhan',input('text',t.Title,128)),tech=field(f,'Teknisi',input('text',t.Tech,64)),state=field(f,'Status',opts(['Baru','Dikerjakan','Menunggu','Selesai'],t.State)),note=field(f,'Catatan pengerjaan',input('text',t.Note,512))
  title.disabled=tech.disabled=role==='teknisi';title.required=true;owner.disabled=!!t.ID;state.disabled=!t.ID
 }
 if(role){$('gate').hidden=true;$('pass').value=''}
 $('ledgerClose').textContent=role?'Keluar':'Tutup'
 dialog.oncancel=e=>{if(role)e.preventDefault()}
 $('ledgerClose').onclick=async()=>{if(!role)return dialog.close();try{await api('logout',{})}finally{location.reload()}};$('ledgerRefresh').onclick=()=>send()
 dialog.onclose=()=>{body.replaceChildren();data=null;tell()}
 dialog.showModal();send()
}
for(const b of document.querySelectorAll('[data-finance]'))b.onclick=()=>openFinance(b.dataset.finance)

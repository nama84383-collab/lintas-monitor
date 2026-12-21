function openSales(){
 $('pass').value='';$('gate').hidden=true
 customerDesk(true)
}
async function customerDesk(sales=false){
 const dialog=$('desk'),form=$('deskForm'),fields=form.elements,msg=$('deskMsg')
 const money=n=>'Rp'+Number(n||0).toLocaleString('id-ID')
 const el=(tag,text='',cls='')=>{const e=document.createElement(tag);e.textContent=text;e.className=cls;return e}
 let live={},data={Offers:[],Accounts:[]},current={},busy=false
 const info=(text,bad=false)=>{msg.textContent=text;msg.className=bad?'error':'green';if(text)msg.scrollIntoView({block:'nearest'})}
 function page(name,title){
  for(const p of ['deskForm','deskList','deskCatalog','deskDetail'])$(p).hidden=p!==name
  $('deskTitle').textContent=title;$('deskBack').hidden=name==='deskList';dialog.scrollTop=0
  $('deskSecret').value='';$('deskSecret').type='password';info('')
 }
 async function run(order,done){
  if(busy)return
  busy=true
  const buttons=Array.from(dialog.querySelectorAll('button')).filter(b=>!b.disabled)
  buttons.forEach(b=>b.disabled=true)
  info('Memproses…')
  try{
   let response=await api('customers',{Order:order})
   if(!dialog.open)return
   data=response;info('');done()
  }catch(e){info(e.message,true)}
  finally{busy=false;buttons.forEach(b=>b.disabled=false);$('deskSecret').value=''}
 }
 function rows(){
  let box=$('deskRows'),q=$('deskFilter').value.trim().toLowerCase()
  box.replaceChildren()
  let accounts=data.Accounts.filter(a=>[a.Name,a.Phone,a.Serial,a.Username,a.Invoice,a.Status,a.Sales,a.Offer?.Name].join(' ').toLowerCase().includes(q)).reverse()
  $('deskCount').textContent=accounts.length+' pelanggan · '+data.Offers.filter(o=>!o.Disabled).length+' paket aktif · '+money((sales?accounts.reduce((n,a)=>n+(a.Invoice&&!a.Paid?a.Offer.Price:0),0):tally((data.Bills||[]).filter(v=>!v.Paid&&accounts.some(a=>a.ID===v.Customer)))))+' belum dibayar'
  if(!accounts.length)box.append(el('p',q?'Tidak ada hasil.':'Belum ada pelanggan. '+(!sales&&!data.Offers.length?'Buat paket terlebih dahulu melalui Kelola paket.':'Pilih Tambah Cepat untuk memulai.')))
  for(const a of accounts){
   const row=el('div','','row deskRow'),label=el('div'),actions=el('div','','group')
   label.append(el('b',a.Name),el('small',[a.Username,a.Offer?.Name,a.POP,a.External?"Impor billing":a.Status,a.Pending||((a.Isolated||a.Held)?"Isolir":""),live[a.ID],a.Invoice?(!sales&&(data.Bills||[]).some(v=>v.Customer===a.ID&&!v.Paid)?'Ada piutang':a.Paid?'Lunas':'Belum lunas'):''].filter(Boolean).join(' · ')))
   action(actions,'Detail',()=>detail(a))
   if(a.Status==='Draf'||(!sales&&a.Status==='Pengajuan'))action(actions,'Lanjutkan',()=>edit(a),'primary')
   row.append(label,actions);box.append(row)
  }
 }
 function list(){page('deskList',sales?'Pengajuan saya':'Pelanggan & paket');rows()}
 function reload(){run({Action:'list'},list)}
 const offer=$('offerForm').elements
 function fillPOP(){
  const pop=data.POPs?.[offer.POP.value]
  $('speeds').hidden=!pop
  offer.Router.readOnly=offer.Profile.readOnly=!!pop
  offer.Router.value=pop?(offer.Mode.value==='radius'?pop.Radius:offer.POP.value):''
  offer.Profile.value=pop?'Otomatis':''
  $('popNote').textContent=pop?'NAS '+pop.NAS+' · Pool '+pop.Pool+' · '+pop.Ranges:'Mode manual memakai profil yang sudah tersedia. Untuk mode otomatis jalankan setup-pop.py di STB.'
 }
 offer.POP.onchange=offer.Mode.onchange=fillPOP
 function catalog(){
  offer.POP.replaceChildren(...Object.entries(data.POPs||{}).map(([id,p])=>new Option(id+' · '+p.NAS,id)),new Option('Manual',''))
  fillPOP()
  page('deskCatalog','Kelola paket')
  const box=$('deskOffers');box.replaceChildren()
  for(const o of data.Offers){
   const row=el('div','','row deskRow'),label=el('div')
   label.append(el('b',o.Name+' · '+money(o.Price)),el('small',[o.Mode,o.POP||o.Router,o.Profile,o.Pool?o.Pool+" · ↓ "+o.Down+" / ↑ "+o.Up+" Mbps":"Manual",o.Disabled?'Nonaktif':'Aktif'].join(' · ')))
   row.append(label)
   action(row,o.Disabled?'Aktifkan':'Nonaktifkan',()=>run({Action:'toggle',Offer:{ID:o.ID,Disabled:!o.Disabled}},catalog))
   box.append(row)
  }
 }
 $('offerForm').onsubmit=e=>{
  e.preventDefault();const o=Object.fromEntries(new FormData(e.target));o.Price=Number(o.Price)
  for(const input of $('speeds').querySelectorAll('input'))o[input.name]=o.POP?Number(input.value):0
  run({Action:'offer',Offer:o},()=>{e.target.reset();catalog();info('Paket tersimpan.')})
 }
 function summary(){
  const o=data.Offers.find(p=>p.ID===fields.PlanID.value)
  fields.POP.readOnly=!!o?.POP
  if(o?.POP)fields.POP.value=o.POP
  $('deskSummary').textContent=o?[money(o.Price)+'/bulan',o.Mode,o.Router,o.Profile,o.Pool?o.Pool+" · ↓ "+o.Down+" / ↑ "+o.Up+" Mbps":"Manual"].join(' · '):'Pilih paket untuk melihat harga dan server.'
 }
 function edit(a={}){
  current=a.ID?a:{ID:Array.from(crypto.getRandomValues(new Uint8Array(16)),n=>n.toString(16).padStart(2,'0')).join('')}
  page('deskForm',a.ID?'Lanjutkan pendaftaran':'Tambah Cepat')
  form.reset();form.querySelector('details').open=false
  const pick=$('selectPop'),ids=[...new Set(data.Offers.filter(o=>!o.Disabled&&o.POP).map(o=>o.POP))]
  pick.replaceChildren(new Option('Semua POP',''),...ids.map(id=>new Option(id,id)))
  if(ids.includes(a.POP))pick.value=a.POP
  pick.onchange=()=>{
   fields.POP.value=pick.value
   const plans=data.Offers.filter(o=>!o.Disabled&&(!pick.value||o.POP===pick.value))
   fields.PlanID.replaceChildren(new Option('Pilih paket',''),...plans.map(o=>new Option(o.Name+' · '+money(o.Price),o.ID)))
   if(plans.length===1)fields.PlanID.value=plans[0].ID
   summary()
  }
  pick.onchange()
  let generated=''
  fields.Phone.oninput=()=>{if(!fields.Username.value||fields.Username.value===generated)fields.Username.value=generated='lp'+fields.Phone.value.replace(/[^0-9]/g,'').replace(/^0/,'62')}
  $('genTools').hidden=sales
  $('generate').onclick=()=>{$('deskSecret').value=Array.from(crypto.getRandomValues(new Uint8Array(12)),v=>v.toString(16).padStart(2,'0')).join('');info('Simpan password sebelum aktivasi.')}
  $('showPass').onclick=()=>{$('deskSecret').type=$('deskSecret').type==='password'?'text':'password'}
  $('oltNames').replaceChildren(...allDevices.filter(d=>d.OLT).map(d=>new Option(d.Name,d.Name)))
  for(let e of fields)if(e.name&&a[e.name]!=null){if(e.type==='checkbox')e.checked=a[e.name];else e.value=a[e.name]}
  fields.Sales.parentElement.hidden=fields.Commission.parentElement.hidden=sales
  $('deskPassword').hidden=$('deskActivate').hidden=$('deskInvoice').hidden=sales
  fields.PlanID.onchange=()=>{const p=data.Offers.find(o=>o.ID===fields.PlanID.value);pick.value=p?.POP||'';fields.POP.value=pick.value;summary()};summary()
 }
 form.onsubmit=e=>{
  e.preventDefault()
  const actionName=e.submitter?.value||'draft',activate=['invoice','activate'].includes(actionName)
  let c=Object.fromEntries(new FormData(form));c.ID=current.ID;c.Commission=Number(c.Commission);c.Consent=fields.Consent.checked
  for(const k in c)if(typeof c[k]==='string')c[k]=c[k].trim()
  if(c.Port&&!c.ODP)return info('Lengkapi nama ODP.',true)
  if(activate&&!$('deskSecret').value)return info('Isi password PPPoE untuk aktivasi.',true)
  if(data.Accounts.some(a=>a.ID!==c.ID&&a.Phone===c.Phone.replace(/[^0-9]/g,'').replace(/^0/,'62'))&&!confirm('Nomor sudah terdaftar. Lanjutkan dengan nomor yang sama?'))return
  if(activate&&!confirm('Daftarkan akun PPPoE '+c.Username+' di server paket ini?'))return
  run({Action:actionName,Customer:c,Revision:current.Revision||0,Secret:activate?$('deskSecret').value:''},()=>{
   $('deskFilter').value='';list();info('Data tersimpan. '+(activate?'Akun terdaftar. Periksa sesi online di MikroTik.':''))
  })
 }
 function detail(a){
  page('deskDetail',a.Invoice?'Invoice awal':'Data pelanggan')
  let box=$('deskDetail'),card=el('article'),tools=el('div','','group')
  card.append(el('h2',a.Name),el('p',[a.Phone,a.Email,a.Address].filter(Boolean).join(' · ')))
  for(const [k,v] of Object.entries({'Nomor invoice':a.Invoice,'Paket':a.Offer?.Name,'Harga':a.Offer?.Price?money(a.Offer.Price):'','Jatuh tempo':a.Due,'Pembayaran':a.Invoice?(a.Paid?'Lunas · '+a.Paid:'Belum lunas'):'','Akun':[a.Username,a.IP,a.Status].filter(Boolean).join(' · '),'Server':[a.Offer?.Mode,a.Offer?.Router,a.Offer?.Profile].filter(Boolean).join(' · '),'Jalur':[a.POP,a.OLT,a.PON,a.ODP,a.Port,a.Serial].filter(Boolean).join(' / '),'Sales':a.Sales,'Komisi':a.Commission?money(a.Commission):'','Catatan':a.Note})){
   if(v){const row=el('div','','row deskRow');row.append(el('small',k),el('b',v));card.append(row)}
  }
  box.replaceChildren(card,tools)
  if(sales)return
  function submit(kind,question,secret=''){
   if(confirm(question))run({Action:kind,Customer:{ID:a.ID},Revision:a.Revision,Secret:secret},()=>{let v=data.Accounts.find(x=>x.ID===a.ID);v?detail(v):list()})
  }
  if(a.Status==='Terdaftar'&&a.Offer.POP){
   tools.append(el('small',[live[a.ID],a.Isolated?'Isolir manual':'',a.Offer.Pool].filter(Boolean).join(' · ')))
   if(!a.External&&!a.AutoCut)action(tools,a.Isolated?'Buka isolir':'Isolir',()=>submit(a.Isolated?'restore':'isolate','Ubah akses '+a.Username+' dan putus sesi agar login ulang?'))
  }
  if(['Draf','Pengajuan'].includes(a.Status))action(tools,'Hapus',()=>submit('discard','Hapus data ini?'))
  if(a.Status==='Diperiksa'){
   let input=el('input');input.type='password';input.autocomplete='new-password';input.placeholder='Password PPPoE semula'
   tools.append(el('small','Periksa server terlebih dahulu. Gunakan password yang sama.'),input)
   for(const flag of [false,true])action(tools,flag?'Coba lagi + invoice':'Coba lagi',()=>{submit(flag?'retryInvoice':'retry','Periksa atau buat ulang jika akun belum ada?',input.value);input.value=''})
  }
  if(a.Status==='Terdaftar'){
   if(!a.Invoice)action(tools,'Buat invoice awal',()=>submit('bill','Terbitkan invoice '+money(a.Offer.Price)+'?'),'primary')
   else{
    action(tools,'Cetak / PDF',()=>window.print())
    action(tools,'Tagihan & pembayaran',()=>{dialog.close();openFinance('Tagihan',a.ID)},'primary')
   }
   if(a.Consent)action(tools,'Buka WhatsApp',()=>window.open('https://wa.me/'+a.Phone+'?text='+encodeURIComponent('Halo '+a.Name+', selamat datang di Lintas Persada. Paket '+a.Offer.Name+' sudah terdaftar.'),'_blank','noopener,noreferrer'))
  }
 }
 $('deskMonitor').hidden=sales
 $('deskMonitor').onclick=async()=>{
  if(busy)return
  busy=true
  try{info('Membaca sesi PPPoE…');live=await api('customers',{Order:{Action:'monitor'}});rows();info(Object.keys(live).filter(k=>k.startsWith('pop:')).map(k=>k.slice(4)+' · '+live[k]).join(' / ')||'Jalankan setup-pop.py untuk menghubungkan API.')}
  catch(e){info(e.message,true)}finally{busy=false}
 }
 $('deskPlans').hidden=sales;$('deskPlans').onclick=catalog
 $('deskNew').onclick=()=>edit();$('deskFilter').oninput=rows;$('deskFilter').value=''
 $('deskBack').onclick=reload;$('deskExit').textContent=sales?'Keluar':'Tutup'
 $('deskExit').onclick=async()=>{if(sales){try{await api('logout',{})}finally{location.reload()}}else dialog.close()}
 dialog.oncancel=e=>{if(sales||busy)e.preventDefault()}
 let poll=setInterval(()=>{if(!sales&&dialog.open&&!document.hidden&&!$('deskList').hidden&&!busy&&Object.keys(data.POPs||{}).length)$('deskMonitor').click()},60000)
 dialog.onclose=()=>{clearInterval(poll);form.reset();$('deskRows').replaceChildren();$('deskDetail').replaceChildren();data={Offers:[],Accounts:[]};current={}}
 dialog.showModal();list();reload()
}
$('customers').onclick=()=>customerDesk()

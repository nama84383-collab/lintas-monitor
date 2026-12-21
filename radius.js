;(()=>{
 const dialog=$('rad'),select=$('radTarget'),msg=$('radMsg'),form=$('radForm')
 let tab='Sessions',data={},locked=false,generation=0
 const tabs={
 Sessions:['Sesi PPPoE',{username:'Pelanggan',nas:'NAS',ip:'IP',up:'Unggah',down:'Unduh',seen:'Terakhir · WIB',state:'Data'},'Sesi accounting tanpa waktu berhenti. Data lebih dari 10 menit perlu diperiksa. Maksimal 500 sesi.'],
 NAS:['NAS',{name:'Nama',ip:'Alamat NAS',type:'Tipe'},'Perubahan NAS disimpan di PostgreSQL. FreeRADIUS membaca ulang daftar saat restart dengan read_clients aktif.'],
 Groups:['Grup paket',{name:'Grup',attribute:'Atribut',value:'Nilai'},'Gunakan nama grup saat membuat paket melalui menu Pelanggan.'],
 Users:['Akun',{username:'Username',profile:'Grup'},'Akun di radcheck dan grup yang ditetapkan di radusergroup.'],
 Rejects:['Login gagal',{stamp:'Waktu · WIB',username:'Username',reply:'Respons'},'50 penolakan terbaru dari radpostauth. Perlu pencatatan SQL untuk Access-Reject.']
 }
 const node=(tag,text)=>{const n=document.createElement(tag);n.textContent=text;return n}
 const size=n=>n===''?'—':(Number(n)/1048576).toLocaleString('id-ID',{maximumFractionDigits:2})+' MiB'
 const apiCall=(Action,other={})=>api('radius',{Radius:{Action,Target:select.value,...other}})
 function clear(){form.reset();form.hidden=true;$('radFields').replaceChildren()}
 function status(t,err=false){msg.className=err?'error':'green';msg.textContent=t}
 function draw(){
  const [title,cols,foot]=tabs[tab],filter=$('radSearch').value.trim().toLowerCase()
  const rows=(data[tab]||[]).filter(x=>Object.values(x).join(' ').toLowerCase().includes(filter))
  $('radFoot').textContent=foot
  $('radAdd').hidden=!['NAS','Groups'].includes(tab)
  $('radAdd').textContent=tab==='NAS'?'＋ Tambah NAS':'＋ Tambah grup'
  $('radTabs').replaceChildren()
  for(const [id,[label]] of Object.entries(tabs))action($('radTabs'),label,()=>{clear();tab=id;$('radSearch').value='';draw()},tab===id?'primary':'')
  const head=node('tr',''),ops=['NAS','Sessions'].includes(tab)
  for(const label of Object.values(cols))head.append(node('th',label))
  if(ops)head.append(node('th','Tindakan'))
  $('radCols').replaceChildren(head)
  const body=$('radRows');body.replaceChildren()
  for(const row of rows){
   const tr=body.insertRow()
   for(const k of Object.keys(cols))cell(tr,['up','down'].includes(k)?size(row[k]):row[k]||'—')
   if(!ops)continue
   const td=tr.insertCell()
   if(tab==='NAS')action(td,'Edit',()=>edit(row))
   else if(row.state==='Baru'){
    for(const name of ['CoA','Disconnect'])action(td,name,()=>{
     let Rate=name==='CoA'?prompt('Batas sementara, contoh 5M/20M'):''
     if(Rate===null||!confirm(name+' untuk '+row.username+' pada '+row.nas+'?'))return
     run(name.toLowerCase(),{ID:Number(row.id),User:row.username,Rate})
    })
   }else td.textContent='—'
  }
  if(!rows.length){const td=body.insertRow().insertCell();td.colSpan=Object.keys(cols).length+Number(ops);td.textContent='Belum ada data yang cocok.'}
 }
 function edit(row={}){
  clear();form.hidden=false
  const fields=tab==='NAS'?[['Name','Nama NAS',row.name],['IP','IPv4 privat',row.ip],['Secret',row.id?'Secret baru · kosongkan agar tetap':'Shared secret · minimal 16 karakter']]:[['Group','Nama grup'],['Rate','Unggah/unduh · contoh 5M/20M']]
  for(const [key,label,value] of fields){
   const wrap=node('label',label),input=document.createElement('input')
   input.name=key;input.required=!(key==='Secret'&&row.id);input.value=value||''
   if(key==='Secret'){input.type='password';input.autocomplete='new-password';input.minLength=16}
   wrap.append(input);$('radFields').append(wrap)
  }
  form.onsubmit=e=>{e.preventDefault();run(tab==='NAS'?'nas':'group',{ID:Number(row.id||0),...Object.fromEntries(new FormData(form))})}
 }
 async function run(mode,params={}){
  if(locked)return
  const token=generation
  locked=true;select.disabled=true;$('radBody').inert=true;status('Menghubungi server…')
  try{
   if(mode==='targets'){
    const d=await apiCall(mode)
    if(token!==generation)return
    select.replaceChildren(...d.Targets.map(k=>new Option(k,k)))
    $('radSetup').hidden=!!select.value
    mode='list'
   }
   if(!select.value){status('Belum ada server RADIUS.');return}
   let note=''
   if(mode!=='list'){
    const result=await apiCall(mode,params)
    if(token!==generation)return
    note=result.Message
    if(['test','ping'].includes(mode)){status(note);return}
    clear()
   }
   const result=await apiCall('list')
   if(token!==generation)return
   data=result
   $('radCards').replaceChildren()
   for(const [title,value] of [['Akun',data.Accounts],['Sesi terbuka',data.Open],['Data ≤ 10 menit',data.Fresh],['Isolir otomatis',data.Auto?'Terpilih':'Nonaktif']]){
    const card=node('article','');card.append(node('small',title),node('b',value));$('radCards').append(card)
   }
   $('radBody').hidden=false;draw();status(note||data.Message+' · '+new Date().toLocaleTimeString('id-ID'))
  }catch(e){if(token===generation)status(e.message,true)}
  finally{if(token===generation){locked=false;select.disabled=false;$('radBody').inert=false}}
 }
 $('radiusMenu').onclick=()=>{dialog.showModal();tab='Sessions';$('radBody').hidden=true;$('radSetup').hidden=true;run('targets')}
 dialog.onclose=()=>{generation++;locked=false;clear();data={};$('radSearch').value='';$('radRows').replaceChildren()}
 select.onchange=()=>{clear();$('radBody').hidden=true;run('list')}
 $('radReload').onclick=()=>run(select.value?'list':'targets')
 $('radDB').onclick=()=>run('ping');$('radTest').onclick=()=>run('test')
 $('radSearch').oninput=draw;$('radAdd').onclick=()=>edit();$('radCancel').onclick=clear
})()

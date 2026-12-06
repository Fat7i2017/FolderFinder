const $=id=>document.getElementById(id);let busy=false,version='',timer,sequence=0,stopped=false,choosing=false,checking=false,view={},listKey='';
async function api(route,body){const r=await fetch(route,body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw Error(j.error||'Request failed');return j}
function notice(t){$('notice').textContent=t}
function showFolders(s){
 const key=JSON.stringify([s.folders,s.busy,s.root]);if(key===listKey)return;listKey=key;
 for(const [list,label,fav] of [['favList','favLabel',true],['recentList','recentLabel',false]]){
  const files=(s.folders||[]).filter(f=>f.favorite===fav);
  $(label).hidden=!files.length;$(list).replaceChildren();
  for(const f of files){const b=document.createElement('button');b.textContent=f.name||f.path;b.title=f.path;b.disabled=s.busy;b.classList.toggle('active',f.path===s.root);b.onclick=()=>{$('root').value=f.path;loadFolder()};$(list).append(b)}
 }
}
function paint(s){
 view=s;busy=s.busy;showFolders(s);
 $('load').disabled=busy;$('choose').disabled=busy||choosing;
 $('pause').hidden=!busy||s.saving;$('pause').disabled=s.pausing;
 $('resume').hidden=busy||!s.paused;
 $('cancel').hidden=!busy&&!s.paused;$('cancel').disabled=s.saving;
 $('cancel').textContent=s.paused?'Discard paused scan':'Cancel scan';
 $('scan').hidden=!s.root||busy||s.paused;$('scan').textContent=s.hasIndex?'Full rebuild':'Build index';$('scan').classList.toggle('primary',!s.hasIndex);
 $('add').hidden=!s.root||!s.hasIndex||busy||s.paused;
 $('star').hidden=!s.root||busy;
 $('star').textContent=(s.folders||[]).some(f=>f.path===s.root&&f.favorite)?'★ Favorited':'☆ Favorite';
 if(!$('root').value&&s.root)$('root').value=s.root;
 const progress=s.mode==='add'?'new items found':'items found';
 $('status').textContent=s.busy?(s.saving?(s.pausing?'Saving progress…':'Saving index…'):s.pausing?'Pausing after the current folder…':`Indexing… ${s.count.toLocaleString()} ${progress}. ${s.skipped} inaccessible paths skipped.`):s.paused?`Paused • ${s.count.toLocaleString()} ${progress}. Resume here, even after quitting.`:s.updated?`${s.indexed.toLocaleString()} items saved • ${new Date(s.updated).toLocaleString()} • ${s.root}`:s.root?'No saved index for this folder yet.':'Choose a folder or reopen a saved one. No scan starts automatically.';
 if(!s.dates){$('from').value='';$('to').value=''}
 $('from').disabled=!s.dates;$('to').disabled=!s.dates;
 $('dateNote').textContent=s.updated&&!s.dates?'This older index has no dates. Rebuild to enable modified-date filters.':s.dates?'Modified dates reflect when each item was indexed.'+(s.missingDates?' '+s.missingDates+' unreadable dates are excluded when filtered.':''):'Build an index to capture modified dates.';
 const next=s.root+s.updated;
 if(s.error)notice(s.error);else if(s.result&&s.result!==paint.result)notice(s.result);
 paint.result=s.result;
 if(version!==next){version=next;runSearch()}
}
async function status(){if(stopped||checking)return;checking=true;try{paint(await api('status'))}catch(e){notice('App is not connected. Reopen Folder Finder if you closed it.')}finally{checking=false}}
async function runSearch(){const id=++sequence,q=$('query').value.trim();if(!q&&!$('type').value&&!$('ext').value&&!$('from').value&&!$('to').value){$('count').textContent='';$('results').replaceChildren();const d=document.createElement('div');d.className='empty';d.textContent='Use words in any order, partial names or small typos. Closest matches appear first.';$('results').append(d);return}try{const r=await api('search?q='+encodeURIComponent(q)+'&kind='+$('kind').value+'&type='+$('type').value+'&ext='+encodeURIComponent($('ext').value)+'&from='+$('from').value+'&to='+$('to').value);if(id!==sequence)return;$('count').textContent=`${r.total.toLocaleString()} matches • Closest first`+(r.total>300?' • Showing first 300. Add more letters to narrow your search.':'');$('results').replaceChildren();for(const x of r.rows){const row=document.createElement('div');row.className='item';const icon=document.createElement('div');icon.className='icon';icon.textContent=x.folder?'DIR':'FILE';const detail=document.createElement('div');const name=document.createElement('div');name.className='name';name.textContent=x.name;if(x.match){const badge=document.createElement('span');badge.textContent=' · Similar name';badge.style.cssText='color:#e3b87f;font-size:12px;font-weight:400';name.append(badge)}const path=document.createElement('div');path.className='path';path.textContent=x.path;if(x.hasModified){const date=document.createElement('div');date.style.cssText='font-size:12px;color:#8297af;margin-top:5px';date.textContent='Modified '+new Date(x.modified*1000).toLocaleDateString();detail.append(date)};detail.prepend(name,path);const actions=document.createElement('div');actions.className='actions';const copy=document.createElement('button');copy.textContent='Copy path';copy.onclick=async()=>{try{await navigator.clipboard.writeText(x.path);copy.textContent='Copied';setTimeout(()=>copy.textContent='Copy path',1200)}catch{notice('Select the path text and copy it manually.')}};const reveal=document.createElement('button');reveal.textContent='Show in folder';reveal.onclick=async()=>{try{await api('reveal',{path:x.path})}catch(e){notice(e.message)}};actions.append(copy,reveal);row.append(icon,detail,actions);$('results').append(row)}if(!r.rows.length){const d=document.createElement('div');d.className='empty';d.textContent='No matches. Try a shorter name or rebuild the index.';$('results').append(d)}}catch(e){notice(e.message)}}
$('choose').onclick=async()=>{choosing=true;$('choose').disabled=true;try{const r=await api('choose',{});if(r.path){$('root').value=r.path;await loadFolder()}}catch(e){notice(e.message)}finally{choosing=false;$('choose').disabled=busy}};
async function loadFolder(){notice('');try{const s=await api('select',{path:$('root').value});$('root').value=s.root;paint(s)}catch(e){notice(e.message)}}
$('load').onclick=loadFolder;$('root').onkeydown=e=>{if(e.key==='Enter')loadFolder()};
async function startScan(mode){if(!view.root)return;if($('root').value.trim()!==view.root){notice('Load the edited folder path first.');return}
 if(mode==='full'&&view.hasIndex&&!confirm('Rebuild this index? Your files will not be changed.'))return;
 notice('');try{await api('scan',{path:view.root,mode});await status()}catch(e){notice(e.message)}}
$('scan').onclick=()=>startScan('full');$('add').onclick=()=>startScan('add');$('resume').onclick=()=>startScan('resume');
$('star').onclick=async()=>{try{paint(await api('favorite',{path:view.root,favorite:!(view.folders||[]).some(f=>f.path===view.root&&f.favorite)}))}catch(e){notice(e.message)}};
$('pause').onclick=async()=>{try{paint(await api('pause',{}))}catch(e){notice(e.message)}};
$('cancel').onclick=async()=>{if(view.paused&&!confirm('Discard the saved scan progress? The previous index will be kept.'))return;try{paint(await api('cancel',{}))}catch(e){notice(e.message)}};
$('query').oninput=()=>{clearTimeout(timer);timer=setTimeout(runSearch,150)};$('kind').onchange=runSearch;for(const id of ['type','ext','from','to'])$(id).onchange=runSearch;$('clear').onclick=()=>{for(const id of ['type','ext','from','to'])$(id).value='';$('kind').value='all';notice('');runSearch()};$('quit').onclick=async()=>{if(!confirm('Quit Folder Finder? Your saved index will remain.'))return;try{await api('quit',{})}catch(e){notice(e.message);return}stopped=true;document.body.replaceChildren();const h=document.createElement('h1');h.textContent='Folder Finder is closed.';const p=document.createElement('p');p.textContent='You can close this tab. Reopen the app to search again.';document.body.append(h,p)};status();setInterval(status,1000);

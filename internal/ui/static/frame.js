function remember(k,v){ try{ localStorage.setItem(k,v); }catch(e){} }
function toggleTheme(){
  var d=document.documentElement, cur=d.dataset.theme==='dark'?'light':'dark';
  d.dataset.theme=cur; remember('hostq-theme',cur);
}
// "Website" in the top bar goes back to the website that was open last.
(function(){
  var last=document.body.dataset.site;
  if(last){ remember('hostq-site',last); return; }
  try{ last=localStorage.getItem('hostq-site'); }catch(e){}
  if(!last) return;
  var known=Array.prototype.some.call(document.querySelectorAll('.switch [data-domain]'),function(a){ return a.dataset.domain===last; });
  if(known) document.querySelectorAll('.seg-site').forEach(function(a){ a.href='/site?domain='+encodeURIComponent(last); });
})();
// Menu: narrow or wide on a computer, a sliding panel on a phone.
function toggleNav(){
  var d=document.documentElement, mini=d.dataset.nav!=='mini';
  if(mini) d.dataset.nav='mini'; else delete d.dataset.nav;
  remember('hostq-nav',mini?'mini':'');
}
function openDrawer(){ document.documentElement.dataset.drawer='open'; var a=document.querySelector('.side .nav a.active')||document.querySelector('.side a'); if(a) a.focus(); }
document.querySelectorAll('.seg.in-side a').forEach(function(a){ a.addEventListener('click',function(){
  // The list of websites is the place to choose one, so the menu must not cover it.
  if(a.pathname==='/sites'||a.classList.contains('on')) return;
  try{ sessionStorage.setItem('hostq-menu','1'); }catch(e){}
}); });
// The raw tools of a website stay folded away until asked for.
function closeDrawer(){ if(document.documentElement.dataset.drawer){ delete document.documentElement.dataset.drawer; document.querySelector('.burger').focus(); } }
// Drop-down menus close when you click elsewhere or press Escape.
document.addEventListener('click',function(e){ document.querySelectorAll('.menu[open]').forEach(function(m){ if(!m.contains(e.target)) m.open=false; }); });
document.addEventListener('keydown',function(e){ if(e.key!=='Escape') return; document.querySelectorAll('.menu[open]').forEach(function(m){ m.open=false; m.querySelector('summary').focus(); }); closeDrawer(); });

// Cmd+K palette
var paletteItems=[], paletteIndex=0;
function buildPalette(){
  var data=document.getElementById('palette-data');
  if(!data) return;
  paletteItems = Array.prototype.slice.call(data.querySelectorAll('a')).map(function(a){
    return {label:a.textContent.trim(), cat:a.dataset.cat||'', href:a.getAttribute('href'), icon:a.dataset.icon||''};
  });
}
function renderPalette(q){
  q = (q||'').trim().toLowerCase();
  var list = document.getElementById('paletteList');
  list.innerHTML = '';
  var filtered = paletteItems;
  if(q){
    filtered = paletteItems.filter(function(it){ return it.label.toLowerCase().indexOf(q)>=0 || it.cat.toLowerCase().indexOf(q)>=0; });
  }
  if(filtered.length===0){
    list.innerHTML = '<div class="palette-empty">No matches</div>';
    paletteIndex = -1; return;
  }
  paletteIndex = 0;
  var byCat = {};
  filtered.forEach(function(it,i){ (byCat[it.cat] = byCat[it.cat]||[]).push({it:it,i:i}); });
  Object.keys(byCat).forEach(function(cat){
    var h=document.createElement('div'); h.className='palette-cat'; h.textContent=cat; list.appendChild(h);
    byCat[cat].forEach(function(entry){
      var row=document.createElement('a'); row.className='palette-row'; row.href=entry.it.href;
      row.innerHTML='<span class="palette-label">'+escapeHtml(entry.it.label)+'</span><span class="palette-hint">'+escapeHtml(entry.it.cat)+'</span>';
      row.dataset.idx = entry.i;
      list.appendChild(row);
    });
  });
  highlightRow();
}
function escapeHtml(s){ return s.replace(/[&<>"]/g, function(c){ return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]; }); }
function highlightRow(){
  var rows = document.querySelectorAll('#paletteList .palette-row');
  rows.forEach(function(r,i){ r.classList.toggle('on', i===paletteIndex); });
  if(rows[paletteIndex]) rows[paletteIndex].scrollIntoView({block:'nearest'});
}
function openPalette(){
  if(!paletteItems.length) buildPalette();
  var bg=document.getElementById('palette'); bg.classList.add('show');
  var inp=document.getElementById('paletteInput'); inp.value=''; renderPalette('');
  inp.focus();
}
function closePalette(){ document.getElementById('palette').classList.remove('show'); }
document.addEventListener('keydown',function(e){
  var k=(e.key||'').toLowerCase();
  if((e.ctrlKey||e.metaKey) && k==='k'){ e.preventDefault(); openPalette(); return; }
  var open = document.getElementById('palette') && document.getElementById('palette').classList.contains('show');
  if(!open) return;
  if(k==='escape'){ closePalette(); return; }
  var rows = document.querySelectorAll('#paletteList .palette-row');
  if(k==='arrowdown'){ e.preventDefault(); paletteIndex=Math.min(rows.length-1,paletteIndex+1); highlightRow(); }
  else if(k==='arrowup'){ e.preventDefault(); paletteIndex=Math.max(0,paletteIndex-1); highlightRow(); }
  else if(k==='enter'){ e.preventDefault(); if(rows[paletteIndex]) window.location = rows[paletteIndex].getAttribute('href'); }
});
document.addEventListener('input',function(e){
  if(e.target && e.target.id==='paletteInput') renderPalette(e.target.value);
});
// Websites: a row unfolds to show its tools, and stays open next time.
(function(){
  var KEY='hostq-open';
  function saved(){ try{ return JSON.parse(localStorage.getItem(KEY))||[]; }catch(e){ return []; } }
  function set(item,open){ item.classList.toggle('open',open); item.querySelector('.twist').setAttribute('aria-expanded',open); }
  var items=document.querySelectorAll('.site-item'), list=saved();
  items.forEach(function(i){ if(items.length===1||list.indexOf(i.dataset.domain)>=0) set(i,true); });
  document.addEventListener('click',function(e){
    var row=e.target.closest('.site-row');
    if(!row||e.target.closest('a,.btn')) return;
    var item=row.parentNode, open=!item.classList.contains('open'), d=item.dataset.domain;
    set(item,open);
    var l=saved().filter(function(x){ return x!==d; }); if(open) l.push(d);
    remember(KEY,JSON.stringify(l.slice(-20)));
  });
})();
// Search boxes above lists: data-find holds the selector of the rows.
document.addEventListener('input',function(e){
  var sel=e.target.getAttribute&&e.target.getAttribute('data-find'); if(!sel) return;
  var q=e.target.value.trim().toLowerCase(), shown=0;
  document.querySelectorAll(sel).forEach(function(r){ var hit=(r.dataset.domain||r.textContent).toLowerCase().indexOf(q)>=0; r.hidden=!hit; if(hit) shown++; });
  var none=document.getElementById(e.target.getAttribute('aria-describedby')); if(none) none.hidden=shown>0;
});

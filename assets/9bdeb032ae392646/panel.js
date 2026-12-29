
function remember(k,v){ try{ localStorage.setItem(k,v); }catch(e){} }
function toggleTheme(){
  var d=document.documentElement, cur=d.dataset.theme==='dark'?'light':'dark';
  d.dataset.theme=cur; remember('hostq-theme',cur);
}
// "Website" in the top bar goes back to the website that was open last.
function hqLastSite(){
  var last=document.body.dataset.site;
  if(last){ remember('hostq-site',last); return; }
  try{ last=localStorage.getItem('hostq-site'); }catch(e){}
  if(!last) return;
  var known=Array.prototype.some.call(document.querySelectorAll('.switch [data-domain]'),function(a){ return a.dataset.domain===last; });
  if(known) document.querySelectorAll('.seg-site').forEach(function(a){ a.href='/site?domain='+encodeURIComponent(last); });
}
hqLastSite();
// Menu: narrow or wide on a computer, a sliding panel on a phone.
function toggleNav(){
  var d=document.documentElement, mini=d.dataset.nav!=='mini';
  if(mini) d.dataset.nav='mini'; else delete d.dataset.nav;
  remember('hostq-nav',mini?'mini':'');
}
// The narrow menu has no room to unfold a group, so it becomes wide first.
function unfoldNav(){ if(document.documentElement.dataset.nav==='mini'&&matchMedia('(min-width:901px)').matches) toggleNav(); }
function openDrawer(){ document.documentElement.dataset.drawer='open'; var a=document.querySelector('.side .nav a.active')||document.querySelector('.side a'); if(a) a.focus(); }
document.addEventListener('click',function(e){
  var a=e.target.closest('.seg.in-side a');
  // The list of websites is the place to choose one, so the menu must not cover it.
  if(!a||a.pathname==='/sites'||a.classList.contains('on')) return;
  try{ sessionStorage.setItem('hostq-menu','1'); }catch(e){}
});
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
  else if(k==='enter'){ e.preventDefault(); if(rows[paletteIndex]) hqGo(rows[paletteIndex].href); }
});
document.addEventListener('input',function(e){
  if(e.target && e.target.id==='paletteInput') renderPalette(e.target.value);
});
// Websites: the arrow shows the tools of one website at a time.
document.addEventListener('click',function(e){
  var row=e.target.closest('.site-row');
  if(!row||e.target.closest('a,.btn')) return;
  var item=row.parentNode, open=!item.classList.contains('open');
  document.querySelectorAll('.site-item').forEach(function(i){
    i.classList.toggle('open',open&&i===item); i.querySelector('.twist').setAttribute('aria-expanded',open&&i===item);
  });
});
// Search boxes above lists: data-find holds the selector of the rows.
document.addEventListener('input',function(e){
  var sel=e.target.getAttribute&&e.target.getAttribute('data-find'); if(!sel) return;
  var q=e.target.value.trim().toLowerCase(), shown=0;
  document.querySelectorAll(sel).forEach(function(r){ var hit=(r.dataset.domain||r.textContent).toLowerCase().indexOf(q)>=0; r.hidden=!hit; if(hit) shown++; });
  var none=document.getElementById(e.target.getAttribute('aria-describedby')); if(none) none.hidden=shown>0;
});

// Toast system: also shown for ?output= flash redirects, then URL is cleaned.
function toast(msg, kind){
  var c=document.getElementById('toasts'); if(!c) return;
  var el=document.createElement('div');
  el.className='toast '+(kind||'info');
  var dot=document.createElement('span'); dot.className='dot';
  var body=document.createElement('div'); body.className='msg'; body.textContent=msg;
  var x=document.createElement('button'); x.className='x'; x.type='button'; x.innerHTML='&times;';
  x.addEventListener('click',function(){ dismiss(el); });
  el.appendChild(dot); el.appendChild(body); el.appendChild(x);
  c.appendChild(el);
  requestAnimationFrame(function(){ el.classList.add('show'); });
  // Errors stay until they are closed, so the reason can be read.
  if(kind!=='bad') setTimeout(function(){ dismiss(el); }, 6000);
}
function dismiss(el){ if(!el) return; el.classList.remove('show'); setTimeout(function(){ if(el.parentNode){ el.parentNode.removeChild(el); } }, 280); }
var hqBad=/fail|invalid|error|cannot|could not|unable|denied|kept:|unknown|incorrect|do not match|not (found|installed|changed|switched|blocked|on this server|managed)|at least \d|^enter |first\.$/i;
(function(){
  try{
    var p=new URLSearchParams(location.search);
    var out=p.get('output');
    if(out){
      var kind=hqBad.test(out)?'bad':'ok';
      toast(out, kind);
      p.delete('output');
      var q=p.toString();
      history.replaceState({}, '', location.pathname + (q?'?'+q:''));
    }
  }catch(e){}
})();
// The question "Why?" behind a short notice.
function toggleWhy(b){ var t=b.nextElementSibling; t.hidden=!t.hidden; b.setAttribute('aria-expanded',!t.hidden); }
// Copying. Without HTTPS the browser has no clipboard for pages, so the old way helps.
function hqCopy(text,done){
  function old(){
    var t=document.createElement('textarea'); t.value=text; t.style.position='fixed'; t.style.opacity='0'; document.body.appendChild(t); t.select();
    var ok=false; try{ ok=document.execCommand('copy'); }catch(e){}
    t.remove(); if(ok) done(); else toast('Your browser did not allow copying. Mark the text and press Ctrl C.','bad');
  }
  if(navigator.clipboard&&window.isSecureContext) navigator.clipboard.writeText(text).then(done,old); else old();
}
function copyText(text,b){
  hqCopy(text,function(){
    b.classList.add('done'); b.innerHTML='<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>'; b.focus({preventScroll:true});
    clearTimeout(b.hqT); b.hqT=setTimeout(function(){ b.classList.remove('done'); b.innerHTML='<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>'; },1600);
  });
}
// The bell: what happened lately. A dot means that something failed, or that
// something happened by itself, since the list was open last.
(function(){
  var bell=document.getElementById('bell'); if(!bell) return;
  var dot=bell.querySelector('.dot'), box=document.getElementById('bell-list'), KEY='hostq-bell', ASKED='hostq-bell-asked';
  function get(s,k){ try{ return s.getItem(k); }catch(e){ return null; } }
  function ago(t,now){ var s=now-t; if(s<60) return 'just now'; if(s<3600) return Math.floor(s/60)+' min ago'; if(s<86400) return Math.floor(s/3600)+' h ago';
    return new Date(t*1000).toLocaleDateString('en',{day:'numeric',month:'short'}); }
  function load(done){
    fetch('/api/activity',{credentials:'same-origin'}).then(function(r){ if(!r.ok||r.redirected) throw 0; return r.json(); }).then(function(d){
      var seen=get(localStorage,KEY); if(seen===null){ seen=d.now; remember(KEY,seen); }
      dot.hidden=!d.list.some(function(e){ return e.news&&e.t>+seen; });
      try{ sessionStorage.setItem(ASKED,dot.hidden?Date.now():0); }catch(e){}
      if(done) done(d,+seen);
    }).catch(function(){ if(done) box.innerHTML='<p class="muted">The list could not be loaded.</p>'; });
  }
  bell.addEventListener('toggle',function(){
    if(!bell.open) return;
    load(function(d,seen){
      box.textContent='';
      if(!d.list.length){ var p=document.createElement('p'); p.className='muted'; p.textContent='Nothing has happened yet.'; box.appendChild(p); }
      d.list.forEach(function(e){
        var r=document.createElement('div'); r.className='bell-row'+(e.bad?' bad':'')+(e.news&&e.t>seen?' new':'');
        var t=document.createElement('div'), b=document.createElement('span'), w=document.createElement('time'); b.textContent=e.text; t.appendChild(b);
        if(e.about){ var s=document.createElement('small'); s.textContent=e.about; t.appendChild(s); }
        w.textContent=ago(e.t,d.now); w.title=new Date(e.t*1000).toLocaleString(); r.appendChild(t); r.appendChild(w); box.appendChild(r);
      });
      remember(KEY,d.now); dot.hidden=true; try{ sessionStorage.setItem(ASKED,Date.now()); }catch(e){}
    });
  });
  if(Date.now()-(+get(sessionStorage,ASKED)||0)>120000) load();
})();
// Ask before anything destructive, inside the page. Resolves to true or false.
// word is what somebody has to type first, for things that cannot be undone.
function hqConfirm(question,go,danger,word){
  return new Promise(function(done){
    var yes=document.getElementById('hq-cyes'), no=document.getElementById('hq-cno'), bg=document.getElementById('hq-confirm');
    // The first sentence is the question, the rest explains it.
    var m=/^(.+?[?.!])\s+([\s\S]+)$/.exec(question);
    document.getElementById('hq-ct').textContent=m?m[1]:question;
    document.getElementById('hq-cm').textContent=m?m[2]:''; 
    yes.textContent=go||'Continue'; yes.className='btn '+(danger?'danger solid':'primary');
    var box=document.getElementById('hq-ctype'), typed=document.getElementById('hq-cword');
    var right=function(){ return !word||typed.value.trim().toLowerCase()===word.toLowerCase(); };
    box.hidden=!word; typed.value=''; document.getElementById('hq-cname').textContent=word||''; yes.disabled=!right();
    typed.oninput=function(){ yes.disabled=!right(); };
    typed.onkeydown=function(e){ if(e.key==='Enter'){ e.preventDefault(); if(right()) yes.click(); } };
    var answer=false;
    yes.onclick=function(){ if(!right()) return; answer=true; closeModal('hq-confirm'); };
    no.onclick=function(){ closeModal('hq-confirm'); };
    bg.hqClosed=function(){ bg.hqClosed=null; done(answer); };
    openModal('hq-confirm'); (word?typed:no).focus();
  });
}
document.addEventListener('submit',function(e){
  var f=e.target, b=e.submitter, m=(b&&b.getAttribute('data-confirm'))||f.getAttribute('data-confirm');
  if(!m) return;
  if(f.hqSure){ f.hqSure=false; return; }
  e.preventDefault();
  var word=f.getAttribute('data-type-name');
  var label=b?(b.textContent.trim()||b.getAttribute('aria-label')||b.title):'';
  hqConfirm(m,label||'Continue',b&&b.classList.contains('danger'),word).then(function(ok){
    if(!ok) return;
    if(word&&f.elements.typed) f.elements.typed.value=document.getElementById('hq-cword').value;
    f.hqSure=true; if(b) f.requestSubmit(b); else f.requestSubmit();
  });
});
// Side panels and dialogs. Ones marked "persistent" survive a click outside
// and Escape, so an upload in progress cannot be hidden by accident.
var hqLast=[];
// Buttons name what they do in data-click; the browser refuses code in the page.
// This runs first, before a menu that the button is in closes itself.
var hqActions={};
['click','change'].forEach(function(kind){
  document.addEventListener(kind,function(e){
    var el=e.target.closest&&e.target.closest('[data-'+kind+']'); if(!el||el.disabled) return;
    var name=el.dataset[kind], fn=hqActions[name]||window[name], args=[];
    if(typeof fn!=='function') return;
    if(el.dataset.arg!==undefined) args.push(el.dataset.arg);
    if(el.dataset.self!==undefined) args.push(el);
    if(el.dataset.stop!==undefined) e.preventDefault();
    fn.apply(null,args);
  },true);
});
function openModal(id){
  var el=document.getElementById(id); if(!el||el.classList.contains('show')) return;
  hqLast.push(document.activeElement); el.classList.add('show');
  var first=el.querySelector('input:not([type=hidden]):not([readonly]),select,textarea'); if(first) first.focus();
}
function closeModal(id){
  var el=document.getElementById(id); if(!el||!el.classList.contains('show')) return;
  el.classList.remove('show');
  var back=hqLast.pop(); if(back&&back.isConnected&&back.focus) back.focus();
  if(el.hqClosed) el.hqClosed();
}
function topModal(){ var l=Array.prototype.filter.call(document.querySelectorAll('.modal-bg.show'),function(m){ return m.id!=='palette'; }); l.sort(function(a,b){ return a.classList.contains('mid')-b.classList.contains('mid'); }); return l[l.length-1]; }
function hqPrepare(root){
// The first notices are shown, and red ones always. The others wait behind one line.
root.querySelectorAll('.notices').forEach(function(box){
  var later=Array.prototype.filter.call(box.children,function(n,i){ return i>1&&!n.classList.contains('bad'); });
  if(later.length<2) return;
  later.forEach(function(n){ n.classList.add('later'); });
  var b=document.createElement('button'); b.type='button'; b.className='more'; b.textContent=later.length+' more notices';
  b.addEventListener('click',function(){ box.classList.add('all'); b.remove(); }); box.appendChild(b);
});
root.querySelectorAll('.modal-bg').forEach(function(bg){
  var m=bg.querySelector('.modal'); if(!m.getAttribute('role')) m.setAttribute('role','dialog'); m.setAttribute('aria-modal','true');
  if(bg.classList.contains('persistent')||bg.id==='palette'||bg.id==='hq-confirm') return;
  var h=m.querySelector('h3'); if(h){ h.id=h.id||bg.id+'-t'; m.setAttribute('aria-labelledby',h.id); }
  var x=document.createElement('button'); x.type='button'; x.className='close'; x.setAttribute('aria-label','Close'); x.innerHTML='<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
  x.addEventListener('click',function(){ closeModal(bg.id); }); m.appendChild(x);
});
// Sliders: What's new and Security setup. Arrow keys and swiping work too.
root.querySelectorAll('[data-slides]').forEach(function(box){
  var s=Array.prototype.slice.call(box.querySelectorAll('.slide')), dots=box.querySelector('.sl-dots'), go=box.querySelectorAll('[data-go]');
  var back=box.querySelector('[data-sl="back"]'), next=box.querySelector('[data-sl="next"]'), modal=box.closest('.modal-bg'), at=-1;
  s.forEach(function(x,i){ var d=document.createElement('button'); d.type='button'; d.setAttribute('aria-label',(i+1)+' of '+s.length+': '+x.querySelector('h3').textContent); d.addEventListener('click',function(){ show(i); }); dots.appendChild(d); });
  function show(n){
    if(n<0||n>=s.length||n===at) return; at=n;
    var last=n===s.length-1;
    s.forEach(function(x,i){ x.classList.toggle('on',i===n); x.classList.toggle('past',i<n); if(i===n) x.removeAttribute('aria-hidden'); else x.setAttribute('aria-hidden','true'); });
    [dots.children,go].forEach(function(list){ Array.prototype.forEach.call(list,function(b,i){ if(i===n) b.setAttribute('aria-current','step'); else b.removeAttribute('aria-current'); }); });
    back.disabled=n===0; next.disabled=last&&!modal; next.textContent=last&&modal?'Close':'Next';
  }
  back.addEventListener('click',function(){ show(at-1); });
  next.addEventListener('click',function(){ if(at===s.length-1){ if(modal) closeModal(modal.id); } else show(at+1); });
  Array.prototype.forEach.call(go,function(b,i){ b.addEventListener('click',function(){ show(i); }); });
  (modal||box).addEventListener('keydown',function(e){ if(e.key==='ArrowRight') show(at+1); else if(e.key==='ArrowLeft') show(at-1); });
  var t=null, track=box.querySelector('.sl-track');
  track.addEventListener('touchstart',function(e){ t=e.changedTouches[0]; },{passive:true});
  track.addEventListener('touchend',function(e){ if(!t) return; var c=e.changedTouches[0], x=c.clientX-t.clientX; if(Math.abs(x)>50&&Math.abs(x)>2*Math.abs(c.clientY-t.clientY)) show(at+(x<0?1:-1)); t=null; },{passive:true});
  show(+box.dataset.slides||0);
  if(modal){
    // Closing them, or following a link in them, means that they were seen.
    var seen=function(){ fetch('/news',{method:'POST',keepalive:true}); if(location.search) history.replaceState(null,'','/'); };
    modal.hqClosed=seen; track.addEventListener('click',function(e){ if(e.target.closest('a')) seen(); });
    next.focus({preventScroll:true});
  }
});
}
hqPrepare(document);
document.addEventListener('mousedown',function(e){
  var c=e.target.classList; if(!c||!c.contains('modal-bg')||c.contains('persistent')) return;
  if(e.target.id==='palette') closePalette(); else closeModal(e.target.id);
});
document.addEventListener('keydown',function(e){
  var m=topModal(); if(!m) return;
  if(e.key==='Escape'){ if(!m.classList.contains('persistent')) closeModal(m.id); return; }
  if(e.key!=='Tab') return;
  var f=Array.prototype.filter.call(m.querySelectorAll('a[href],button,input,select,textarea'),function(x){ return !x.disabled&&x.offsetParent!==null&&getComputedStyle(x).visibility!=='hidden'; });
  if(!f.length) return;
  var a=document.activeElement;
  if(!m.contains(a)||(!e.shiftKey&&a===f[f.length-1])){ e.preventDefault(); f[0].focus(); }
  else if(e.shiftKey&&a===f[0]){ e.preventDefault(); f[f.length-1].focus(); }
});

// Keep the clicked button loading until the server has really finished. The
// form is sent as a job (see jobs.go), so no proxy timeout can cut it off and
// the user may leave the page or reload it meanwhile.
(function(){
  var KEY='hostq-jobs', dock=null, live={};
  function load(){ try{ return JSON.parse(sessionStorage.getItem(KEY))||[]; }catch(e){ return []; } }
  function save(l){ try{ sessionStorage.setItem(KEY,JSON.stringify(l)); }catch(e){} }
  function forget(id){ save(load().filter(function(j){ return j.id!==id; })); }
  function here(){ return location.pathname+location.search; }
  function el(tag,cls,parent,text){ var e=document.createElement(tag); if(cls) e.className=cls; if(text) e.textContent=text; if(parent) parent.appendChild(e); return e; }
  function buttons(f){ return Array.prototype.filter.call(f.elements,function(x){ return x.type==='submit'; }); }

  function mark(f,b){
    f.dataset.running='1';
    buttons(f).forEach(function(x){ x.dataset.was=x.disabled?'1':''; x.disabled=true; });
    if(!b) return;
    b.classList.add('busy'); b.setAttribute('aria-busy','true');
    if(b.classList.contains('sw')){ flip(b); return; }
    b.hostqHTML=b.innerHTML;
    b.textContent=f.dataset.busy||b.textContent.trim();
  }
  // A switch moves at once, and back again if it did not work.
  function flip(b){ b.setAttribute('aria-checked',b.getAttribute('aria-checked')!=='true'); }
  function unmark(f){
    if(!f) return;
    delete f.dataset.running;
    buttons(f).forEach(function(x){ x.disabled=x.dataset.was==='1'; if(x.hostqHTML!==undefined){ x.innerHTML=x.hostqHTML; delete x.hostqHTML; } else if(x.classList.contains('sw')&&x.classList.contains('busy')) flip(x); x.classList.remove('busy'); x.removeAttribute('aria-busy'); });
  }

  function card(job){
    if(!dock){ dock=el('div','jobdock',document.body); }
    var c=el('div','jobcard',dock); c.setAttribute('role','status');
    el('span','ring',c); var t=el('div','grow',c); el('b','',t,job.label);
    var hint=el('div','hint',t,job.hint||'You can leave this page. It keeps running.');
    var time=el('span','time',c); time.setAttribute('aria-hidden','true');
    function tick(){ var s=Math.max(0,Math.round((Date.now()-job.t)/1000)); time.textContent=Math.floor(s/60)+':'+('0'+s%60).slice(-2); }
    tick(); var iv=setInterval(tick,1000);
    return {
      close:function(){ clearInterval(iv); c.remove(); },
      end:function(failed,text,open){
        clearInterval(iv); time.remove(); c.classList.add(failed?'bad':'ok'); hint.textContent=text;
        if(open){ var v=el('button','btn mini',c,failed?'See why':'View'); v.type='button'; v.addEventListener('click',open); }
        var x=el('button','x',c,'×'); x.type='button'; x.setAttribute('aria-label','Dismiss'); x.addEventListener('click',function(){ c.remove(); });
      }
    };
  }
  // The answer to a form is nearly always the page that is open already. Then only
  // what changed on it is replaced, so it does not jump, blink or lose its place.
  function samePage(u){
    if(u.origin!==location.origin||u.pathname!==location.pathname) return false;
    var a=new URLSearchParams(location.search);
    return ['domain','site','tab','part','path','v'].every(function(k){ var x=a.get(k)||'', y=u.searchParams.get(k)||''; return x===y||(k==='tab'&&(x||'overview')===(y||'overview')); });
  }
  function show(reply,action,form){
    if(reply.location){
      var u=new URL(reply.location,location.href);
      if(!form||!samePage(u)){ hqGo(reply.location); return; }
      fetch(u.href,{credentials:'same-origin',cache:'no-store'}).then(function(r){
        if(!r.ok||r.redirected) throw 0;
        return r.text();
      }).then(function(html){
        // The page is not asked for twice: it may hold a password that is shown once.
        if(!hqSwap(html,u,{stay:true})) show({html:html},u.pathname+u.search);
      }).catch(function(){ demoGo(reply.location); });
      return;
    }
    if(action) history.replaceState(null,'',action);
    // The rules of this page stay in force, so the new page takes over its number.
    var html=reply.html, n=/<script nonce="([\w-]+)"/.exec(html);
    if(n) html=html.split(n[1]).join(hqNonce);
    document.open(); document.write(html); document.close();
  }
  // follow polls until the job is done. The form is gone when the user has moved on.
  function follow(job,form,ui){
    var misses=0, me=live[job.id]={form:form};
    function still(){ return me.form&&me.form.isConnected?me.form:null; }
    function stop(msg){ forget(job.id); delete live[job.id]; unmark(still()); ui.end(true,msg); }
    function poll(){
      fetch('/api/job?id='+encodeURIComponent(job.id),{credentials:'same-origin',cache:'no-store'}).then(function(r){
        if(r.redirected){ stop('You were signed out. The job keeps running; sign in to see the result.'); return; }
        if(r.status===404){ stop('The panel restarted while this was running. Check whether it finished before trying again.'); return; }
        if(!r.ok) throw new Error();
        return r.json().then(function(d){ misses=0; if(d.done) done(d); else setTimeout(poll,1500); });
      }).catch(function(){ if(++misses>60) stop('Lost contact with the panel. Reload the page to check the result.'); else setTimeout(poll,2000); });
    }
    function done(d){
      forget(job.id); delete live[job.id];
      var form=still();
      if(d.error){ unmark(form); ui.end(true,d.error); return; }
      if(form){ ui.close(); show(d,job.action,form); return; }
      ui.end(d.failed,d.failed?'This did not work.':'Finished.',function(){ show(d,job.action); });
    }
    poll();
  }

  document.addEventListener('submit',function(e){
    if(e.defaultPrevented) return;
    var f=e.target, b=e.submitter||buttons(f)[0];
    if((f.getAttribute('method')||'').toLowerCase()!=='post') return;
    if(f.dataset.running){ e.preventDefault(); return; }
    if((f.getAttribute('enctype')||'').indexOf('multipart')===0||f.getAttribute('target')){ return; }
    e.preventDefault();
    var body=new URLSearchParams(new FormData(f)); if(b&&b.name) body.append(b.name,b.value);
    var action=f.getAttribute('action')||here(), text=b?(b.textContent.trim()||b.getAttribute('aria-label')||'Working'):'Working', dom=body.get('domain');
    var job={label:text+(dom?' · '+dom:''),hint:f.dataset.hint||'',action:action,t:Date.now(),page:here(),form:Array.prototype.indexOf.call(document.forms,f),btn:buttons(f).indexOf(b)};
    mark(f,b);
    fetch(action,{method:'POST',body:body,credentials:'same-origin',headers:{'X-HostQ-Job':'1'}}).then(function(r){
      if(r.redirected){ demoGo('/login'); return; }
      if(!r.ok) return r.text().then(function(t){ throw new Error(t.trim()||'The panel answered with an error ('+r.status+').'); });
      return r.json().then(function(d){
        if(d.done){ if(d.error) throw new Error(d.error); if(f.isConnected) show(d,action,f); else card(job).end(d.failed,d.failed?'This did not work.':'Finished.',function(){ show(d,action); }); return; }
        job.id=d.id; save(load().concat(job)); follow(job,f,card(job));
      });
    }).catch(function(err){ unmark(f); toast(err instanceof TypeError?'Could not reach the panel. Check your connection, then check whether it finished before trying again.':err.message,'bad'); });
  });

  // On every page that opens: a job that was started here keeps its button busy.
  window.hqJobs=function(){
    load().forEach(function(job){
      var f=job.page===here()?document.forms[job.form]:null, on=live[job.id];
      if(f&&!f.dataset.running&&!(on&&on.form===f)) mark(f,buttons(f)[job.btn]);
      if(on){ if(f) on.form=f; } else follow(job,f,card(job));
    });
  };
  hqJobs();
  window.addEventListener('pageshow',function(e){ if(e.persisted) Array.prototype.forEach.call(document.forms,unmark); });
})();

// Going from page to page without loading everything again: the next page is fetched,
// and only what differs is replaced. The menu and the bar at the top stay where they
// are. Every link still works without this, and whatever is not a page of the panel
// (downloads, phpMyAdmin, signing out) is left to the browser.
var hqNonce=document.currentScript.nonce, hqBar=null, hqAsk=null, hqAt=location.pathname+location.search;
var hqPages=/^\/(sites(\/add)?|move|site|backups|files|file-edit|databases|wordpress|php|ssl|cron|services|customers|account|audit|attacks|redis|monitoring|server-doctor|alerts|performance|firewall|backup-storage|security-updates|security-setup|support|updates)?$/;

function hqMine(u){ return u.origin===location.origin&&hqPages.test(u.pathname)&&!u.searchParams.has('download'); }

// hqSwap puts the page html in place of the open one. It returns false when that is
// not possible, for example because hostQ was updated in between.
// o.stay: this is the same page again, so keep the place and the focus.
function hqSwap(html,u,o){
  var d=new DOMParser().parseFromString(html,'text/html'), now=document.querySelector('.content'), next=d.querySelector('.content');
  function shared(doc){ var s=doc.querySelector('script[src^="/assets/"]'), c=doc.querySelector('link[href^="/assets/"]'); return (s&&s.getAttribute('src'))+(c&&c.getAttribute('href')); }
  if(!now||!next||shared(d)!==shared(document)) return false;
  hqOut.splice(0).forEach(function(f){ try{ f(); }catch(e){} });
  var list=function(){ return Array.prototype.slice.call(document.querySelectorAll('.content button,.content input,.content select')); };
  var at=o.stay?list().indexOf(document.activeElement):-1;
  hqLast=[]; closePalette(); document.querySelectorAll('.menu[open]').forEach(function(m){ m.open=false; });
  now.replaceWith(document.adoptNode(next));
  var side=document.querySelector('.side-scroll'), side2=d.querySelector('.side-scroll'); if(side&&side2) side.innerHTML=side2.innerHTML;
  document.querySelectorAll('[data-part]').forEach(function(e){ var n=d.querySelector('[data-part="'+e.dataset.part+'"]'); if(n) e.innerHTML=n.innerHTML; });
  paletteItems=[];
  if(d.body.dataset.site) document.body.dataset.site=d.body.dataset.site; else delete document.body.dataset.site;
  document.title=d.title;
  var out=u.searchParams.get('output'); u.searchParams.delete('output');
  history[o.push?'pushState':'replaceState']({},'',u.pathname+u.search+u.hash);
  hqAt=location.pathname+location.search;
  // The browser does not run scripts that arrive this way, so they are made anew.
  next.querySelectorAll('script').forEach(function(s){ var n=document.createElement('script'); n.nonce=hqNonce; n.textContent=s.textContent; s.replaceWith(n); });
  hqPrepare(next); hqLastSite(); hqJobs(); hqHealth(0);
  if(out) toast(out,hqBad.test(out)?'bad':'ok');
  if(o.stay){ var f=at<0?null:list()[at]; if(f) f.focus({preventScroll:true}); return true; }
  var keep=null; try{ keep=sessionStorage.getItem('hostq-menu'); sessionStorage.removeItem('hostq-menu'); }catch(e){}
  if(!keep) delete document.documentElement.dataset.drawer;
  var to=u.hash&&document.getElementById(u.hash.slice(1));
  if(to) to.scrollIntoView(); else window.scrollTo(0,o.y||0);
  // A page can choose the field to start in. Otherwise screen readers start at its top.
  var first=next.querySelector('[autofocus]'); if(!next.contains(document.activeElement)) (first||next).focus({preventScroll:true});
  return true;
}

// hqGo opens a page of the panel. o.back: the browser has changed the address already.
// o.quiet: look at the same page again without a word.
function hqGo(href,o){
  o=o||{};
  var u=new URL(href,location.href);
  if(hqFull||!hqMine(u)){ if(o.back) location.reload(); else demoGo(u.href); return; }
  if(hqAsk) hqAsk.abort();
  var ask=hqAsk=new AbortController(), wait=o.quiet?0:setTimeout(function(){ hqBusy(true); },150);
  function full(){ if(o.back) location.reload(); else demoGo(u.href); }
  fetch(u.href,{credentials:'same-origin',cache:'no-store',signal:ask.signal}).then(function(r){
    var to=new URL(r.url||u.href); if(!to.hash) to.hash=u.hash;
    if(!r.ok||!hqMine(to)||(r.headers.get('Content-Type')||'').indexOf('text/html')!==0) throw 0;
    return r.text().then(function(html){
      if(ask!==hqAsk) return;
      var again=hqAt===to.pathname+to.search;
      function put(){ if(!hqSwap(html,to,{push:!o.back&&!again,y:o.y,stay:o.quiet})) full(); }
      if(document.startViewTransition&&!o.quiet&&!document.hidden&&!matchMedia('(prefers-reduced-motion:reduce)').matches) document.startViewTransition(put).ready.catch(function(){}); else put(); // a second click ends the first change early
    });
  }).catch(function(e){ if(ask===hqAsk&&!ask.signal.aborted) full(); }).then(function(){ clearTimeout(wait); if(ask===hqAsk) hqBusy(false); });
}
// A thin line at the top, only when the server needs a moment.
function hqBusy(on){
  if(!hqBar){ if(!on) return; hqBar=document.createElement('div'); hqBar.className='going'; document.body.appendChild(hqBar); }
  hqBar.classList.toggle('on',on);
}

document.addEventListener('click',function(e){
  if(e.defaultPrevented||e.button||e.ctrlKey||e.metaKey||e.shiftKey||e.altKey) return;
  var a=e.target.closest('a[href]'); if(!a||a.target||a.hasAttribute('download')) return;
  var u=new URL(a.href,location.href);
  if(!hqMine(u)||hqFull) return;
  if(u.hash&&u.pathname+u.search===hqAt) return; // a place on this page
  e.preventDefault(); hqGo(u.href);
});
// Searches and filters are forms that only ask for a page.
document.addEventListener('submit',function(e){
  var f=e.target; if(e.defaultPrevented||f.method!=='get'||f.target) return;
  var u=new URL(f.getAttribute('action')||location.pathname,location.href), q=new URLSearchParams(new FormData(f));
  if(e.submitter&&e.submitter.name) q.append(e.submitter.name,e.submitter.value);
  u.search=q.toString(); if(!hqMine(u)||hqFull) return;
  e.preventDefault(); hqGo(u.href);
});
window.addEventListener('popstate',function(e){
  if(location.pathname+location.search===hqAt) return; // only the place on the page changed
  hqGo(location.href,{back:true,y:e.state&&e.state.y});
});
// Remember how far down a page was, for the way back.
(function(){ var t; window.addEventListener('scroll',function(){ clearTimeout(t); t=setTimeout(function(){ if(location.pathname+location.search===hqAt) history.replaceState({y:window.scrollY},''); },150); },{passive:true}); })();

// WordPress needs a few seconds to tell its updates, so the health box asks again.
function hqHealth(n){
  if(!document.querySelector('.health[data-wait]')||n>5) return;
  var t=setTimeout(function(){
    fetch(location.href,{credentials:'same-origin',cache:'no-store'}).then(function(r){ if(!r.ok||r.redirected) throw 0; return r.text(); }).then(function(html){
      var now=document.querySelector('.health[data-wait]'), next=new DOMParser().parseFromString(html,'text/html').querySelector('.health');
      if(t===-1||!now||!next) return;
      now.replaceWith(document.adoptNode(next)); hqHealth(n+1);
    }).catch(function(){});
  },3000);
  hqLeave(function(){ clearTimeout(t); t=-1; });
}
hqHealth(0);

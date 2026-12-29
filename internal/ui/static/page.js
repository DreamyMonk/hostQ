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
    b.classList.add('done'); b.innerHTML='{{icon "check"}}'; b.focus({preventScroll:true});
    clearTimeout(b.hqT); b.hqT=setTimeout(function(){ b.classList.remove('done'); b.innerHTML='{{icon "copy"}}'; },1600);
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
  var x=document.createElement('button'); x.type='button'; x.className='close'; x.setAttribute('aria-label','Close'); x.innerHTML='{{icon "x"}}';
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

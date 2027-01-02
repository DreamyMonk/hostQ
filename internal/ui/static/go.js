// Going from page to page without loading everything again: the next page is fetched,
// and only what differs is replaced. The menu and the bar at the top stay where they
// are. Every link still works without this, and whatever is not a page of the panel
// (downloads, phpMyAdmin, signing out) is left to the browser.
var hqNonce=document.currentScript.nonce, hqBar=null, hqAsk=null, hqAt=location.pathname+location.search;
var hqPages=/^\/(sites(\/add)?|move|site|backups|files|file-edit|databases|wordpress|php|ssl|cron|services|customers|account|audit|attacks|redis|monitoring|server-doctor|alerts|performance|firewall|backup-storage|security-updates|security-setup|export|support|updates)?$/;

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
  if(hqFull||!hqMine(u)){ if(o.back) location.reload(); else location.assign(u.href); return; }
  if(hqAsk) hqAsk.abort();
  var ask=hqAsk=new AbortController(), wait=o.quiet?0:setTimeout(function(){ hqBusy(true); },150);
  function full(){ if(o.back) location.reload(); else location.assign(u.href); }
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

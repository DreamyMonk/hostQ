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
      }).catch(function(){ location.assign(reply.location); });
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
      if(r.redirected){ location.assign('/login'); return; }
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

package panel

// feedbackTemplates holds the login page, the SSL panel and the script that
// keeps a button in its loading state until the server has finished. It is
// parsed together with layoutTemplate.
const feedbackTemplates = `
{{define "lghost"}}{{if .Host}}<p class="lg-host">to the server <b class="mono">{{.Host}}</b></p>{{end}}{{end}}

{{define "login"}}
<script>document.documentElement.dataset.theme=localStorage.getItem('hostq-theme')||(matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light');</script>
<div class="lg-page">
  <section class="lg-side">
    {{template "logoart"}}
  </section>
  <main class="lg-main">
    {{if .Step}}<form method="post" action="/login" class="lg-form">
      <h1>Type your code</h1>{{template "lghost" .}}
      {{if .Error}}<div class="pk-alert bad" role="alert">{{icon "alert"}}<div class="grow">{{.Error}}</div></div>{{end}}
      <div class="field"><label for="lg-code">Six digits from your authenticator app</label><input class="input mono" id="lg-code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required autofocus></div>
      <button class="btn primary" type="submit">Sign in</button>
      <details><summary>Lost your phone?</summary>{{if .Customer}}<p>Ask your hosting provider. They can turn two-step login off for you.</p>{{else}}<p>Run this on the server over SSH. It turns two-step login off.</p><code class="mono">sudo hostq 2fa-off</code>{{end}}</details>
      <p><a href="/login">Use another account</a></p>
    </form>{{else}}<form method="post" action="/login" class="lg-form" id="lg-form">
      <h1>Sign in</h1>{{template "lghost" .}}
      {{if .Error}}<div class="pk-alert bad" role="alert">{{icon "alert"}}<div class="grow">{{.Error}}</div></div>{{end}}
      <div class="pk-alert warn" id="lg-plain" hidden>{{icon "alert"}}<div class="grow"><b>This connection is not encrypted.</b> Your password could be read on the way. Open the panel with https:// instead.</div></div>
      <div class="field"><label for="lg-user">Username</label><input class="input" id="lg-user" name="username" value="{{.Username}}" autocomplete="username" autocapitalize="none" spellcheck="false" required {{if not .Username}}autofocus{{end}}></div>
      <div class="field"><label for="lg-pass">Password</label>
        <div class="lg-pass"><input class="input" id="lg-pass" type="password" name="password" autocomplete="current-password" required {{if .Username}}autofocus{{end}}><button type="button" id="lg-show" aria-pressed="false" aria-label="Show password">Show</button></div>
        <span class="lg-caps" id="lg-caps" hidden>Caps Lock is on</span>
      </div>
      <button class="btn primary" type="submit" id="lg-go">Sign in</button>
      <details><summary>Forgot your password?</summary><p>Run this on the server over SSH. It prints a new password.</p><code class="mono">sudo hostq reset-password</code></details>
    </form>{{end}}
  </main>
</div>
{{if not .Step}}<script>
(function(){
  var f=document.getElementById('lg-form'), p=document.getElementById('lg-pass'), s=document.getElementById('lg-show'), g=document.getElementById('lg-go'), c=document.getElementById('lg-caps');
  s.addEventListener('click',function(){ var on=p.type==='password'; p.type=on?'text':'password'; s.textContent=on?'Hide':'Show'; s.setAttribute('aria-pressed',on); s.setAttribute('aria-label',on?'Hide password':'Show password'); p.focus(); });
  if(location.protocol==='http:'&&!/^(localhost|127\.|\[::1\])/.test(location.hostname)) document.getElementById('lg-plain').hidden=false;
  p.addEventListener('keyup',function(e){ if(e.getModifierState) c.hidden=!e.getModifierState('CapsLock'); });
  f.addEventListener('submit',function(){ p.type='password'; g.classList.add('busy'); g.textContent='Signing in…'; setTimeout(function(){ g.disabled=true; },0); });
  window.addEventListener('pageshow',function(e){ if(e.persisted){ g.classList.remove('busy'); g.disabled=false; g.textContent='Sign in'; } });
})();
</script>
{{end}}
{{end}}

{{define "sslresult"}}
<div class="pk-alert {{if .OK}}ok{{else}}bad{{end}} ssl-result" role="{{if .OK}}status{{else}}alert{{end}}">{{if .OK}}{{icon "check"}}{{else}}{{icon "alert"}}{{end}}
  <div class="grow">
    <b>{{.Title}}{{if .Domain}} for {{.Domain}}{{end}}</b> <span class="when">{{.Ago}}</span>
    <div>{{.Reason}}</div>
    {{if .Steps}}<ol>{{range .Steps}}<li>{{.}}</li>{{end}}</ol>{{end}}
    {{if .Log}}<details><summary>Technical details</summary><pre class="pk-log">{{.Log}}</pre></details>{{end}}
  </div>
</div>
{{end}}

{{define "sslpanel"}}
{{if .Result}}{{template "sslresult" .Result}}{{end}}
<div class="card">
  <h3>{{icon "shield"}} Install a free certificate</h3>
  <form method="post" action="/ssl" data-busy="Installing SSL…" data-hint="Let's Encrypt is checking the domain. This usually takes less than a minute.">
    {{if .From}}<input type="hidden" name="from" value="{{.From}}">{{end}}
    <div class="row">
      <div class="field"><label for="ssl-domain">Domain</label><input class="input" id="ssl-domain" name="domain" value="{{.Domain}}" placeholder="example.com" autocapitalize="none" spellcheck="false" required {{if .From}}readonly{{end}}></div>
      <div class="field"><label for="ssl-email">Email for expiry warnings{{if not .NeedEmail}} (optional){{end}}</label><input class="input" id="ssl-email" name="email" type="email" placeholder="you@example.com" {{if .NeedEmail}}required{{end}}></div>
    </div>
    <div class="actions"><button class="btn primary" name="action" value="issue">{{icon "shield"}} Install SSL</button></div>
    <p class="muted" style="margin:10px 0 0">The domain must already point to this server, and port 80 must be open. If you use Cloudflare, set the DNS record to grey cloud (DNS only) until the certificate is installed.</p>
  </form>
</div>
<div class="card" style="padding:0;overflow-x:auto">
  <table>
    <thead><tr><th>Certificate</th><th>Expires</th><th>Status</th><th></th></tr></thead>
    <tbody>
      {{$from := .From}}{{range .Certificates}}<tr>
        <td class="mono"><strong>{{.Domain}}</strong></td>
        <td>{{.Expiry}} <span class="muted">({{.Days}} days)</span></td>
        <td>{{if eq .Status "valid"}}<span class="badge ok">{{icon "check"}} valid</span>{{else if eq .Status "expiring"}}<span class="badge warn">{{icon "alert"}} expiring</span>{{else}}<span class="badge bad">{{icon "alert"}} critical</span>{{end}}</td>
        <td style="text-align:right;white-space:nowrap">
          <form method="post" action="/ssl" style="display:inline" data-busy="Renewing…"><input type="hidden" name="domain" value="{{.Domain}}">{{if $from}}<input type="hidden" name="from" value="{{$from}}">{{end}}<button class="btn mini" name="action" value="renew">{{icon "refresh"}} Renew</button></form>
          <form method="post" action="/ssl" style="display:inline" data-busy="Deleting…" data-confirm="Delete the certificate for {{.Domain}}? Visitors using https will see an error until you install a new one."><input type="hidden" name="domain" value="{{.Domain}}">{{if $from}}<input type="hidden" name="from" value="{{$from}}">{{end}}<button class="btn mini danger" name="action" value="delete">{{icon "trash"}} Delete</button></form>
        </td>
      </tr>{{else}}<tr><td class="muted" colspan="4">No certificates yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "ssl"}}
<div class="page-head">
  <div><h1>SSL/TLS Certificates</h1><p>Free certificates from Let's Encrypt. They renew by themselves.</p></div>
  <form method="post" action="/ssl" data-busy="Checking…"><button class="btn" name="action" value="renew">{{icon "refresh"}} Renew all that are due</button></form>
</div>
{{template "sslpanel" (dict "Domain" .Prefill "From" "" "Result" .SSLResult "NeedEmail" .NeedEmail "Certificates" .Certificates)}}
{{end}}

{{define "feedbackscript"}}
<script data-shared>
// Keep the clicked button loading until the server has really finished. The
// form is sent as a job (see jobs.go), so no proxy timeout can cut it off and
// the user may leave the page or reload it meanwhile.
(function(){
  var KEY='hostq-jobs', dock=null, NONCE=document.currentScript.nonce;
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
  function scripts(box){ return Array.prototype.map.call(box.querySelectorAll('script'),function(s){ return s.hasAttribute('data-keep')?s.textContent:null; }); }
  function replacePage(html,u){
    var d=new DOMParser().parseFromString(html,'text/html'), now=document.querySelector('.content'), next=d.querySelector('.content');
    if(!now||!next) return false;
    // Scripts do not run again, so a page with one that did more than define its
    // functions is loaded in full.
    var had=scripts(now); if(had.concat(scripts(next)).indexOf(null)>=0||!scripts(next).every(function(s){ return had.indexOf(s)>=0; })) return false;
    var list=function(){ return Array.prototype.slice.call(document.querySelectorAll('.content button,.content input,.content select')); };
    var at=list().indexOf(document.activeElement);
    hqLast=[]; now.replaceWith(document.adoptNode(next)); hqPrepare(next);
    var side=document.querySelector('.side-scroll'), side2=d.querySelector('.side-scroll'); if(side&&side2) side.innerHTML=side2.innerHTML;
    document.title=d.title;
    var out=u.searchParams.get('output'); u.searchParams.delete('output'); history.replaceState({},'',u.pathname+u.search+u.hash);
    if(out) toast(out,hqBad.test(out)?'bad':'ok');
    var f=at<0?null:list()[at]; if(f) f.focus({preventScroll:true});
    return true;
  }
  function show(reply,action,form){
    if(reply.location){
      var u=new URL(reply.location,location.href);
      if(!form||!samePage(u)){ location.assign(reply.location); return; }
      fetch(u.href,{credentials:'same-origin',cache:'no-store'}).then(function(r){
        if(!r.ok||r.redirected) throw 0;
        return r.text();
      }).then(function(html){
        // The page is not asked for twice: it may hold a password that is shown once.
        if(!replacePage(html,u)) show({html:html},u.pathname+u.search);
      }).catch(function(){ location.assign(reply.location); });
      return;
    }
    if(action) history.replaceState(null,'',action);
    // The rules of this page stay in force, so the new page takes over its number.
    var html=reply.html, n=/<script nonce="([\w-]+)"/.exec(html);
    if(n) html=html.split(n[1]).join(NONCE);
    document.open(); document.write(html); document.close();
  }
  // follow polls until the job is done. form is null when the user has moved on.
  function follow(job,form,ui){
    var misses=0;
    function stop(msg){ forget(job.id); unmark(form); ui.end(true,msg); }
    function poll(){
      fetch('/api/job?id='+encodeURIComponent(job.id),{credentials:'same-origin',cache:'no-store'}).then(function(r){
        if(r.redirected){ stop('You were signed out. The job keeps running; sign in to see the result.'); return; }
        if(r.status===404){ stop('The panel restarted while this was running. Check whether it finished before trying again.'); return; }
        if(!r.ok) throw new Error();
        return r.json().then(function(d){ misses=0; if(d.done) done(d); else setTimeout(poll,1500); });
      }).catch(function(){ if(++misses>60) stop('Lost contact with the panel. Reload the page to check the result.'); else setTimeout(poll,2000); });
    }
    function done(d){
      forget(job.id);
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
        if(d.done){ if(d.error) throw new Error(d.error); show(d,action,f); return; }
        job.id=d.id; save(load().concat(job)); follow(job,f,card(job));
      });
    }).catch(function(err){ unmark(f); toast(err instanceof TypeError?'Could not reach the panel. Check your connection, then check whether it finished before trying again.':err.message,'bad'); });
  });

  load().forEach(function(job){
    var f=job.page===here()?document.forms[job.form]:null;
    if(f) mark(f,buttons(f)[job.btn]);
    follow(job,f,card(job));
  });
  window.addEventListener('pageshow',function(e){ if(e.persisted) Array.prototype.forEach.call(document.forms,unmark); });
})();
</script>
{{end}}
`

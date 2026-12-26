// Stands in for the server in the recorded demo. DEMO holds the recorded
// addresses of the administrator ("") and the customer ("customer/").
(function(){
  var role=/\/customer\/[^\/]*$/.test(location.pathname)?'customer/':'', up=role?'../':'', files=DEMO[role];
  var NOTHING='This is a demo, so nothing was changed.';
  function say(text){ if(window.toast) toast(text,'info'); }
  // The same order of the parts as in the recording.
  function find(address){
    var u=new URL(address,'http://x/'), q=[]; u.searchParams.forEach(function(v,k){ if(k!=='after'&&k!=='output'&&!(k==='tab'&&v==='overview')) q.push([k,v]); });
    q.sort(function(a,b){ return a[0]<b[0]?-1:1; });
    var s=new URLSearchParams(q).toString(), key=u.pathname+(s?'?'+s:'');
    return files[key]?up+files[key]:'';
  }
  window.demoGo=function(address){
    var s=String(address);
    if(/^[\w-]+\.html([?#].*)?$/.test(s)||s.indexOf(location.origin)===0){ location.href=s; return; }
    if(s==='/login'){ location.href=up+'index.html'; return; }
    var f=find(s); if(f) location.href=f; else say('The demo does not hold this page.');
  };
  var real=window.fetch, asked={};
  function answer(o){ return Promise.resolve(new Response(JSON.stringify(o),{headers:{'Content-Type':'application/json'}})); }
  window.fetch=function(address,o){
    var a=typeof address==='string'?address:address.url;
    if(a.charAt(0)!=='/') return real.apply(window,arguments);
    if(o&&o.method==='POST') return answer({done:true,output:NOTHING});
    var f=find(a), logs=a.indexOf('/api/site-logs')===0; if(!f) return Promise.reject(new Error('The demo does not hold this.'));
    return real(f).then(function(r){ return r.json(); }).then(function(d){
      if(d.points){ var late=Math.floor(Date.now()/1000)-d.now; late-=late%(d.step||60); d.now+=late; d.points.forEach(function(p){ p.t+=late; }); }
      if(logs){ if(asked[f]&&a.indexOf('after=-1')<0) d.lines=[]; asked[f]=1; }
      return new Response(JSON.stringify(d),{headers:{'Content-Type':'application/json'}});
    });
  };
  // Before the panel's own code hears of it.
  window.addEventListener('submit',function(e){
    e.preventDefault(); e.stopImmediatePropagation();
    if(document.getElementById('lg-form')){ location.href='home.html'; return; }
    var b=e.submitter;
    if(b&&b.getAttribute('role')==='switch') b.setAttribute('aria-checked',b.getAttribute('aria-checked')!=='true');
    say(NOTHING);
  },true);
  window.addEventListener('click',function(e){
    var a=e.target.closest&&e.target.closest('a'); if(!a) return;
    if(a.dataset.demo){ e.preventDefault(); say('The demo does not hold this page.'); }
    else if(/\.(example|test)(\/|$)/.test(a.host+'/')){ e.preventDefault(); say('This is an example website. It does not exist.'); }
  },true);
  function link(text,href,on){ var a=document.createElement('a'); a.textContent=text; a.href=href; if(on) a.setAttribute('aria-current','true'); return a; }
  document.addEventListener('DOMContentLoaded',function(){
    var bar=document.createElement('div'), t=document.createElement('span'); bar.className='demo-bar';
    var form=document.getElementById('lg-form');
    t.textContent=form?'Demo of hostQ. Sign in as anybody: nothing is checked and nothing is changed.':'Demo: these are recorded pages of the real panel. Nothing is changed.';
    bar.appendChild(t);
    bar.appendChild(link('Administrator',up+'home.html',!form&&!role));
    bar.appendChild(link('Customer',up+'customer/home.html',!!role));
    bar.appendChild(link('Get hostQ','https://github.com/DreamyMonk/hostQ'));
    document.body.appendChild(bar); document.body.classList.add('has-demo');
    if(form){ form.elements.username.value='demo'; form.elements.password.value='demo'; }
  });
})();

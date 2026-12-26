package panel

// monitorTemplates holds the live-log and graph views. It is parsed together
// with layoutTemplate.
const monitorTemplates = `
{{define "ufwcard"}}
<div class="card">
  <div class="toolbar" style="margin:0 0 6px">
    <h2 style="margin:0">Open ports {{if .Installed}}{{if .Active}}<span class="badge ok">{{icon "check"}} firewall on</span>{{else}}<span class="badge bad">{{icon "alert"}} firewall off</span>{{end}}{{end}}</h2>
    {{if not .Installed}}
      <form method="post" action="/firewall"><button class="btn primary" name="action" value="ufw-install">{{icon "download"}} Install firewall</button></form>
    {{else if .Active}}
      <form method="post" action="/firewall" data-confirm="Turn the firewall off? Every port that a service listens on becomes reachable from the internet."><button class="btn danger" name="action" value="ufw-disable">{{icon "x"}} Turn off</button></form>
    {{else}}
      <form method="post" action="/firewall"><button class="btn primary" name="action" value="ufw-enable">{{icon "check"}} Turn on</button></form>
    {{end}}
  </div>
  {{if .Error}}<p class="bad">{{.Error}}</p>{{end}}
  {{if .Installed}}
  <p class="muted" style="margin-top:0">Incoming traffic is blocked unless a rule below allows it. hostQ will not remove the last rule for SSH, your websites or the panel port you are using. Your hosting provider may have its own firewall as well.</p>
  <div style="overflow-x:auto">
  <table>
    <thead><tr><th>Port</th><th>Rule</th><th>From</th><th>Note</th><th></th></tr></thead>
    <tbody>
      {{range .Rules}}<tr>
        <td class="mono">{{.Target}}</td>
        <td>{{if or (eq .Action "allow") (eq .Action "limit")}}<span class="badge ok">{{icon "check"}} {{if eq .Action "limit"}}open, rate limited{{else}}open{{end}}</span>{{else}}<span class="badge bad">{{icon "x"}} blocked</span>{{end}}</td>
        <td class="mono">{{.From}}</td>
        <td class="muted">{{.Comment}}</td>
        <td style="text-align:right"><form method="post" action="/firewall" style="display:inline" data-confirm="Remove the rule for {{.Target}} from {{.From}}?"><input type="hidden" name="rule" value="{{.Raw}}"><button class="btn mini" name="action" value="ufw-delete" aria-label="Remove rule for {{.Target}}">{{icon "trash"}} Remove</button></form></td>
      </tr>{{else}}<tr><td colspan="5" class="muted">No rules yet.</td></tr>{{end}}
    </tbody>
  </table>
  </div>
  <div class="actions" style="margin-top:16px"><button type="button" class="btn primary" data-click="openModal" data-arg="m-port">{{icon "plus"}} Open a port</button><button type="button" class="btn" data-click="openModal" data-arg="m-block">{{icon "x"}} Block an address</button></div>
  <div class="modal-bg" id="m-port"><div class="modal"><h3>Open a port</h3><p class="muted">Lets traffic from the internet reach a service on this server.</p>
    <form method="post" action="/firewall">
      <div class="row">
        <div class="field"><label for="fw-port">Port or range</label><input class="input" id="fw-port" name="port" placeholder="3306 or 6000-6010" required></div>
        <div class="field"><label for="fw-proto">Protocol</label><select class="input" id="fw-proto" name="proto"><option value="tcp">TCP</option><option value="udp">UDP</option></select></div>
      </div>
      <div class="row">
        <div class="field"><label for="fw-from">Only from this IP (optional)</label><input class="input" id="fw-from" name="from" placeholder="Anyone"></div>
        <div class="field"><label for="fw-note">Note (optional)</label><input class="input" id="fw-note" name="comment" maxlength="60"></div>
      </div>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-port">Cancel</button><button class="btn primary" name="action" value="ufw-open">Open port</button></div>
    </form>
  </div></div>
  <div class="modal-bg" id="m-block"><div class="modal"><h3>Block an address</h3><p class="muted">Stops an address from reaching this server at all.</p>
    <form method="post" action="/firewall">
      <div class="field"><label for="fw-ip">IP address or range</label><input class="input" id="fw-ip" name="ip" placeholder="203.0.113.7 or 203.0.113.0/24" required></div>
      <p class="muted" style="margin-top:8px">Blocks every port for that address. This does not stop visitors who come through Cloudflare. Block those on the Web server page of the website.</p>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-block">Cancel</button><button class="btn danger solid" name="action" value="ufw-block">Block address</button></div>
    </form>
  </div></div>
  {{else}}<p class="muted" style="margin:0">The ufw firewall is not installed on this server.</p>{{end}}
</div>
{{end}}

{{define "sitelogs"}}
<div class="card" id="lg" data-domain="{{.Site.Domain}}">
  <div class="toolbar" style="margin:0 0 10px">
    <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center">
      <select class="input" id="lg-kind" aria-label="Log" style="width:auto">
        <option value="access">Access log</option>
        <option value="error">Error log (Nginx and PHP)</option>
        {{if eq .Site.Backend "apache"}}<option value="apache">Apache error log</option>{{end}}
      </select>
      <input class="input" id="lg-filter" placeholder="Filter: IP, path, 404…" aria-label="Filter lines" style="width:220px">
    </div>
    <div style="display:flex;gap:8px;align-items:center">
      <span class="muted" id="lg-state" role="status">Connecting…</span>
      <button class="btn" type="button" id="lg-pause">Pause</button>
      <button class="btn" type="button" id="lg-clear">Clear</button>
    </div>
  </div>
  <div id="lg-out" class="lg-out mono" tabindex="0" aria-label="Log lines"></div>
  <div id="lg-none" hidden>
    <p class="muted">This site has no log of this kind yet. The error log starts once the site's Nginx config is refreshed.</p>
    <form method="post" action="/site-action"><input type="hidden" name="domain" value="{{.Site.Domain}}"><button class="btn primary" name="action" value="refresh-vhost">{{icon "refresh"}} Refresh config</button></form>
  </div>
</div>
<style>
.lg-out{height:min(60vh,560px);overflow:auto;background:var(--surface-2);border:1px solid var(--card-line);border-radius:4px;padding:10px 12px;font-size:12px;line-height:1.6}
.lg-out div{white-space:pre-wrap;overflow-wrap:anywhere;border-left:3px solid transparent;padding-left:8px}
.lg-out .w{border-left-color:var(--warn)}
.lg-out .e{border-left-color:var(--bad);background:rgba(216,69,59,.07)}
</style>
<script>
(function(){
  var MAX=1000, box=document.getElementById('lg'), out=document.getElementById('lg-out'), none=document.getElementById('lg-none');
  var kind=document.getElementById('lg-kind'), filter=document.getElementById('lg-filter'), state=document.getElementById('lg-state');
  var pause=document.getElementById('lg-pause'), after=-1, paused=false, run=0, timer=0;
  function cls(t){
    if(kind.value!=='access') return /\[(error|crit|alert|emerg)\]|:error\]|PHP (Fatal|Parse)/.test(t)?'e':'';
    var m=/" (\d{3}) /.exec(t); return !m?'':m[1].charAt(0)==='5'?'e':m[1].charAt(0)==='4'?'w':'';
  }
  function show(el){ var q=filter.value.toLowerCase(); el.hidden=q!==''&&el.textContent.toLowerCase().indexOf(q)<0; }
  function add(lines){
    var stick=out.scrollHeight-out.scrollTop-out.clientHeight<40, f=document.createDocumentFragment();
    lines.forEach(function(t){ var d=document.createElement('div'); d.textContent=t; d.className=cls(t); show(d); f.appendChild(d); });
    out.appendChild(f);
    while(out.childNodes.length>MAX) out.removeChild(out.firstChild);
    if(stick) out.scrollTop=out.scrollHeight;
  }
  function poll(){
    clearTimeout(timer);
    if(paused||document.hidden){ timer=setTimeout(poll,2000); return; }
    var mine=run;
    fetch('/api/site-logs?domain='+encodeURIComponent(box.dataset.domain)+'&kind='+kind.value+'&after='+after,{credentials:'same-origin'})
      .then(function(r){ if(r.redirected) throw new Error('Signed out. Reload the page.'); if(!r.ok) throw new Error('Could not read the log'); return r.json(); })
      .then(function(d){
        if(mine!==run) return;
        none.hidden=d.exists; out.hidden=!d.exists;
        if(d.exists){ if(after>=0&&d.offset<after) add(['— log rotated —']); after=d.offset; if(d.lines.length) add(d.lines); }
        if(!paused) state.textContent='Live';
      })
      .catch(function(e){ if(mine===run) state.textContent=e.message; })
      .then(function(){ if(mine===run) timer=setTimeout(poll,2000); });
  }
  function restart(){ run++; after=-1; out.textContent=''; poll(); }
  kind.addEventListener('change',restart);
  filter.addEventListener('input',function(){ Array.prototype.forEach.call(out.childNodes,show); });
  pause.addEventListener('click',function(){ paused=!paused; pause.textContent=paused?'Resume':'Pause'; state.textContent=paused?'Paused':'Live'; if(!paused){ run++; poll(); } });
  document.getElementById('lg-clear').addEventListener('click',function(){ out.textContent=''; });
  restart();
})();
</script>
{{end}}

{{define "monitoring"}}
<div class="page-head">
  <div><h1>Monitoring</h1><p>The whole server, recorded every minute.</p></div>
</div>
{{if .NoSwap}}{{template "noswap"}}{{end}}
{{template "graphs" (dict "Domain" "")}}
<div class="grid-2 srv">
  <div class="pk-box"><div class="pk-box-h">Server details</div><div class="pk-box-b"><table class="kv"><tbody>{{range .Machine}}<tr><td>{{.Name}}</td><td>{{.Value}}</td></tr>{{end}}</tbody></table></div></div>
  <div class="pk-box"><div class="pk-box-h">Software</div><div class="pk-box-b"><table class="kv"><tbody>{{range .Software}}<tr><td>{{.Name}}</td><td>{{.Value}}</td></tr>{{end}}</tbody></table></div></div>
</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Website</th><th></th></tr></thead>
    <tbody>{{range .Sites}}<tr><td>{{.Domain}}</td><td style="text-align:right"><a class="btn mini" href="/site?domain={{.Domain}}&tab=usage">{{icon "activity"}} Usage</a> <a class="btn mini" href="/site?domain={{.Domain}}&tab=logs">{{icon "file"}} Live logs</a></td></tr>{{else}}<tr><td class="muted">No websites yet.</td></tr>{{end}}</tbody>
  </table>
</div>
{{end}}

{{define "graphs"}}
<div class="viz{{if .Home}} home{{end}}" id="viz" data-domain="{{.Domain}}"{{if .Home}} data-memory="{{.Memory}}"{{end}}>
  <div class="toolbar">
    {{if .Home}}<span class="muted">Load {{.Load}} on {{.Cores}} core{{if ne .Cores 1}}s{{end}}</span><a href="/monitoring">All graphs</a>{{end}}
    <div class="viz-range" role="group" aria-label="Time range">
      <button class="btn" type="button" data-range="1h" aria-pressed="true">1 hour</button>
      <button class="btn" type="button" data-range="24h" aria-pressed="false">24 hours</button>
      <button class="btn" type="button" data-range="7d" aria-pressed="false">7 days</button>
      {{if not .Home}}<button class="btn" type="button" data-range="30d" aria-pressed="false">30 days</button>{{end}}
    </div>
    <span class="muted" id="viz-state" role="status"{{if .Home}} hidden{{end}}>Loading…</span>
  </div>
  <div class="viz-grid" id="viz-grid"></div>
</div>
<style>
.viz{--s1:#257de0;--s2:#f47230;--grid:var(--card-line)}
[data-theme="dark"] .viz{--s1:#338ced;--s2:#e76624}
.viz-range{display:flex;padding:3px;border-radius:var(--r);background:var(--surface-2);border:1px solid var(--card-line)}
.viz-range .btn{min-height:28px;padding:0 12px;border:0;box-shadow:none;background:none;color:var(--ink-muted);font-size:13px;border-radius:5px}
.viz-range .btn:hover{color:var(--ink)}
.viz-range .btn[aria-pressed="true"]{background:var(--card);color:var(--link);box-shadow:0 1px 2px rgba(18,32,51,.16)}
.viz-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin-bottom:14px}
@media(max-width:900px){.viz-grid{grid-template-columns:minmax(0,1fr)}}
.viz-grid .card{margin:0;position:relative}
.viz-grid h3{margin:0;font-size:13px}
.viz-now{font-size:22px;font-weight:600;line-height:1.3}
.viz-now small{font-size:12px;font-weight:400;color:var(--ink-muted);margin-left:6px}
.viz-key{display:flex;gap:14px;color:var(--ink-muted);font-size:12px}
.viz-key i,.viz-tip i{display:inline-block;width:14px;height:0;border-top:2px solid;margin-right:6px;vertical-align:middle}
.viz svg.plot{display:block;width:100%;height:auto;outline-offset:2px}
.viz .plot text{fill:var(--ink-muted);font-size:11px}
.viz-tip{position:absolute;pointer-events:none;z-index:5;background:var(--card);border:1px solid var(--card-line-2);border-radius:4px;box-shadow:var(--shadow-lg);padding:7px 10px;font-size:12px;white-space:nowrap}
.viz-tip b{font-weight:700;margin-right:6px}
.viz details{margin-top:6px}.viz summary{cursor:pointer;color:var(--ink-muted);font-size:12px}
.viz details div{max-height:220px;overflow:auto}
</style>
<script>
(function(){
  var root=document.getElementById('viz'), grid=document.getElementById('viz-grid'), state=document.getElementById('viz-state');
  var domain=root.dataset.domain, range='1h', last=null, req=0, NS='http://www.w3.org/2000/svg';
  function num(v){ return v>=1e6?(v/1e6).toFixed(1).replace('.0','')+'M':v>=1e4?(v/1e3).toFixed(1).replace('.0','')+'K':(Math.round(v*10)/10).toLocaleString('en-US'); }
  function bytes(v){ var u=['B','KB','MB','GB','TB'],i=0; while(v>=1024&&i<4){v/=1024;i++;} return (v>=100||i===0?Math.round(v):Math.round(v*10)/10)+' '+u[i]; }
  function pct(v){ return Math.round(v)+'%'; }
  function V(i){ return function(p){ return p.v[i]; }; }
  var defs=domain?[
    {t:'Requests',per:true,f:num,s:[['Requests',V(0)]]},
    {t:'Traffic sent',per:true,f:bytes,bin:true,s:[['Traffic',V(1)]]},
    {t:'Failed requests',per:true,f:num,s:[['Not found or refused (4xx)',V(2)],['Server errors (5xx)',V(3)]]},
    {t:'Disk space used',f:bytes,bin:true,s:[['Disk',function(p){ return p.d>0?p.d:null; }]]}
  ]:[
    {t:'Processor',f:pct,max:100,s:[['Processor',V(0)]]},
    {t:'Memory',f:pct,max:100,s:[['Memory',V(1)]]},
    {t:'Load average (1 minute)',f:num,s:[['Load',V(2)]]},
    {t:'Disk',f:pct,max:100,s:[['Disk',V(3)]]}
  ];
  var home=root.classList.contains('home');
  if(home){ defs=defs.slice(0,2); defs[1].sub=root.dataset.memory; }
  function el(tag,attrs,parent,text){ var e=document.createElementNS(NS,tag); for(var k in attrs) e.setAttribute(k,attrs[k]); if(text!==undefined) e.textContent=text; if(parent) parent.appendChild(e); return e; }
  function h(tag,cls,parent,text){ var e=document.createElement(tag); if(cls) e.className=cls; if(text!==undefined) e.textContent=text; if(parent) parent.appendChild(e); return e; }
  function nice(m,bin){
    if(!(m>0)) return bin?1024:4;
    var b=1; if(bin) while(m/b>=1024) b*=1024;
    var x=m/b, p=Math.pow(10,Math.floor(Math.log(x)/Math.LN10)), c=[1,2,4,5,8,10];
    for(var i=0;i<c.length;i++) if(x<=c[i]*p) return Math.max(c[i]*p*b,bin?1:4*(m>=1?1:.25));
    return m;
  }
  function when(t,full){ var d=new Date(t*1000), hm=d.toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'}), dm=d.toLocaleDateString([],{day:'numeric',month:'short'});
    return full?dm+', '+hm:(range==='1h'||range==='24h')?hm:dm; }
  var span={'1h':3600,'24h':86400,'7d':604800,'30d':2592000}, unit={60:'per minute',300:'per 5 minutes',3600:'per hour',14400:'per 4 hours'};
  function draw(def){
    var data=last, c=def.box; c.textContent='';
    h('h3','',c,def.t+(def.per?' '+(unit[data.step]||''):''));
    var pts=data.points.filter(function(p){ return def.s.some(function(s){ return s[1](p)!==null; }); });
    if(!pts.length){ h('p','muted',c,'No data yet. The first points appear a minute or two after the panel starts.'); return; }
    var now=h('div','viz-now',c), lp=pts[pts.length-1];
    now.appendChild(document.createTextNode(def.s.map(function(s){ return def.f(s[1](lp)); }).join(' / ')));
    h('small','',now,def.sub||(home?'':'latest'));
    if(def.s.length>1){ var k=h('div','viz-key',c); def.s.forEach(function(s,i){ var e=h('span','',k); h('i','',e).style.borderColor='var(--s'+(i+1)+')'; e.appendChild(document.createTextNode(s[0])); }); }
    var cs=getComputedStyle(c), W=Math.max(220,c.clientWidth-parseFloat(cs.paddingLeft)-parseFloat(cs.paddingRight)), H=home?128:170, L=home?40:52, R=10, T=10, B=22, t1=data.now, t0=t1-span[range], max=0;
    pts.forEach(function(p){ def.s.forEach(function(s){ max=Math.max(max,s[1](p)||0); }); });
    max=def.max||nice(max,def.bin);
    function X(t){ return L+(Math.max(t0,Math.min(t1,t))-t0)/(t1-t0)*(W-L-R); } function Y(v){ return T+(1-v/max)*(H-T-B); }
    var g=el('svg',{'class':'plot',viewBox:'0 0 '+W+' '+H,role:'img',tabindex:0,'aria-label':def.t+'. Latest: '+now.firstChild.textContent+'. Use the arrow keys to read values.'},c);
    for(var i=0;i<=2;i++){ var v=max*i/2; el('line',{x1:L,x2:W-R,y1:Y(v),y2:Y(v),stroke:'var(--grid)','stroke-width':1},g); el('text',{x:L-8,y:Y(v)+4,'text-anchor':'end'},g,def.f(v)); }
    for(i=0;i<=3;i++){ var t=t0+(t1-t0)*i/3; el('text',{x:X(t),y:H-5,'text-anchor':i===0?'start':i===3?'end':'middle'},g,when(t)); }
    def.s.forEach(function(s,i){
      var runs=[],cur=null,prev=0;
      pts.forEach(function(p){ var v=s[1](p); if(v===null) return; if(!cur||p.t-prev>data.step*2.5){ cur=[]; runs.push(cur); } cur.push([X(p.t),Y(Math.min(v,max))]); prev=p.t; });
      runs.forEach(function(r){
        var d='M'+r.map(function(q){ return q[0].toFixed(1)+' '+q[1].toFixed(1); }).join('L');
        if(def.s.length===1&&r.length>1) el('path',{d:d+'L'+r[r.length-1][0].toFixed(1)+' '+Y(0)+'L'+r[0][0].toFixed(1)+' '+Y(0)+'Z',fill:'var(--s1)','fill-opacity':.1},g);
        if(r.length>1) el('path',{d:d,fill:'none',stroke:'var(--s'+(i+1)+')','stroke-width':2,'stroke-linejoin':'round','stroke-linecap':'round'},g);
        else el('circle',{cx:r[0][0],cy:r[0][1],r:4,fill:'var(--s'+(i+1)+')'},g);
      });
    });
    var hair=el('line',{y1:T,y2:H-B,stroke:'var(--ink-muted)','stroke-width':1,visibility:'hidden'},g), tip=null, at=-1;
    function hide(){ hair.setAttribute('visibility','hidden'); if(tip){ tip.remove(); tip=null; } at=-1; }
    function point(n){
      at=Math.max(0,Math.min(pts.length-1,n)); var p=pts[at], x=X(p.t); hair.setAttribute('x1',x); hair.setAttribute('x2',x); hair.setAttribute('visibility','visible');
      if(!tip) tip=h('div','viz-tip',c); tip.textContent=''; h('div','muted',tip,when(p.t,true));
      def.s.forEach(function(s,i){ var r=h('div','',tip); h('i','',r).style.borderColor='var(--s'+(i+1)+')'; h('b','',r,def.f(s[1](p)||0)); r.appendChild(document.createTextNode(s[0])); });
      var sx=g.offsetLeft||16; tip.style.top=(g.getBoundingClientRect().top-c.getBoundingClientRect().top+6)+'px';
      var px=g.getBoundingClientRect().left-c.getBoundingClientRect().left+x*g.getBoundingClientRect().width/W;
      tip.style.left=Math.max(4,px+tip.offsetWidth+14>c.clientWidth?px-tip.offsetWidth-10:px+10)+'px';
    }
    g.addEventListener('pointermove',function(e){ var r=g.getBoundingClientRect(), x=(e.clientX-r.left)*W/r.width, best=0, bd=1e9; pts.forEach(function(p,i){ var d=Math.abs(X(p.t)-x); if(d<bd){ bd=d; best=i; } }); point(best); });
    g.addEventListener('pointerleave',hide); g.addEventListener('blur',hide);
    g.addEventListener('keydown',function(e){ if(e.key==='ArrowLeft'||e.key==='ArrowRight'){ e.preventDefault(); point(at<0?pts.length-1:at+(e.key==='ArrowLeft'?-1:1)); } else if(e.key==='Escape') hide(); });
    if(home) return;
    var det=h('details','',c); h('summary','',det,'Show as table'); det.open=!!def.open;
    function table(){ if(det.querySelector('table')) return; var tb=h('table','',h('div','',det)), hr=h('tr','',h('thead','',tb)); h('th','',hr,'Time'); def.s.forEach(function(s){ h('th','',hr,s[0]); });
      var b=h('tbody','',tb); pts.slice().reverse().forEach(function(p){ var r=h('tr','',b); h('td','',r,when(p.t,true)); def.s.forEach(function(s){ h('td','',r,def.f(s[1](p)||0)); }); }); }
    if(det.open) table(); det.addEventListener('toggle',function(){ def.open=det.open; if(det.open) table(); });
  }
  defs.forEach(function(d){ d.box=h('div','card',grid); });
  function render(){ if(last) defs.forEach(draw); }
  function busy(){ return grid.querySelector('.viz-tip')||grid.contains(document.activeElement); }
  function load(force){
    if(!force&&(document.hidden||busy())) return;
    var mine=++req; grid.style.opacity=last?.6:1;
    fetch('/api/metrics?domain='+encodeURIComponent(domain)+'&range='+range,{credentials:'same-origin'})
      .then(function(r){ if(r.redirected) throw new Error('Signed out. Reload the page.'); if(!r.ok) throw new Error('Could not load the graphs'); return r.json(); })
      .then(function(d){ if(mine!==req) return; last=d; render(); state.textContent='Updates every minute'; })
      .catch(function(e){ if(mine===req) state.textContent=e.message; })
      .then(function(){ if(mine===req) grid.style.opacity=1; });
  }
  root.querySelectorAll('[data-range]').forEach(function(b){ b.addEventListener('click',function(){ range=b.dataset.range; root.querySelectorAll('[data-range]').forEach(function(o){ o.setAttribute('aria-pressed',o===b); }); load(true); }); });
  var rt; window.addEventListener('resize',function(){ clearTimeout(rt); rt=setTimeout(render,150); });
  setInterval(load,60000); load(true);
})();
</script>
{{end}}
`

package panel

// updateTemplates holds the Updates page and the screen that replaces the
// whole panel while an update is running.
const updateTemplates = `
{{define "updates"}}
<div class="page-head">
  <div><h1>Updates</h1><p>hostQ never updates itself. You decide when to look for a new version and when to install it.</p></div>
  <div class="actions"><a class="btn" href="/?news=1">What's new</a><form method="post" action="/updates" data-busy="Checking…"><button class="btn" name="action" value="check">{{icon "refresh"}} Check for updates</button></form></div>
</div>

{{if eq .Last.State "failed"}}<div class="pk-alert bad ssl-result" role="alert">{{icon "alert"}}<div class="grow"><b>The update to {{.Last.Target}} did not finish.</b> {{.Last.Message}}</div></div>
{{else if and (eq .Last.State "done") (eq .Last.Target .Version)}}<div class="pk-alert ok">{{icon "check"}}<div class="grow"><b>{{.Last.Message}}</b> {{.Last.FinishedAt.Format "Jan 02 15:04"}}{{if .Last.Backup}}. The version before it is saved in <span class="mono" style="overflow-wrap:anywhere">{{.Last.Backup}}</span>{{end}}</div></div>{{end}}
{{if .CheckErr}}<div class="pk-alert warn">{{icon "info"}}<div class="grow"><b>Could not check for updates.</b> {{.CheckErr}}</div></div>{{end}}

<div class="pk-box up-now">
  <div class="up-ver"><span>Installed</span><b>{{.Version}}</b></div>
  {{if .Newer}}{{$latest := index .Newer 0}}
  <div class="up-ver new"><span>Available</span><b>{{$latest.Tag}}</b></div>
  <div class="grow">
    <b>{{len .Newer}} update{{if gt (len .Newer) 1}}s{{end}} available</b>
    <p>{{if gt (len .Newer) 1}}{{$latest.Tag}} includes all of them. {{end}}The panel is locked for a few minutes while it updates. Your websites stay online.</p>
  </div>
  <form method="post" action="/updates" data-busy="Starting…" data-confirm="Update hostQ from {{.Version}} to {{$latest.Tag}} now? The panel is locked until it finishes. Your websites stay online."><input type="hidden" name="target" value="{{$latest.Tag}}"><button class="btn primary" name="action" value="update" {{if .Blocked}}disabled{{end}}>{{icon "download"}} Update to {{$latest.Tag}}</button></form>
  {{else}}<div class="grow">{{if .Releases}}<b>hostQ is up to date</b>{{else}}<b>Not checked yet</b><p>Press Check for updates. hostQ then asks GitHub for the list of releases.</p>{{end}}{{if not .Checked.IsZero}}<p>Checked {{.Checked.Format "Jan 02 15:04"}}</p>{{end}}</div>{{end}}
</div>
{{if .Blocked}}<div class="pk-alert info">{{icon "info"}}<div class="grow">{{.Blocked}}</div></div>{{end}}

{{if .Releases}}<div class="pk-box">
  <div class="pk-box-h">Releases</div>
  {{$v := .Version}}{{$newer := len .Newer}}
  {{range $i, $r := .Releases}}<details class="up-rel"{{if eq $i 0}} open{{end}}>
    <summary><b>{{$r.Tag}}</b><span class="muted">{{$r.Published.Format "Jan 02, 2006"}}</span>{{if eq $r.Tag $v}}<span class="badge ok">Installed</span>{{else if lt $i $newer}}<span class="badge info">Update</span>{{end}}</summary>
    <div class="up-notes">{{range $r.Lines}}{{if eq .Kind "h"}}<h4>{{.Text}}</h4>{{else if eq .Kind "li"}}<div class="li">{{.Text}}</div>{{else if eq .Kind "code"}}<code class="mono">{{.Text}}</code>{{else}}<p>{{.Text}}</p>{{end}}{{else}}<p>No notes for this release.</p>{{end}}</div>
  </details>{{end}}
</div>{{end}}

<div class="pk-box"><div class="pk-box-h">What is updated where</div><table><thead><tr><th>What</th><th>Where</th><th>By itself?</th></tr></thead><tbody>
  <tr><td><b>hostQ, this panel</b></td><td>On this page, or <span class="mono">sudo hostq-update</span></td><td>Never</td></tr>
  <tr><td><b>Nginx, PHP and OpenSSL security fixes</b></td><td><a href="/security-updates">Security Updates</a></td><td>Not by hostQ</td></tr>
  <tr><td><b>New PHP versions</b></td><td><a href="/services">Services</a> to install, then choose it for each website</td><td>Never</td></tr>
  <tr><td><b>New MariaDB versions</b></td><td><span class="mono">sudo hostq upgrade-mariadb</span>, after a backup</td><td>Never</td></tr>
  <tr><td><b>The operating system</b></td><td><span class="mono">sudo apt-get update &amp;&amp; sudo apt-get upgrade</span></td><td>{{if .OSAuto}}Yes, this server's system installs its own security patches{{else}}No{{end}}</td></tr>
</tbody></table></div>

<div class="pk-box"><div class="pk-box-h">Look for new versions</div><div class="pk-box-b">
  <p style="margin-top:0">{{if .Auto}}hostQ asks GitHub for the list of releases at most every six hours, while somebody uses the panel. It sends nothing about this server. It never installs anything by itself.{{else}}hostQ contacts nobody by itself. It looks for a new version only when you press the button.{{end}}</p>
  <form method="post" action="/updates">{{if .Auto}}<button class="btn" name="action" value="auto-off">Look only when I press the button</button>{{else}}<button class="btn" name="action" value="auto-on">Tell me about new versions</button>{{end}}</form>
</div></div>

{{if .Log}}<details class="up-rel pk-box"><summary><b>Last update log</b></summary><pre class="pk-log">{{.Log}}</pre></details>{{end}}
<p class="muted" style="font-size:12px">The console works too: <span class="mono">sudo hostq-update</span></p>
{{end}}

{{define "updating"}}
<script>document.documentElement.dataset.theme=localStorage.getItem('hostq-theme')||(matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light');</script>
<noscript><meta http-equiv="refresh" content="10"></noscript>
<main class="up-lock">
  <div class="up-card">
    <div class="brand">{{template "logo" .}}</div>
    <h1>Updating to {{.Update.Target}}</h1>
    <p>The panel is locked until this finishes. Your websites stay online.</p>
    <ol id="up-steps">{{range $i, $s := .Steps}}<li><span class="dot" aria-hidden="true"></span>{{$s}}</li>{{end}}</ol>
    <div class="up-foot"><span id="up-msg" role="status">{{.Update.Message}}</span><span class="mono" id="up-time" aria-hidden="true"></span></div>
    <details><summary>Show log</summary><pre class="pk-log" id="up-log"></pre></details>
  </div>
</main>
<script>
(function(){
  var li=document.querySelectorAll('#up-steps li'), msg=document.getElementById('up-msg'), log=document.getElementById('up-log'), time=document.getElementById('up-time');
  var step={{.Update.Step}}, started={{.Update.Started}}*1000, misses=0;
  function paint(){ Array.prototype.forEach.call(li,function(e,i){ e.className=i+1<step?'done':i+1===step?'now':''; if(i+1===step) e.setAttribute('aria-current','step'); else e.removeAttribute('aria-current'); }); }
  function tick(){ var s=Math.max(0,Math.round((Date.now()-started)/1000)); time.textContent=Math.floor(s/60)+':'+('0'+s%60).slice(-2); }
  function poll(){
    fetch('/api/update',{credentials:'same-origin',cache:'no-store'}).then(function(r){
      if(r.redirected){ location.assign('/login'); return; }
      if(!r.ok) throw new Error();
      return r.json().then(function(d){
        misses=0;
        if(d.state!=='running'){ location.assign('/updates'); return; }
        step=d.step; msg.textContent=d.message; paint();
        var end=log.scrollTop+log.clientHeight>=log.scrollHeight-8;
        if(log.textContent!==d.log){ log.textContent=d.log; if(end) log.scrollTop=log.scrollHeight; }
        setTimeout(poll,1500);
      });
    }).catch(function(){
      // No answer is expected while the panel restarts.
      misses++;
      if(step<4&&misses>2) msg.textContent='Waiting for the panel to answer';
      if(misses>120) msg.textContent='The panel has not answered for several minutes. Check it on the server: journalctl -u hostq-panel';
      setTimeout(poll,2000);
    });
  }
  paint(); tick(); setInterval(tick,1000); poll();
})();
</script>
{{end}}
`

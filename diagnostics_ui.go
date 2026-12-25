package main

const supportTemplates = `
{{define "support"}}
<div class="page-head"><div><h1>Send a report</h1><p>Something in hostQ crashed or does not work? Copy a report and paste it on GitHub. hostQ never sends anything by itself.</p></div></div>
{{if .Crashes}}<div class="pk-box"><div class="pk-box-h">Crashes on this server</div>
  <table><thead><tr><th>Last time</th><th>Where</th><th>Times</th></tr></thead><tbody>{{range .Crashes}}<tr><td>{{.When.Local.Format "Jan 2, 15:04"}}</td><td class="mono" style="overflow-wrap:anywhere">{{.Where}}</td><td>{{.Count}}</td></tr>{{end}}</tbody></table>
  <form method="post" action="/support" style="padding:12px 20px" data-confirm="Delete the list of crashes? Copy the report first if you still want to send it."><button class="btn mini" name="action" value="clear">Delete this list</button></form></div>{{end}}
<div class="pk-box"><div class="pk-box-h">1. Say what happened</div><div class="pk-box-b">
  <div class="field"><label for="rp-did">What did you do?</label><textarea class="input" id="rp-did" rows="2" placeholder="I opened a website, chose Backups and clicked Back up now."></textarea></div>
  <div class="field"><label for="rp-got">What happened?</label><textarea class="input" id="rp-got" rows="2" placeholder="A red message said that the backup failed."></textarea></div>
  <p class="muted" style="margin:0">Your words are copied exactly as you write them. Leave out passwords, names and domains.</p>
</div></div>
<div class="pk-box"><div class="pk-box-h">2. Read and copy the report</div><div class="pk-box-b">
  <p style="margin-top:0">hostQ tries to take out passwords, keys, domains, email and IP addresses. Read it once, and delete every line you do not want to share.</p>
  <textarea class="input mono" id="diag" rows="16" spellcheck="false" aria-label="Report">{{.Report}}</textarea>
  <div class="actions" style="margin-top:12px"><button type="button" class="btn primary" id="diag-copy">{{icon "copy"}} Copy report</button></div>
</div></div>
<div class="pk-box"><div class="pk-box-h">3. Paste it on GitHub</div><div class="pk-box-b">
  <p style="margin-top:0">Open a new issue, paste with <b>Ctrl V</b>, and submit it. You need a free GitHub account, and everybody can read what you post.</p>
  <div class="actions"><a class="btn primary" href="https://github.com/DreamyMonk/hostQ/issues/new" target="_blank" rel="noopener noreferrer">{{icon "external"}} Open a new issue</a>
    <a class="btn" href="https://github.com/DreamyMonk/hostQ/issues" target="_blank" rel="noopener noreferrer">Look for the same problem</a></div>
</div></div>
<div class="pk-box"><div class="pk-box-h">Other help</div><div class="pk-box-b"><table class="kv"><tbody>
  <tr><td>A website has a problem</td><td>Open the website, then <b>Site Doctor</b>.</td></tr>
  <tr><td>You found a security hole</td><td>Please do not post it in public. <a href="https://github.com/DreamyMonk/hostQ/security" target="_blank" rel="noopener noreferrer">Report it privately on GitHub</a>.</td></tr>
  <tr><td>Source code</td><td><a href="https://github.com/DreamyMonk/hostQ" target="_blank" rel="noopener noreferrer">GitHub</a>, under the AGPLv3 licence</td></tr>
</tbody></table></div></div>
<script>
document.getElementById('diag-copy').addEventListener('click',function(){
  function v(id){ return document.getElementById(id).value.trim(); }
  var fence=String.fromCharCode(96,96,96);
  var all='**What I did**\n'+(v('rp-did')||'(not filled in)')+'\n\n**What happened**\n'+(v('rp-got')||'(not filled in)')+'\n\n**Report from hostQ**\n'+fence+'text\n'+v('diag')+'\n'+fence+'\n';
  function done(){ toast('Report copied. Now paste it on GitHub.','ok'); }
  function old(){
    var t=document.createElement('textarea'); t.value=all; document.body.appendChild(t); t.select();
    var ok=document.execCommand('copy'); t.remove();
    if(ok) done(); else toast('Your browser did not allow copying. Mark the text and press Ctrl C.','bad');
  }
  if(navigator.clipboard&&window.isSecureContext) navigator.clipboard.writeText(all).then(done,old); else old();
});
</script>
{{end}}
`

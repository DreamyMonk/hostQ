package main

const supportTemplates = `
{{define "support"}}
<div class="page-head"><div><h1>Help and diagnostics</h1><p>hostQ sends nothing about you, your server or your websites to anybody.</p></div></div>
<div class="pk-box"><div class="pk-box-h">Anonymous diagnostics</div><div class="pk-box-b">
  <p style="margin-top:0">Copy this into a bug report. Passwords, tokens, keys, cookies, domains, email and IP addresses are taken out here on your server. Read it once before you post it.</p>
  <div class="actions" style="margin:0 0 12px"><button type="button" class="btn primary" id="diag-copy">{{icon "copy"}} Copy Anonymous Diagnostics</button></div>
  <textarea class="input mono" id="diag" rows="20" readonly spellcheck="false" aria-label="Anonymous diagnostics">{{.Report}}</textarea>
</div></div>
<div class="pk-box"><div class="pk-box-h">Get help</div><div class="pk-box-b"><table class="kv"><tbody>
  <tr><td>Report a bug</td><td><a href="https://github.com/DreamyMonk/hostQ/issues" target="_blank" rel="noopener noreferrer">GitHub issues</a></td></tr>
  <tr><td>Report a security hole</td><td><a href="https://github.com/DreamyMonk/hostQ/security" target="_blank" rel="noopener noreferrer">Privately, on GitHub</a>. Please do not open a public issue for it.</td></tr>
  <tr><td>Source code</td><td><a href="https://github.com/DreamyMonk/hostQ" target="_blank" rel="noopener noreferrer">GitHub</a>, under the AGPLv3 licence</td></tr>
  <tr><td>A website has a problem</td><td>Open the website, then <b>Site Doctor</b>.</td></tr>
</tbody></table></div></div>
<script>
document.getElementById('diag-copy').addEventListener('click',function(){
  var box=document.getElementById('diag');
  function old(){ box.focus(); box.select(); toast(document.execCommand('copy')?'Diagnostics copied.':'Press Ctrl C to copy the marked text.','ok'); }
  if(navigator.clipboard&&window.isSecureContext) navigator.clipboard.writeText(box.value).then(function(){ toast('Diagnostics copied.','ok'); },old); else old();
});
</script>
{{end}}
`

package panel

// fileUserTemplates is the page with the SFTP and FTP logins of a website.
const fileUserTemplates = `
{{define "t-sftp"}}{{$d := .Site.Domain}}{{$f := .FileAccess}}
{{if .FileUser}}{{template "secret" (dict "Title" "Login for your files" "User" .FileUser "Pass" .FilePass)}}{{end}}
{{if not $f.Own}}
<div class="card"><h3>{{icon "key"}} This website needs its own user first</h3>
  <p>A login must reach the files of one website only. That works once {{$d}} runs as its own user on this server.</p>
  <form method="post" action="/site-action" data-busy="Separating…" data-confirm="Give {{$d}} its own user? All its files change owner, and its PHP restarts. If something fails, hostQ puts everything back. Make a backup first."><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="separate">Give it its own user</button></form></div>
{{else}}
<div class="card"><h3>{{icon "upload"}} Connect with a program</h3>
  <p>Use FileZilla, WinSCP, Cyberduck or another program to copy many files at once.</p>
  <table class="kv"><tbody>
    <tr><td>Type</td><td>SFTP</td></tr>
    <tr><td>Server</td><td class="mono">{{$f.Host}}{{template "copy" (dict "T" $f.Host "N" "server address")}}</td></tr>
    <tr><td>Port</td><td class="mono">{{$f.Port}}</td></tr>
    <tr><td>Folder</td><td>It opens the folder of {{$d}}. The website itself is in <span class="mono">htdocs</span>.</td></tr>
    {{if $f.FTP}}<tr><td>Or FTP</td><td>Port <span class="mono">21</span>, with "explicit FTP over TLS". FTP without encryption is refused.</td></tr>{{end}}</tbody></table></div>

<div class="card" style="padding:0"><div class="pk-box-h">Logins</div>
  <div style="overflow-x:auto"><table><thead><tr><th>Username</th><th>Made</th><th></th></tr></thead><tbody>
  {{range $f.Users}}<tr><td class="mono">{{.Login}}{{template "copy" (dict "T" .Login "N" "username")}}{{if .Locked}} <span class="badge bad">locked</span>{{end}}</td><td class="muted">{{.Created}}{{if .By}} by {{.By}}{{end}}</td>
    <td class="right-col"><div class="actions" style="justify-content:flex-end">
      {{if not .Locked}}<form method="post" action="/site-tool" data-confirm="Make a new password for {{.Login}}? The old one stops working at once."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="login" value="{{.Login}}"><button class="btn mini" name="action" value="sftp-password">{{icon "key"}} New password</button></form>{{end}}
      <form method="post" action="/site-tool" data-confirm="Delete the login {{.Login}}? The files stay."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="login" value="{{.Login}}"><button class="btn mini danger" name="action" value="sftp-delete">{{icon "trash"}} Delete</button></form></div></td></tr>
  {{else}}<tr><td colspan="3" class="muted">No logins yet. Add one for each person, so you can take it back later.</td></tr>{{end}}</tbody></table></div>
  {{if $f.Max}}<p class="muted" style="padding:0 16px 14px">A website can have 5 logins. Delete one to add another.</p>
  {{else}}<form method="post" action="/site-tool" style="padding:14px 16px" data-busy="Making the login…"><input type="hidden" name="domain" value="{{$d}}">
    <div class="field" style="max-width:320px"><label for="sf-name">New login for</label><input class="input mono" id="sf-name" name="name" maxlength="14" placeholder="anna" required autocapitalize="none" autocomplete="off" spellcheck="false"></div>
    <p class="muted">hostQ makes a strong password and shows it once.</p>
    <button class="btn primary" name="action" value="sftp-add">{{icon "plus"}} Add login</button></form>{{end}}</div>
{{end}}

{{if not .Customer}}<div class="card"><h3>FTP for all websites {{if $f.FTP}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge">off</span>{{end}}</h3>
  <p>SFTP is safer and works in the same programs, so most servers do not need FTP. Turn it on for a camera, a scanner or an old program that cannot use SFTP. It works only with encryption (TLS).</p>
  {{if $f.FTP}}<form method="post" action="/site-tool" data-busy="Turning off…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="sftp-ftp-off">Turn FTP off</button></form>
  {{else if $f.FTPReady}}<form method="post" action="/site-tool" data-busy="Turning on…" data-confirm="Turn on FTP for the logins of all websites? This opens port 21 and ports 30000 to 30049 in the firewall."><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="sftp-ftp-on">Turn FTP on</button></form>
  {{else}}<p class="muted">Pure-FTPd is not installed. Install it on the <a href="/services">Services page</a> first.</p>{{end}}</div>{{end}}
{{end}}
`

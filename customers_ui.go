package main

// uiTemplates is every page of the panel, parsed together.
const uiTemplates = layoutTemplate + monitorTemplates + feedbackTemplates + updateTemplates + customerTemplates + doctorTemplates + supportTemplates + tunerTemplates

// customerTemplates holds the admin's Customers page and the pages that a
// customer sees. Customer pages must not name server paths, other websites or
// server software.
const customerTemplates = `
{{define "customers"}}
<div class="page-head"><div><h1>Customers</h1><p>A customer signs in on the same page as you, and sees only their own websites.</p></div></div>
{{if .Error}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow">{{.Error}}</div></div>{{end}}
{{if .NewPass}}<div class="pk-alert ok" role="status">{{icon "check"}}<div class="grow"><b>Login for {{.NewUser}}</b>
  <div>Copy the password now. It is not shown again.</div>
  <table class="kv newlogin"><tbody><tr><td>Address</td><td class="mono">{{.Host}}</td></tr><tr><td>Username</td><td class="mono">{{.NewUser}}</td></tr><tr><td>Password</td><td class="mono">{{.NewPass}}</td></tr></tbody></table></div></div>{{end}}
<div class="pk-toolbar"><button type="button" class="btn primary" data-click="openModal" data-arg="m-cust">{{icon "plus"}} Add customer</button></div>
{{if .Customers}}<div class="card" style="padding:0;overflow-x:auto"><table>
  <thead><tr><th>Customer</th><th>Websites</th><th>Added</th><th class="right-col"></th></tr></thead><tbody>
  {{range .Customers}}<tr><td><strong>{{.Username}}</strong></td><td>{{range $i, $d := .Sites}}{{if $i}}, {{end}}<a href="/site?domain={{$d}}">{{$d}}</a>{{else}}<span class="muted">None</span>{{end}}</td><td class="muted">{{.Created}}</td>
    <td class="right-col"><div class="actions" style="justify-content:flex-end">
      <button type="button" class="btn mini" data-user="{{.Username}}" data-sites="{{range .Sites}}{{.}} {{end}}" data-click="editCustomer" data-self>{{icon "globe"}} Websites</button>
      <form method="post" data-confirm="Make a new password for {{.Username}}? The old one stops working and they are signed out."><input type="hidden" name="username" value="{{.Username}}"><button class="btn mini" name="action" value="password">{{icon "key"}} New password</button></form>
      <form method="post" data-confirm="Remove the login {{.Username}}? The websites are kept."><input type="hidden" name="username" value="{{.Username}}"><button class="btn mini danger" name="action" value="delete" aria-label="Remove {{.Username}}">{{icon "trash"}}</button></form>
    </div></td></tr>{{end}}
  </tbody></table></div>
{{else}}<div class="card empty"><span class="eic">{{icon "users"}}</span><h3>No customers yet</h3><p>Add one to give somebody access to their own websites, without your admin password.</p></div>{{end}}
<div class="card"><h3>What a customer can do</h3>
  <div class="row"><div><b>Can</b><ul class="plain"><li>See status, visitors, usage and logs</li><li>Install HTTPS</li><li>Turn page caching on or off, and clear it</li><li>Make a backup</li><li>Change their own password</li></ul></div>
  <div><b>Cannot</b><ul class="plain"><li>See other websites or anything about the server</li><li>Open files, databases or WordPress tools</li><li>Restore, download or delete backups</li><li>Suspend or delete a website</li></ul></div></div>
</div>
<div class="modal-bg" id="m-cust"><div class="modal"><h3>Add customer</h3><p class="muted">hostQ makes a password and shows it once.</p>
  <form method="post"><div class="field"><label for="cu-name">Username</label><input class="input" id="cu-name" name="username" placeholder="anna" pattern="[a-z0-9][a-z0-9._\-]{1,31}" title="Small letters, numbers, dots, dashes and underscores" autocapitalize="none" autocomplete="off" required></div>
    <fieldset class="pick"><legend>Websites</legend>{{range .Sites}}<label class="pk-check"><input type="checkbox" name="site" value="{{.Domain}}"> {{.Domain}}</label>{{else}}<p class="muted">Add a website first.</p>{{end}}</fieldset>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-cust">Cancel</button><button class="btn primary" name="action" value="create">Add customer</button></div></form></div></div>
<div class="modal-bg" id="m-csites"><div class="modal"><h3>Websites for <span id="cs-name"></span></h3>
  <form method="post"><input type="hidden" name="username" id="cs-user">
    <fieldset class="pick"><legend>Websites</legend>{{range .Sites}}<label class="pk-check"><input type="checkbox" name="site" value="{{.Domain}}"> {{.Domain}}</label>{{end}}</fieldset>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-csites">Cancel</button><button class="btn primary" name="action" value="sites">Save</button></div></form></div></div>
<script>
function editCustomer(b){
  var own=b.dataset.sites.split(' ');
  document.getElementById('cs-name').textContent=b.dataset.user; document.getElementById('cs-user').value=b.dataset.user;
  document.querySelectorAll('#m-csites input[name=site]').forEach(function(i){ i.checked=own.indexOf(i.value)>=0; });
  openModal('m-csites');
}
</script>
{{end}}

{{define "sitepulse"}}{{$s := .Site}}{{$h := .Health}}{{$m := .Summary}}
<div class="pulse {{$m.Level}}"><span class="pulse-dot" aria-hidden="true"></span><div class="grow"><b>{{$m.Title}}</b>{{range $m.Lines}}<span>{{.}}</span>{{end}}{{if and $m.Trouble (not .Admin)}}<span>Ask your hosting provider for help.</span>{{end}}</div>
  {{if .Admin}}{{if not $s.Enabled}}<form method="post" action="/site-action"><input type="hidden" name="domain" value="{{$s.Domain}}"><button class="btn primary" name="action" value="enable">{{icon "power"}} Activate</button></form>
  {{else if $m.Trouble}}<a class="btn primary" href="/site?domain={{$s.Domain}}&tab=doctor">{{icon "activity"}} Open Site Doctor</a>{{end}}{{end}}</div>
{{if $s.Enabled}}<div class="quick">
  {{if and .Admin .WP}}<form method="post" action="/site-action" target="_blank" rel="noopener"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="wp-login">{{icon "wordpress"}}<b>Sign in to WordPress</b><small>Opens the admin area, no password</small></button></form>{{end}}
  <form method="post" action="/site-action" data-busy="Clearing…"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="purge-cache">{{icon "refresh"}}<b>Clear cache</b><small>Show visitors the latest version</small></button></form>
  <form method="post" action="/backups" data-busy="Backing up…"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="create">{{icon "archive"}}<b>Back up now</b><small>{{if $h.LastBackup}}Last: {{$h.LastBackup}}{{else}}Files and database{{end}}</small></button></form>
  {{if .Admin}}<a href="/backups?site={{$s.Domain}}#list">{{icon "clock"}}<b>Restore</b><small>Go back to an earlier copy</small></a>{{end}}
</div>{{end}}
<div class="vitals">
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=ssl"><span>HTTPS</span><b>{{if $s.SSL}}On{{else}}Not set up{{end}}</b><small>{{if $h.HasCert}}Valid for {{$h.CertDays}} more days{{else if $s.SSL}}Certificate installed{{else}}Free from Let's Encrypt{{end}}</small></a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=backups"><span>Last backup</span><b>{{if $h.LastBackup}}{{$h.LastBackup}}{{else}}None yet{{end}}</b><small>Files and database</small></a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=usage"><span>Disk used</span><b>{{if $s.SizeHuman}}{{$s.SizeHuman}}{{else}}–{{end}}</b><small>{{if $s.SizeHuman}}Measured every hour{{else}}Not measured yet{{end}}</small></a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=cache"><span>Page cache</span><b>{{if $s.Cache}}On{{else}}Off{{end}}</b><small>{{if $s.Cache}}Pages load faster{{else}}Turn on for faster pages{{end}}</small></a>
</div>
{{end}}

{{define "c-home"}}
<div class="page-head"><div><h1>Your websites</h1></div></div>
{{if .Sites}}<div class="sites csites"><div class="site-cols" aria-hidden="true"><span>Website</span><span>Status</span><span>HTTPS</span><span>Disk</span><span></span></div>
  {{range .Sites}}<div class="site-item"><div class="site-row">
    <div class="site-name">{{template "favicon" .}}<a href="/site?domain={{.Domain}}">{{.Domain}}</a></div>
    <span class="c-state">{{if .Enabled}}<span class="state on">Active</span>{{else}}<span class="state off">Suspended</span>{{end}}</span>
    <span class="c-hide">{{template "sslstate" .}}</span><span class="c-hide">{{if .SizeHuman}}{{.SizeHuman}}{{else}}<span class="muted">–</span>{{end}}</span>
    <a class="btn mini site-go" href="http{{if .SSL}}s{{end}}://{{.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open</a></div></div>{{end}}</div>
{{else}}<div class="card empty"><span class="eic">{{icon "globe"}}</span><h3>No websites in your account</h3><p>Ask your hosting provider to add one.</p></div>{{end}}
{{end}}

{{define "c-account"}}
<div class="page-head"><div><h1>Password</h1><p>You are signed in as {{.Customer}}. After the change you sign in again.</p></div></div>
<div class="card" style="max-width:520px"><form method="post" action="/account">
  <div class="field"><label for="cp-now">Current password</label><input class="input" id="cp-now" type="password" name="current" autocomplete="current-password" required></div>
  <div class="field"><label for="cp-new">New password ({{.Min}} characters or more)</label><input class="input" id="cp-new" type="password" name="new" minlength="{{.Min}}" maxlength="72" autocomplete="new-password" required></div>
  <button class="btn primary">Change password</button></form></div>
{{end}}

{{define "c-site"}}{{$t := .Tab}}{{$d := .Site.Domain}}
{{template "siteid" .Site}}
<div class="site-grid"><nav class="site-menu" aria-label="Website sections">
  <a href="/site?domain={{$d}}"{{if eq $t "overview"}} class="active" aria-current="page"{{end}}>{{icon "home"}} Overview</a>
  <a href="/site?domain={{$d}}&tab=ssl"{{if eq $t "ssl"}} class="active" aria-current="page"{{end}}>{{icon "lock"}} HTTPS</a>
  <a href="/site?domain={{$d}}&tab=backups"{{if eq $t "backups"}} class="active" aria-current="page"{{end}}>{{icon "archive"}} Backups</a>
  <a href="/site?domain={{$d}}&tab=cache"{{if eq $t "cache"}} class="active" aria-current="page"{{end}}>{{icon "layers"}} Caching</a>
  <a href="/site?domain={{$d}}&tab=analytics"{{if or (eq $t "analytics") (eq $t "usage")}} class="active" aria-current="page"{{end}}>{{icon "bar"}} Statistics</a>
  <a href="/site?domain={{$d}}&tab=logs"{{if eq $t "logs"}} class="active" aria-current="page"{{end}}>{{icon "activity"}} Logs</a>
</nav><div class="site-main">
{{if or (eq $t "analytics") (eq $t "usage")}}<nav class="subtabs" aria-label="Statistics"><a href="/site?domain={{$d}}&tab=analytics"{{if eq $t "analytics"}} class="active"{{end}}>Visitors</a><a href="/site?domain={{$d}}&tab=usage"{{if eq $t "usage"}} class="active"{{end}}>Usage</a></nav>{{end}}
{{if eq $t "overview"}}{{template "sitepulse" (dict "Site" .Site "Health" .Health "Summary" .Summary "Admin" false "WP" false)}}
{{else if eq $t "ssl"}}
  {{if .SSLResult}}{{template "sslresult" .SSLResult}}{{end}}
  <div class="card"><h3>HTTPS certificate</h3>
  {{if .Site.SSL}}<p>{{$d}} is secure.{{if .Health.HasCert}} The certificate is valid for {{.Health.CertDays}} more days and renews by itself.{{end}}</p>
  {{else if .Ready}}<p>Free, from Let's Encrypt, and it renews by itself. {{$d}} must already point to this server.</p>
  <form method="post" action="/ssl" data-busy="Installing HTTPS…" data-hint="Let's Encrypt is checking the domain. This usually takes less than a minute."><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="issue">{{icon "lock"}} Install HTTPS</button></form>
  {{else}}<p class="muted">Your hosting provider has to set up HTTPS on this server first.</p>{{end}}</div>
{{else if eq $t "backups"}}
  <div class="pk-toolbar"><form method="post" action="/backups" data-busy="Backing up…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="create">{{icon "plus"}} Back up now</button></form><span class="muted">To go back to a backup, ask your hosting provider.</span></div>
  <div class="card" style="padding:0"><table><thead><tr><th>Made</th><th>Size</th></tr></thead><tbody>{{range .Backups}}<tr><td>{{.Created}}</td><td>{{.Size}}</td></tr>{{else}}<tr><td colspan="2" class="muted">No backups yet.</td></tr>{{end}}</tbody></table></div>
{{else if eq $t "cache"}}
  <div class="card"><h3>Page cache {{if .Site.Cache}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge">off</span>{{end}}</h3><p>Keeps a ready copy of each page, so visitors who are not signed in get it at once.</p>
  <form method="post" action="/site-action"><input type="hidden" name="domain" value="{{$d}}">{{if .Site.Cache}}<button class="btn" name="action" value="cache-off">Turn off</button>{{else}}<button class="btn primary" name="action" value="cache-on">Turn on</button>{{end}} <button class="btn" name="action" value="purge-cache">{{icon "refresh"}} Clear cache</button></form></div>
{{else if eq $t "analytics"}}{{template "visitors" .}}
{{else if eq $t "usage"}}{{template "graphs" (dict "Domain" $d)}}
{{else if eq $t "logs"}}{{template "sitelogs" .}}{{end}}
</div></div>
{{end}}
`

package panel

// uiTemplates is every page of the panel, parsed together.
const uiTemplates = layoutTemplate + monitorTemplates + feedbackTemplates + updateTemplates + customerTemplates + doctorTemplates + supportTemplates + tunerTemplates + siteToolTemplates + cloudflareTemplates + fileUserTemplates + logoTemplates + webpTemplates + smartTemplates + guardTemplates + filterTemplates + attacksTemplates + welcomeTemplates + serverDoctorTemplates + alertTemplates + homeTemplates + siteRedisTemplates

// customerTemplates holds the admin's Customers page and the pages that a
// customer sees. Customer pages must not name server paths, other websites or
// server software.
const customerTemplates = `
{{define "customers"}}
<div class="page-head"><div><h1>Customers</h1><p>A customer signs in on the same page as you, and sees only their own websites.</p></div></div>
{{if .Error}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow">{{.Error}}</div></div>{{end}}
{{if .NewPass}}<div class="pk-alert ok" role="status">{{icon "check"}}<div class="grow"><b>Login for {{.NewUser}}</b>
  <div>Copy the password now. It is not shown again.</div>
  {{template "login-rows" (dict "Host" .Host "User" .NewUser "Pass" .NewPass)}}</div></div>{{end}}
<div class="pk-toolbar"><button type="button" class="btn primary" data-click="openModal" data-arg="m-cust">{{icon "plus"}} Add customer</button></div>
{{if .OpenFolders}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>Other accounts of this server use these folders:</b> {{range $i, $f := .OpenFolders}}{{if $i}}, {{end}}{{$f}}{{end}}. hostQ did not close them, so the code of a customer's website may be able to read them.</div></div>{{end}}
{{if .Redis}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>All websites share one Redis.</b> {{template "why" "The code of every website can read and change what other websites keep in the shared Redis. Give websites their own Redis on their page Caching, then stop the shared one."}}</div><a class="btn" href="/redis">Redis</a></div>{{end}}
{{if .Customers}}<div class="card" style="padding:0;overflow-x:auto"><table>
  <thead><tr><th>Customer</th><th>Websites</th><th>May use</th><th>Limits per website</th><th class="right-col"></th></tr></thead><tbody>
  {{range .Customers}}<tr><td><strong>{{.Username}}</strong><div class="muted" style="font-size:12.5px;white-space:nowrap">since {{.Created}}</div></td>
    <td style="min-width:250px">{{range .Sites}}<div><a href="/site?domain={{.}}">{{.}}</a>{{$u := index $.Uses .}} <span class="muted" style="font-size:12.5px">{{$u.DiskText}} disk, {{$u.MonthText}} this month</span>{{if $u.Warnings}} <span class="badge warn">nearly full</span>{{end}}</div>{{else}}<span class="muted">None yet</span>{{end}}</td>
    <td>{{if .Tools}}Website tools{{else}}Status and backups{{end}}{{if .MaxSites}}<div class="muted" style="font-size:12.5px">{{len .Made}} of {{.MaxSites}} new websites made</div>{{end}}</td>
    <td>{{if .DiskMB}}{{.DiskGB}} GB disk{{else}}No disk limit{{end}}<br>{{if .TrafficGB}}{{.TrafficGB}} GB traffic a month{{else}}No traffic limit{{end}}</td>
    <td class="right-col"><div class="actions" style="justify-content:flex-end">
      <button type="button" class="btn mini" data-user="{{.Username}}" data-sites="{{range .Sites}}{{.}} {{end}}" data-disk="{{.DiskGB}}" data-traffic="{{if .TrafficGB}}{{.TrafficGB}}{{end}}" data-max="{{if .MaxSites}}{{.MaxSites}}{{end}}" data-tools="{{if .Tools}}1{{end}}" data-apache="{{if .Apache}}1{{end}}" data-click="editCustomer" data-self>{{icon "sliders"}} Edit</button>
      <form method="post" data-confirm="Make a new password for {{.Username}}? The old one stops working and they are signed out."><input type="hidden" name="username" value="{{.Username}}"><button class="btn mini" name="action" value="password">{{icon "key"}} New password</button></form>
      {{if .TOTPSecret}}<form method="post" data-confirm="Turn off two-step login for {{.Username}}? Do this only when they lost their phone and you are sure it is them. The password alone is enough then."><input type="hidden" name="username" value="{{.Username}}"><button class="btn mini" name="action" value="2fa-off">{{icon "shield"}} Lost phone</button></form>{{end}}
      <form method="post" data-confirm="Remove the login {{.Username}}? The websites are kept."><input type="hidden" name="username" value="{{.Username}}"><button class="btn mini danger" name="action" value="delete" aria-label="Remove {{.Username}}">{{icon "trash"}}</button></form>
    </div></td></tr>{{end}}
  </tbody></table></div>
{{else}}<div class="card empty"><span class="eic">{{icon "users"}}</span><h3>No customers yet</h3><p>Add one to give somebody access to their own websites, without your admin password.</p></div>{{end}}
<div class="card"><h3>What a customer can do</h3>
  <div class="row"><div><b>Always</b><ul class="plain"><li>See status, visitors, usage and logs</li><li>Install HTTPS</li><li>Turn page caching on or off, and clear it</li><li>Make a backup</li></ul></div>
  <div><b>With website tools</b><ul class="plain"><li>Files, only inside their own websites, also with SFTP logins</li><li>Databases of their own websites</li><li>WordPress: plugins, themes, users, updates</li><li>PHP version, settings and extensions that you offer</li><li>Scheduled tasks</li><li>Domain names, redirects, blocked visitors and checked Nginx rules</li><li>Site Doctor and malware scan</li><li>Download backups and restore their files</li></ul></div>
  <div><b>Never</b><ul class="plain"><li>See other websites or the server</li><li>Work with root rights</li><li>Delete backups, or change when they are made</li><li>Write unchecked Nginx or PHP settings</li><li>Suspend or delete a website</li></ul></div></div>
  <hr class="sep"><p class="muted" style="margin:0">About limits: hostQ refuses uploads, copies and installs that do not fit. What a website writes by itself is only noticed at the next hourly count. Databases and backups are not counted. A website that used up its traffic goes offline until next month, or until you activate it.</p></div>
<div class="modal-bg" id="m-cust"><div class="modal"><h3>Add customer</h3><p class="muted">hostQ makes a password and shows it once.</p>
  <form method="post"><div class="field"><label for="cu-name">Username</label><input class="input" id="cu-name" name="username" placeholder="anna" pattern="[a-z0-9][a-z0-9._\-]{1,31}" title="Small letters, numbers, dots, dashes and underscores" autocapitalize="none" autocomplete="off" required></div>
    {{template "custfields" (dict "P" "cu" "Sites" .Sites)}}
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-cust">Cancel</button><button class="btn primary" name="action" value="create">Add customer</button></div></form></div></div>
<div class="modal-bg" id="m-csites"><div class="modal"><h3>Websites and limits of <span id="cs-name"></span></h3>
  <form method="post" data-busy="Saving…"><input type="hidden" name="username" id="cs-user">
    {{template "custfields" (dict "P" "cs" "Sites" .Sites)}}
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-csites">Cancel</button><button class="btn primary" name="action" value="sites">Save</button></div></form></div></div>
<script data-keep>
function editCustomer(b){
  var own=b.dataset.sites.split(' ');
  document.getElementById('cs-name').textContent=b.dataset.user; document.getElementById('cs-user').value=b.dataset.user;
  document.querySelectorAll('#m-csites input[name=site]').forEach(function(i){ i.checked=own.indexOf(i.value)>=0; });
  ['disk','traffic','max'].forEach(function(k){ document.getElementById('cs-'+k).value=b.dataset[k]; });
  document.getElementById('cs-tools').checked=b.dataset.tools==='1';
  document.getElementById('cs-apache').checked=b.dataset.apache==='1';
  openModal('m-csites');
}
</script>
{{end}}

{{define "custfields"}}<fieldset class="pick"><legend>Websites</legend><div class="pick-list">{{range .Sites}}<label class="pk-check"><input type="checkbox" name="site" value="{{.Domain}}"> {{.Domain}}</label>{{else}}<p class="muted">There are no websites yet.</p>{{end}}</div></fieldset>
    <fieldset class="pick"><legend>Website tools</legend><label class="pk-check" style="border:0"><input type="checkbox" name="tools" value="1" id="{{.P}}-tools"> <span>Files, databases, WordPress, PHP and scheduled tasks<br><span class="muted" style="font-size:13px">Each website then gets its own Linux user, so it cannot reach the others.</span></span></label>
      <label class="pk-check" style="border:0"><input type="checkbox" name="apache" value="1" id="{{.P}}-apache"> <span>May switch websites to Apache, so <span class="mono">.htaccess</span> files work<br><span class="muted" style="font-size:13px">Only for people you trust: with <span class="mono">.htaccess</span>, a website can reach the PHP of other websites. Apache must be installed.</span></span></label></fieldset>
    <div class="row"><div class="field"><label for="{{.P}}-disk">Disk per website, in GB</label><input class="input" id="{{.P}}-disk" name="disk_gb" inputmode="decimal" placeholder="no limit"></div>
      <div class="field"><label for="{{.P}}-traffic">Traffic per website, in GB a month</label><input class="input" id="{{.P}}-traffic" name="traffic_gb" inputmode="numeric" placeholder="no limit"></div></div>
    <div class="field"><label for="{{.P}}-max">Websites this customer may add</label><input class="input" id="{{.P}}-max" name="max_sites" inputmode="numeric" placeholder="none"><span class="muted" style="font-size:13px">A number here also turns the website tools on.</span></div>{{end}}

{{define "sitepulse"}}{{$s := .Site}}{{$h := .Health}}{{$m := .Summary}}{{$u := .Use}}
<div class="pulse {{$m.Level}}"><span class="pulse-dot" aria-hidden="true"></span><div class="grow"><b>{{$m.Title}}</b>{{range $m.Lines}}<span>{{.}}</span>{{end}}{{if and $m.Trouble (not .Admin) (not .Tools)}}<span>Ask your hosting provider for help.</span>{{end}}</div>
  {{if .Admin}}{{if not $s.Enabled}}<form method="post" action="/site-action"><input type="hidden" name="domain" value="{{$s.Domain}}"><button class="btn primary" name="action" value="enable">{{icon "power"}} Activate</button></form>{{end}}{{end}}
  {{if and $s.Enabled $m.Trouble (or .Admin .Tools)}}<a class="btn primary" href="/site?domain={{$s.Domain}}&tab=doctor">{{icon "doctor"}} Open Site Doctor</a>{{end}}</div>
<div class="notices">{{range $m.Alerts}}<div class="pk-alert {{.Level}}">{{icon "alert"}}<div class="grow"><b>{{.Title}}</b> {{.Text}}</div><a class="btn" href="/site?domain={{$s.Domain}}&tab={{.Tab}}">{{.Label}}</a></div>{{end}}</div>
{{if $s.Enabled}}<div class="quick">
  {{if .WP}}<form method="post" action="/site-action" target="_blank" rel="noopener"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="wp-login">{{icon "wordpress"}}<b>Sign in to WordPress</b><small>Opens the admin area, no password</small></button></form>{{end}}
  <form method="post" action="/site-action" data-busy="Clearing…"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="purge-cache">{{icon "refresh"}}<b>Clear cache</b><small>Show visitors the latest version</small></button></form>
  <form method="post" action="/backups" data-busy="Backing up…"><input type="hidden" name="domain" value="{{$s.Domain}}"><button name="action" value="create">{{icon "archive"}}<b>Back up now</b><small>{{if $h.LastBackup}}Last: {{$h.LastBackup}}{{else}}Files and database{{end}}</small></button></form>
  {{if .Admin}}<a href="/backups?site={{$s.Domain}}#list">{{icon "clock"}}<b>Restore</b><small>Go back to an earlier copy</small></a>{{end}}
</div>{{end}}
<div class="vitals">
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=ssl"><span>HTTPS</span><b>{{if $s.SSL}}On{{else}}Not set up{{end}}</b><small>{{if $h.HasCert}}Valid for {{$h.CertDays}} more days{{else if $s.SSL}}Certificate installed{{else}}Free from Let's Encrypt{{end}}</small></a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=backups"><span>Last backup</span><b>{{if $h.LastBackup}}{{$h.LastBackup}}{{else}}None yet{{end}}</b><small>Files and database</small></a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=usage"><span>Disk used</span><b>{{if $u.Disk}}{{$u.DiskText}}{{else}}–{{end}}</b><small>{{if $u.Disk}}Counted every hour{{else}}Not counted yet{{end}}</small>{{if $u.DiskMax}}<div class="meter"><i{{if gt $u.DiskPct 79}} class="high"{{end}} style="width:{{$u.DiskPct}}%"></i></div>{{end}}</a>
  <a class="vital" href="/site?domain={{$s.Domain}}&tab=analytics"><span>Traffic this month</span><b>{{$u.MonthText}}</b><small>Everything visitors loaded</small>{{if $u.TrafficMax}}<div class="meter"><i{{if gt $u.TrafficPct 79}} class="high"{{end}} style="width:{{$u.TrafficPct}}%"></i></div>{{end}}</a>
</div>
{{end}}

{{define "c-home"}}
<div class="card empty"><span class="eic">{{icon "globe"}}</span><h3>No websites in your account</h3><p>{{if .SitesLeft}}Make your first one with <a href="/sites/add">Add website</a>.{{else}}Ask your hosting provider to add one.{{end}}</p></div>
{{end}}

{{define "c-account"}}
<div class="page-head"><div><h1>Password &amp; Login</h1><p>You are signed in as {{.Customer}}.</p></div></div>
{{template "twostep" .}}
<div class="card"><h2>Password</h2><p class="muted" style="margin-top:4px">After the change you sign in again.</p><form method="post" action="/account" style="max-width:480px">
  <div class="field"><label for="cp-now">Current password</label><input class="input" id="cp-now" type="password" name="current" autocomplete="current-password" required></div>
  <div class="field"><label for="cp-new">New password ({{.Min}} characters or more)</label><input class="input" id="cp-new" type="password" name="new" minlength="{{.Min}}" maxlength="72" autocomplete="new-password" required></div>
  <button class="btn primary">Change password</button></form></div>
{{end}}

{{define "c-site"}}{{$t := .Tab}}{{$d := .Site.Domain}}
{{template "sitehead" .}}
{{if .NotReady}}<div class="pk-alert info">{{icon "info"}}<div class="grow"><b>Not available yet.</b> {{.NotReady}}.</div></div>
{{else if eq $t "database"}}{{template "t-cdb" .}}
{{else if eq $t "wordpress"}}{{template "t-wp" .}}
{{else if eq $t "php"}}{{template "t-php" .}}
{{else if eq $t "cron"}}{{template "t-cron" .}}
{{else if eq $t "domains"}}{{template "t-domains" .}}
{{else if eq $t "doctor"}}{{template "sitedoctor" .}}
{{else if eq $t "security"}}{{template "t-scan" .}}
{{else if eq $t "nginx"}}{{template "t-web" .}}
{{else if eq $t "sftp"}}{{template "t-sftp" .}}
{{else if eq $t "cloudflare"}}{{template "t-cf" .}}{{end}}
{{if eq $t "overview"}}{{template "sitepulse" (dict "Site" .Site "Health" .Health "Summary" .Summary "Admin" false "Tools" .ToolsOK "WP" .HasWP "Use" .Use)}}
{{template "sitestart" .}}
{{else if eq $t "ssl"}}
  {{if .SSLResult}}{{template "sslresult" .SSLResult}}{{end}}
  {{template "certmore" .}}
  <div class="card"><h3>HTTPS certificate</h3>
  {{if .Site.SSL}}<p>{{$d}} is secure.{{if .Health.HasCert}} The certificate is valid for {{.Health.CertDays}} more days and renews by itself.{{end}}</p>
  {{else if .Ready}}<p>Free, from Let's Encrypt, and it renews by itself. {{$d}} must already point to this server.</p>
  <form method="post" action="/ssl" data-busy="Installing HTTPS…" data-hint="Let's Encrypt is checking the domain. This usually takes less than a minute."><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="issue">{{icon "lock"}} Install HTTPS</button></form>
  {{else}}<p class="muted">Your hosting provider has to set up HTTPS on this server first.</p>{{end}}</div>
{{else if eq $t "backups"}}
  <div class="pk-toolbar"><form method="post" action="/backups" data-busy="Backing up…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="create">{{icon "plus"}} Back up now</button></form><span class="muted">{{if .ToolsOK}}Restoring puts the files back. For the database, ask your administrator.{{else}}To go back to a backup, ask your hosting provider.{{end}}</span></div>
  <div class="card" style="padding:0"><table><thead><tr><th>Made</th><th>Size</th><th></th></tr></thead><tbody>{{range .Backups}}<tr><td>{{.Created}}</td><td>{{.Size}}</td><td class="right-col">{{if $.ToolsOK}}<div class="actions" style="justify-content:flex-end">
    <a class="btn mini" href="/backups?site={{$d}}&download={{.Name}}">{{icon "download"}} Download</a>
    <form method="post" action="/backups" data-busy="Restoring…" data-hint="Large websites take a few minutes." data-confirm="Put the files of this backup back? Files with the same name are replaced. The database is not changed."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini" name="action" value="restore">Restore files</button></form></div>{{end}}</td></tr>{{else}}<tr><td colspan="3" class="muted">No backups yet.</td></tr>{{end}}</tbody></table></div>
{{else if eq $t "cache"}}
  <div class="card"><div class="sw-head"><h3>Page cache</h3>{{if ne .Site.Backend "apache"}}{{template "switch" (dict "To" "/site-action" "D" $d "N" "Page cache" "On" .Site.Cache "A" "cache-on" "B" "cache-off")}}{{end}}</div><p>Keeps a ready copy of each page, so visitors who are not signed in get it at once.{{if and .Site.Cache .Smart.On (not .Smart.Missing)}} Changes in WordPress reach visitors within seconds.{{else if .Site.Cache}} Changes reach visitors after about {{if eq .Site.CacheMin 1}}a minute{{else}}{{.Site.CacheMin}} minutes{{end}}, or at once when you clear the cache.{{end}}</p>
  <form method="post" action="/site-action"><input type="hidden" name="domain" value="{{$d}}">{{if eq .Site.Backend "apache"}}<p class="muted">This website runs through Apache. The page cache works only with Nginx.</p>{{end}}<button class="btn" name="action" value="purge-cache">{{icon "refresh"}} Clear cache</button></form></div>
{{template "smartcard" (dict "Use" .Smart "D" $d)}}
  {{template "webpcard" (dict "Use" .WebP "D" $d "CF" .WebPCF)}}
  {{template "rediscard" (dict "Use" .Redis "D" $d "Admin" false)}}
{{else if eq $t "analytics"}}{{template "visitors" .}}
{{else if eq $t "usage"}}{{template "graphs" (dict "Domain" $d)}}
{{else if eq $t "logs"}}{{template "sitelogs" .}}{{end}}
{{end}}
`

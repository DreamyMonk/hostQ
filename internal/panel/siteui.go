package panel

// Pages of one website that the administrator and customers share. "Customer"
// is set for a customer. Such a page must not name server paths, other websites
// or server software; the tests check that.
const siteToolTemplates = `
{{define "secret"}}<div class="pk-alert ok" role="status" style="align-items:flex-start">{{icon "key"}}<div class="grow"><b>{{.Title}}</b><div>Copy it now. The password is not shown again.</div>
  {{template "login-rows" .}}</div></div>{{end}}
{{define "login-rows"}}<table class="kv newlogin"><tbody>{{with .Host}}<tr><td>Address</td><td class="mono">{{.}}{{template "copy" (dict "T" . "N" "address")}}</td></tr>{{end}}{{with .DB}}<tr><td>Database</td><td class="mono">{{.}}{{template "copy" (dict "T" . "N" "database name")}}</td></tr>{{end}}<tr><td>Username</td><td class="mono">{{.User}}{{template "copy" (dict "T" .User "N" "username")}}</td></tr><tr><td>Password</td><td class="mono">{{.Pass}}{{template "copy" (dict "T" .Pass "N" "password")}}</td></tr></tbody></table>{{end}}

{{/* sitemore: what a person needs to connect this website with something else. */}}
{{define "sitemore"}}{{if or .IP .DBNames}}<table class="kv"><tbody>
  {{with .IP}}<tr><td>Point the domain to</td><td class="mono">{{.}}{{template "copy" (dict "T" . "N" "IP address")}}</td></tr>{{end}}
  {{range .DBNames}}<tr><td>Database</td><td class="mono">{{.}}{{template "copy" (dict "T" . "N" "database name")}}</td></tr>{{end}}
</tbody></table>{{end}}{{end}}

{{define "t-cron"}}{{$d := .Site.Domain}}
<div class="pk-toolbar"><button class="btn primary" type="button" data-click="openModal" data-arg="m-task">{{icon "plus"}} Add task</button>
  <span class="muted">Runs in the folder of this website, as user {{.RunsAs}}.{{if not .Customer}} <a href="/cron">Tasks of the whole server</a>{{end}}</span></div>
<div class="card" style="padding:0;overflow-x:auto"><table><thead><tr><th>Name</th><th>When</th><th>Command</th><th></th></tr></thead><tbody>
  {{range .Jobs}}<tr><td><strong>{{.Name}}</strong></td><td class="mono">{{.Schedule}}</td><td class="mono muted" style="overflow-wrap:anywhere">{{.Command}}</td>
    <td class="right-col"><form method="post" action="/site-tool" data-confirm="Delete the task {{.Name}}? It will not run again."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="cron-delete" aria-label="Delete {{.Name}}">{{icon "trash"}}</button></form></td></tr>
  {{else}}<tr><td colspan="4"><div class="empty"><span class="eic">{{icon "clock"}}</span><h3>No tasks yet</h3><p>A task runs a command again and again, for example every hour or every night.</p></div></td></tr>{{end}}
</tbody></table></div>
<div class="modal-bg" id="m-task"><div class="modal"><h3>Add task</h3>
  <form method="post" action="/site-tool"><input type="hidden" name="domain" value="{{$d}}">
    <div class="row"><div class="field"><label for="tk-name">Name</label><input class="input" id="tk-name" name="name" maxlength="60" placeholder="Nightly clean-up" required></div>
      <div class="field"><label for="tk-when">How often</label><select class="input" id="tk-when" data-change="taskWhen" data-self>
        <option value="*/5 * * * *">Every 5 minutes</option><option value="*/15 * * * *">Every 15 minutes</option><option value="0 * * * *" selected>Every hour</option><option value="0 3 * * *">Every night at 03:00</option><option value="0 3 * * 1">Every Monday at 03:00</option><option value="0 3 1 * *">On the first of the month</option><option value="">Choose the times myself</option></select></div></div>
    <div class="row" id="tk-parts" hidden>
      <div class="field" style="min-width:74px"><label for="tk0">Minute</label><input class="input mono" id="tk0" name="minute" value="0"></div>
      <div class="field" style="min-width:74px"><label for="tk1">Hour</label><input class="input mono" id="tk1" name="hour" value="*"></div>
      <div class="field" style="min-width:74px"><label for="tk2">Day</label><input class="input mono" id="tk2" name="day" value="*"></div>
      <div class="field" style="min-width:74px"><label for="tk3">Month</label><input class="input mono" id="tk3" name="month" value="*"></div>
      <div class="field" style="min-width:74px"><label for="tk4">Weekday</label><input class="input mono" id="tk4" name="weekday" value="*"></div></div>
    <div class="field"><label for="tk-cmd">Command</label><input class="input mono" id="tk-cmd" name="command" placeholder="php{{.Site.PHPVersion}} htdocs/cron.php" required>
      <span class="muted" style="font-size:13px">Paths start in the folder of this website, so its pages are in htdocs/. Times are in the time zone of the server.</span></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-task">Cancel</button><button class="btn primary" name="action" value="cron-add">Add task</button></div></form></div></div>
<script data-keep>
function taskWhen(sel){
  document.getElementById('tk-parts').hidden=!!sel.value;
  if(sel.value) sel.value.split(' ').forEach(function(v,i){ document.getElementById('tk'+i).value=v; });
}
</script>
{{end}}

{{define "t-php"}}{{$d := .Site.Domain}}{{$v := .Site.PHPVersion}}
<div class="card"><h3>Version</h3><p class="muted">{{$d}} runs on PHP {{$v}}. Other websites are not affected by what you change here.</p>
  <form method="post" action="/site-tool" class="actions" data-busy="Switching PHP…"><input type="hidden" name="domain" value="{{$d}}">
    <select class="input" name="version" aria-label="PHP version" style="width:auto;min-width:140px">{{range .PHPVersions}}<option value="{{.}}"{{if eq . $v}} selected{{end}}>PHP {{.}}</option>{{end}}</select>
    <button class="btn primary" name="action" value="php-version">Switch version</button>{{if not .Customer}}<a class="btn" href="/php">Versions on this server</a>{{end}}</form></div>

<div class="card" id="ext"><h3>Extensions</h3>
  {{if .ExtChoices}}<p class="muted">Tick what this website needs.</p>
    {{if .OwnUser}}<form method="post" action="/site-tool" data-busy="Saving…"><input type="hidden" name="domain" value="{{$d}}">
      <div class="ticks">{{range .ExtChoices}}<label><input type="checkbox" name="ext" value="{{.}}"{{if index $.ExtOn .}} checked{{end}}> <span class="mono">{{.}}</span></label>{{end}}</div>
      <button class="btn primary" name="action" value="php-ext">Save extensions</button></form>
    {{else}}<div class="ticks">{{range .ExtChoices}}<label class="muted"><input type="checkbox" disabled> <span class="mono">{{.}}</span></label>{{end}}</div>
      <p class="muted">A website can have its own extensions once it has <a href="/site?domain={{$d}}&tab=nginx">its own user</a>.</p>{{end}}
  {{else}}<p class="muted">There is nothing to choose for PHP {{$v}}.{{if not .Customer}} Offer extensions on the <a href="/php?v={{$v}}#ext">PHP page</a> to choose them per website.{{end}}</p>{{end}}
  <p class="muted" style="margin:14px 0 6px">Always on for every website:</p>
  <div class="chips">{{range .ExtLoaded}}<span class="badge mono">{{.}}</span>{{else}}<span class="muted">Not known</span>{{end}}</div></div>

<div class="card"><div class="toolbar" style="margin:0 0 8px"><div><h3>Settings</h3><p class="muted" style="margin:4px 0 0">Only for {{$d}}. An empty field uses the normal value.{{if eq .Site.Backend "apache"}} <b>This website runs through Apache:</b> only the upload limit of the web server follows this page. Put PHP settings in a <span class="mono">.user.ini</span> file in the website folder.{{end}}</p></div>
  {{if not .Customer}}<div class="subtabs" style="padding:0"><a href="#" class="active" id="ini-a" data-click="iniMode" data-arg="form" data-stop>Form</a><a href="#" id="ini-b" data-click="iniMode" data-arg="text" data-stop>All settings as text</a></div>{{end}}</div>
  <form method="post" action="/site-tool" id="ini-form"><input type="hidden" name="domain" value="{{$d}}">
    <table><thead><tr><th style="width:30%">Setting</th><th>Value</th><th style="width:42%"></th></tr></thead><tbody>
      {{$vals := .PHPIniValues}}{{range .PHPManagedKeys}}<tr><td><label for="ini-{{.Key}}"><b>{{.Label}}</b><div class="muted mono" style="font-size:11.5px">{{.Key}}</div></label></td>
        <td><input class="input mono" id="ini-{{.Key}}" name="php_{{.Key}}" value="{{index $vals .Key}}" placeholder="normal"></td><td class="muted" style="font-size:13px">{{.Hint}}</td></tr>{{end}}</tbody></table>
    <button class="btn primary" style="margin-top:14px" name="action" value="php-settings">Save settings</button></form>
  {{if not .Customer}}<form method="post" action="/site-action" id="ini-text" hidden><input type="hidden" name="domain" value="{{$d}}">
    <div class="field"><label for="ini-raw">One setting=value per line. Lines that start with ; are comments.</label><textarea class="input mono" id="ini-raw" name="ini" rows="14" spellcheck="false">{{.PHPIniRaw}}</textarea></div>
    <button class="btn primary" name="action" value="php-save-full">Save settings</button></form>
<script data-keep>
function iniMode(m){
  document.getElementById('ini-form').hidden=m==='text'; document.getElementById('ini-text').hidden=m!=='text';
  document.getElementById('ini-a').classList.toggle('active',m!=='text'); document.getElementById('ini-b').classList.toggle('active',m==='text');
}
</script>{{end}}</div>
{{end}}

{{define "wpbtn"}}<form method="post" action="/site-tool" data-busy="{{.Busy}}"{{if .Ask}} data-confirm="{{.Ask}}"{{end}}><input type="hidden" name="domain" value="{{.D}}"><input type="hidden" name="part" value="{{.P}}"><input type="hidden" name="name" value="{{.N}}"><button class="btn mini{{if .C}} {{.C}}{{end}}" name="action" value="{{.A}}">{{.T}}</button></form>{{end}}

{{define "wpitems"}}{{$k := .Kind}}{{$d := .D}}{{$p := .Part}}
<div class="pk-toolbar"><button class="btn primary" type="button" data-click="openModal" data-arg="m-wpadd">{{icon "plus"}} Add {{$k}}</button>
  {{if gt (len .Items) 5}}<div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find a {{$k}}" aria-label="Find a {{$k}}" data-find="#wpi tr"></div>{{end}}</div>
<div class="card" style="padding:0;overflow-x:auto"><table><thead><tr><th>Name</th><th>Status</th><th>Version</th><th></th></tr></thead><tbody id="wpi">
  {{range .Items}}<tr><td><strong>{{.Title}}</strong><div class="muted mono" style="font-size:11.5px">{{.Name}}</div></td>
    <td>{{if .Fixed}}<span class="state on">Always on</span>{{else if .Active}}<span class="state on">Active</span>{{else if eq .Status "parent"}}<span class="state on">Used by the active theme</span>{{else}}<span class="state">Off</span>{{end}}</td>
    <td>{{.Version}}{{if .NewVersion}} <span class="badge warn">{{.NewVersion}} available</span>{{end}}</td>
    <td class="right-col">{{if not .Fixed}}<div class="actions" style="justify-content:flex-end">
      {{if .NewVersion}}{{template "wpbtn" (dict "D" $d "P" $p "N" .Name "A" (print "wp-" $k "-update") "T" "Update" "C" "primary" "Busy" "Updating…")}}{{end}}
      {{if and .Active (eq $k "plugin")}}{{template "wpbtn" (dict "D" $d "P" $p "N" .Name "A" "wp-plugin-deactivate" "T" "Turn off" "Busy" "Turning off…")}}{{end}}
      {{if not .Active}}{{template "wpbtn" (dict "D" $d "P" $p "N" .Name "A" (print "wp-" $k "-activate") "T" (or (and (eq $k "plugin") "Turn on") "Use this theme") "Busy" "Working…")}}{{end}}
      {{if or (eq $k "plugin") (and (not .Active) (ne .Status "parent"))}}{{template "wpbtn" (dict "D" $d "P" $p "N" .Name "A" (print "wp-" $k "-delete") "T" "Delete" "C" "danger" "Busy" "Deleting…" "Ask" (print "Delete " .Title "? Its files are removed from this website."))}}{{end}}
    </div>{{end}}</td></tr>{{else}}<tr><td colspan="4" class="muted">Nothing here.</td></tr>{{end}}
</tbody></table></div>
<div class="modal-bg" id="m-wpadd"><div class="modal"><h3>Add {{$k}}</h3><p class="muted">From the free directory on wordpress.org{{if eq $k "plugin"}}. It is turned on at once{{end}}.</p>
  <form method="post" action="/site-tool" data-busy="Installing…"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="{{$p}}">
    <div class="field"><label for="wpa">Short name</label><input class="input mono" id="wpa" name="name" placeholder="{{if eq $k "plugin"}}contact-form-7{{else}}twentytwentyfive{{end}}" autocapitalize="none" autocomplete="off" required>
      <span class="muted" style="font-size:13px">The last part of its address on wordpress.org: wordpress.org/{{$k}}s/<b>short-name</b></span></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-wpadd">Cancel</button><button class="btn primary" name="action" value="wp-{{$k}}-install">Install</button></div></form></div></div>
{{end}}

{{define "t-wp"}}{{$d := .Site.Domain}}{{$p := .Part}}
{{if .WPPass}}{{template "secret" (dict "Title" (print "New WordPress password for " .WPUser) "User" .WPUser "Pass" .WPPass)}}{{end}}
{{if .NoCLI}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow">{{if .Customer}}WordPress tools are not installed on this server. Ask your administrator to enable them.{{else}}WP-CLI is not installed on this server, so hostQ cannot manage WordPress.{{end}}</div></div>{{end}}
{{if .HasWP}}{{$w := .WP}}
<div class="pulse"><span class="wp-mark">{{icon "wordpress"}}</span><div class="grow"><b>WordPress{{with $w.Version}} {{.}}{{end}}</b>
    <span>{{with $w.URL}}{{.}}{{end}}</span>{{if $w.NewVersion}}<span class="badge warn">{{$w.NewVersion}} available</span>{{else if not $w.Broken}}<span class="badge ok">{{icon "check"}} newest version</span>{{end}}</div>
  <div class="actions">
    <form method="post" action="/site-action" target="_blank" rel="noopener"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="wp-login">{{icon "external"}} Sign in</button></form>
    {{if or $w.NewVersion $w.Updates}}<form method="post" action="/site-tool" data-busy="Updating…" data-hint="This can take a few minutes." data-confirm="Update WordPress, all plugins and all themes of {{$d}}? Make a backup first if this website matters to you."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="{{$p}}"><button class="btn" name="action" value="wp-update-all">{{icon "download"}} Update everything</button></form>{{end}}
    <form method="post" action="/site-tool" data-busy="Checking…"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="{{$p}}"><button class="iconbtn" name="action" value="wp-refresh" title="Check again" aria-label="Check again">{{icon "refresh"}}</button></form></div></div>
{{if $w.Broken}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>WordPress does not start.</b> A plugin or theme may be broken, or the database cannot be reached.</div><a class="btn" href="/site?domain={{$d}}&tab=doctor">Open Site Doctor</a></div>{{end}}
<nav class="subtabs" aria-label="WordPress" style="padding-top:0">
  <a href="/site?domain={{$d}}&tab=wordpress"{{if eq $p "plugins"}} class="active" aria-current="page"{{end}}>Plugins</a>
  <a href="/site?domain={{$d}}&tab=wordpress&part=themes"{{if eq $p "themes"}} class="active" aria-current="page"{{end}}>Themes</a>
  <a href="/site?domain={{$d}}&tab=wordpress&part=users"{{if eq $p "users"}} class="active" aria-current="page"{{end}}>Users</a>
  <a href="/site?domain={{$d}}&tab=wordpress&part=tools"{{if eq $p "tools"}} class="active" aria-current="page"{{end}}>Tools</a></nav>
{{if eq $p "plugins"}}{{template "wpitems" (dict "Kind" "plugin" "Part" $p "D" $d "Items" $w.Plugins)}}
{{else if eq $p "themes"}}{{template "wpitems" (dict "Kind" "theme" "Part" $p "D" $d "Items" $w.Themes)}}
{{else if eq $p "users"}}<div class="card" style="padding:0;overflow-x:auto"><table><thead><tr><th>Username</th><th>Email</th><th>Role</th><th></th></tr></thead><tbody>
  {{range $w.Users}}<tr><td><strong>{{.Login}}</strong></td><td class="muted">{{.Email}}</td><td>{{.Roles}}</td>
    <td class="right-col"><form method="post" action="/site-tool" data-busy="Changing…" data-confirm="Give {{.Login}} a new password? The old one stops working."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="users"><input type="hidden" name="user" value="{{.ID}}"><input type="hidden" name="login" value="{{.Login}}"><button class="btn mini" name="action" value="wp-user-password">{{icon "key"}} New password</button></form></td></tr>
  {{else}}<tr><td colspan="4" class="muted">WordPress did not name any users.</td></tr>{{end}}</tbody></table></div>
{{else}}
<div class="pk-box">
  <div class="doc-row"><div class="grow"><b>Planned posts and tasks</b><p>hostQ starts them every five minutes, also when nobody visits the website.</p></div><span class="badge ok">{{icon "check"}} on</span></div>
  <div class="doc-row"><div class="grow"><b>Refresh cache and links</b><p>For changes that do not show up, or pages that are "not found" while the front page works.</p></div>
    <form method="post" action="/site-tool" data-busy="Working…"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="tools"><button class="btn" name="action" value="wp-flush">Refresh</button></form></div>
  {{if $w.NewVersion}}<div class="doc-row"><div class="grow"><b>Update only WordPress</b><p>To {{$w.NewVersion}}. Plugins and themes stay as they are.</p></div>
    <form method="post" action="/site-tool" data-busy="Updating…"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="tools"><button class="btn" name="action" value="wp-core-update">Update WordPress</button></form></div>{{end}}
  <div class="doc-row"><div class="grow"><b>Address of the website</b><p>Changes it in the settings and inside all pages. Names you can use: {{range $i, $h := .WPHosts}}{{if $i}}, {{end}}{{$h}}{{end}}.</p></div>
    <form method="post" action="/site-tool" class="actions" data-busy="Changing…" data-confirm="Change the address of WordPress? Make a backup first. People who are signed in have to sign in again."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="part" value="tools"><input class="input" name="url" value="{{$w.URL}}" placeholder="https://{{$d}}" aria-label="New address" style="width:270px;max-width:100%" required><button class="btn" name="action" value="wp-address">Change</button></form></div>
</div>
{{if not .Customer}}{{template "wpcheck" .}}
<div class="pk-box"><div class="doc-row"><div class="grow"><b>Delete WordPress</b><p>Deletes the files of this website and the database that hostQ made for it. The website itself stays, empty.</p></div>
  <form method="post" action="/wordpress" data-type-name="{{$d}}" data-confirm="Delete WordPress on {{$d}}, with everything in its folder and its database? This cannot be undone."><input type="hidden" name="typed"><input type="hidden" name="domain" value="{{$d}}"><button class="btn danger" name="action" value="delete">{{icon "trash"}} Delete WordPress</button></form></div></div>{{end}}
{{end}}
{{else if not .NoCLI}}
<div class="card" style="max-width:760px"><h3>Install WordPress</h3><p class="muted">On {{$d}}, with its own database. The website must be empty.</p>
  <form method="post" action="/site-tool" data-busy="Installing WordPress…" data-hint="This takes about a minute."><input type="hidden" name="domain" value="{{$d}}">{{template "wpfields"}}
    <button class="btn primary" name="action" value="wp-install">{{icon "wordpress"}} Install WordPress</button></form></div>
{{end}}{{end}}

{{define "wpfields"}}<div class="row"><div class="field"><label for="wf-t">Name of the website</label><input class="input" id="wf-t" name="wp_title" placeholder="My website"></div>
  <div class="field"><label for="wf-e">Your email</label><input class="input" id="wf-e" name="wp_email" type="email" autocomplete="email" required></div></div>
<div class="row"><div class="field"><label for="wf-u">Username for WordPress</label><input class="input" id="wf-u" name="wp_user" autocapitalize="none" autocomplete="off" required></div>
  <div class="field"><label for="wf-p">Password, 10 characters or more</label><input class="input" id="wf-p" name="wp_pass" type="password" minlength="10" autocomplete="new-password" required></div></div>{{end}}

{{define "wpcheck"}}{{$d := .Site.Domain}}<div class="card"><div class="toolbar" style="margin:0"><div><h3>Check and repair files</h3><p class="muted" style="margin:4px 0 0">Compares WordPress and its plugins with the originals on wordpress.org, and can put altered files back. Your content and settings stay.</p></div>
  <form method="post" action="/malfix" data-busy="Checking…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="scan">{{if .Malfix}}Check again{{else}}Check files{{end}}</button></form></div>
{{with .Malfix}}<hr class="sep"><p class="muted">{{.When}}: {{.Summary}}</p>
  {{if and .CoreOK (eq (len .PluginsFailed) 0)}}<p><span class="badge ok">{{icon "check"}} clean</span> WordPress and every plugin that could be checked match the originals.</p>
  {{else}}{{if or (not .CoreOK) .CoreFailed}}<div class="doc-row"><div class="grow"><b>{{if .CoreFailed}}WordPress: {{len .CoreFailed}} altered{{else}}WordPress could not be checked{{end}}</b>{{if .CoreFailed}}<details><summary>Files</summary><pre class="pk-log">{{range .CoreFailed}}{{.}}
{{end}}</pre></details>{{end}}</div><form method="post" action="/malfix" data-busy="Repairing…" data-confirm="Download WordPress again and replace altered files? Themes, plugins, uploads and wp-config.php stay."><input type="hidden" name="domain" value="{{$d}}"><button class="btn mini" name="action" value="repair-core">Repair</button></form></div>{{end}}
  {{range $slug, $files := .PluginsFailed}}<div class="doc-row"><div class="grow"><b>{{$slug}}: {{len $files}} altered</b><details><summary>Files</summary><pre class="pk-log">{{range $files}}{{.}}
{{end}}</pre></details></div><form method="post" action="/malfix" data-busy="Repairing…" data-confirm="Download {{$slug}} again and replace altered files?"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="slug" value="{{$slug}}"><button class="btn mini" name="action" value="repair-plugin">Repair</button></form></div>{{end}}
  <form method="post" action="/malfix" style="margin-top:12px" data-busy="Repairing…" data-confirm="Download the same version of WordPress and of every altered plugin again? Files that somebody added are not removed."><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="repair-all">Repair everything</button></form>{{end}}{{end}}</div>{{end}}

{{define "t-cdb"}}{{$d := .Site.Domain}}
{{if .Created}}{{template "secret" (dict "Title" "Database made" "DB" .Created "User" .User "Pass" .Password)}}{{end}}
{{if .DBUser}}{{template "secret" (dict "Title" "New database password" "User" .DBUser "Pass" .DBPass)}}{{end}}
{{if not .PMA}}<p class="muted">phpMyAdmin is not installed on this server. Ask your administrator to enable it.</p>{{end}}
<div class="pk-toolbar"><button class="btn primary" type="button" data-click="openModal" data-arg="m-cdb">{{icon "plus"}} Add database</button><span class="muted">{{len .Databases}} of {{.MaxDBs}} used. The server name for your website's settings is localhost.</span></div>
{{range .Databases}}{{$db := .Name}}<div class="card"><div class="db-head"><div class="db-title">{{icon "database"}} <span class="mono">{{.Name}}</span></div>
    <form method="post" action="/site-tool" data-confirm="Delete the database {{.Name}}? Everything in it is lost."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="db" value="{{.Name}}"><button class="btn mini danger" name="action" value="db-delete">{{icon "trash"}} Delete</button></form></div>
  {{if .Users}}<table style="margin-top:8px"><tbody>{{range .Users}}<tr><td class="mono">{{.Login}}</td><td class="right-col"><div class="actions" style="justify-content:flex-end">
    {{if $.PMA}}<a class="btn mini" href="/pma-login?domain={{$d}}&db={{$db}}&user={{.Login}}" target="_blank" rel="noopener">{{icon "phpmyadmin"}} Open in phpMyAdmin</a>{{end}}
    <form method="post" action="/site-tool" data-confirm="Set a new password for {{.Login}}? Your website cannot reach the database until you put the new password in its settings."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="user" value="{{.Login}}"><button class="btn mini" name="action" value="db-password">{{icon "key"}} New password</button></form></div></td></tr>{{end}}</tbody></table>
  {{else}}<p class="muted">This database has no user.</p>{{end}}</div>
{{else}}<div class="card empty"><span class="eic">{{icon "database"}}</span><h3>No databases yet</h3><p>WordPress gets one by itself. Add one here for another app.</p></div>{{end}}
<div class="modal-bg" id="m-cdb"><div class="modal"><h3>Add database</h3><p class="muted">With a user and a password, shown once.</p>
  <form method="post" action="/site-tool"><input type="hidden" name="domain" value="{{$d}}"><div class="field"><label for="cd-n">Name</label><div class="actions" style="flex-wrap:nowrap"><span class="mono muted">{{.DBPrefix}}_</span><input class="input mono" id="cd-n" name="name" placeholder="shop" pattern="[A-Za-z0-9_]{1,24}" title="Letters, numbers and underscores" required></div></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-cdb">Cancel</button><button class="btn primary" name="action" value="db-create">Add database</button></div></form></div></div>
{{end}}

{{define "t-domains"}}{{$d := .Site.Domain}}
<div class="pk-box"><div class="pk-box-h">Names that open this website</div>
  <table><tbody>
    <tr><td class="mono">{{$d}}</td><td><span class="badge ok">primary</span></td><td></td></tr>
    <tr><td class="mono">www.{{$d}}</td><td class="muted">included automatically</td><td></td></tr>
    {{range .Aliases}}<tr><td class="mono">{{.}}</td><td class="muted">alias{{if $.NoHTTPS}}{{if has $.NoHTTPS .}}, without HTTPS{{end}}{{end}}</td><td class="right-col">
      <form method="post" action="/site-action" data-confirm="Remove {{.}} from {{$d}}? Visitors can no longer open the website with this name."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="alias" value="{{.}}"><button class="btn mini danger" name="action" value="alias-remove">{{icon "x"}} Remove</button></form></td></tr>{{end}}
  </tbody></table></div>
{{template "certmore" .}}
<div class="card"><h3>Add an alias</h3>
  <p class="muted">Another name that shows the same website. Point its DNS A record to this server. For HTTPS on the new name, renew the certificate on the HTTPS tab afterwards.</p>
  <form method="post" action="/site-action" data-busy="Adding…"><input type="hidden" name="domain" value="{{$d}}">
    <div class="row"><div class="field"><label for="al-n">Name</label><input class="input mono" id="al-n" name="alias" placeholder="example.org" required autocapitalize="none" autocomplete="off" pattern="[a-zA-Z0-9.-]+\.[a-zA-Z0-9-]{2,}"></div>
      <button class="btn primary" name="action" value="alias-add" style="align-self:flex-end">{{icon "plus"}} Add alias</button></div></form></div>
<div class="card"><h3>Subdomain or another domain</h3>
  <p class="muted">A name with its own files, such as <span class="mono">blog.{{$d}}</span>, is a website of its own.{{if and .Customer (not .SitesLeft)}} Ask your hosting provider to add one.{{end}}</p>
  {{if or (not .Customer) .SitesLeft}}<a class="btn" href="/sites/add">{{icon "plus"}} Add website</a>{{end}}</div>
{{end}}

{{define "certmore"}}{{if and .Customer .NoHTTPS}}<div class="pk-alert warn">{{icon "lock"}}<div class="grow"><b>Browsers warn visitors of {{range $i, $n := .NoHTTPS}}{{if $i}}, {{end}}{{$n}}{{end}}.</b> The certificate does not cover {{if gt (len .NoHTTPS) 1}}these names{{else}}this name{{end}} yet. The DNS must point to this server first.</div>
  <form method="post" action="/ssl" data-busy="Installing HTTPS…" data-hint="Let's Encrypt is checking the names. This usually takes less than a minute."><input type="hidden" name="domain" value="{{.Site.Domain}}"><button class="btn primary" name="action" value="issue">Add to the certificate</button></form></div>{{end}}{{end}}

{{define "t-scan"}}
  <div class="toolbar">
    <div class="muted">{{if .Scan}}Last scan {{.Scan.When}} · {{.Scan.Scanned}} files · {{.Scan.Took}}{{else}}No scans yet. Run one to inspect this site for malware patterns.{{end}}</div>
    <form method="post" action="/security" style="display:inline">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <button class="btn primary" name="action" value="scan">{{icon "shield"}} Run security scan</button>
    </form>
  </div>
  {{if .Scan}}
    <div class="grid">
      <div class="stat"><div class="label">{{icon "alert"}} Critical</div><div class="val"><span class="bad">{{.Scan.Critical}}</span></div><div class="sub">RCE / known webshell</div></div>
      <div class="stat"><div class="label">{{icon "alert"}} High</div><div class="val">{{.Scan.High}}</div><div class="sub">very suspicious patterns</div></div>
      <div class="stat"><div class="label">{{icon "info"}} Medium</div><div class="val">{{.Scan.Medium}}</div><div class="sub">worth a look</div></div>
      <div class="stat"><div class="label">{{icon "check"}} Scanned</div><div class="val">{{.Scan.Scanned}}</div><div class="sub">files in {{.Scan.Took}}</div></div>
    </div>
    {{if .Scan.Findings}}
    <div class="card" style="padding:0">
      <table>
        <thead><tr><th>Severity</th><th>File</th><th>Rule</th><th>Match</th><th>Modified</th><th class="right-col">Actions</th></tr></thead>
        <tbody>
          {{range .Scan.Findings}}<tr>
            <td>
              {{if eq .Severity "critical"}}<span class="badge bad">{{icon "alert"}} critical</span>
              {{else if eq .Severity "high"}}<span class="badge bad">{{icon "alert"}} high</span>
              {{else if eq .Severity "medium"}}<span class="badge warn">{{icon "info"}} medium</span>
              {{else}}<span class="badge">{{.Severity}}</span>{{end}}
            </td>
            <td class="mono" style="max-width:280px;overflow:hidden;text-overflow:ellipsis">{{.Path}}</td>
            <td><span class="badge">{{.Rule}}</span><div class="muted" style="margin-top:3px;font-size:11.5px">{{.Detail}}</div></td>
            <td class="mono muted" style="font-size:11.5px;max-width:340px;word-break:break-all">{{if .Match}}{{.Match}}{{else}}—{{end}}</td>
            <td class="muted">{{.Modified}}</td>
            <td class="right-col"><div class="actions" style="justify-content:flex-end">
              <form method="post" action="/security" style="display:inline" data-confirm="{{if $.Customer}}Take {{.Path}} out of the website? It is kept aside, and your hosting provider can put it back.{{else}}Quarantine this file? It will be moved to /var/backups/hostq/quarantine/{{$.Site.Domain}}/...{{end}}">
                <input type="hidden" name="domain" value="{{$.Site.Domain}}">
                <input type="hidden" {{if $.Customer}}name="rel" value="{{.Path}}"{{else}}name="abs" value="{{.AbsPath}}"{{end}}>
                <button class="btn mini" name="action" value="quarantine">{{icon "archive"}} Quarantine</button>
              </form>
              <form method="post" action="/security" style="display:inline" data-confirm="Permanently delete this file?">
                <input type="hidden" name="domain" value="{{$.Site.Domain}}">
                <input type="hidden" {{if $.Customer}}name="rel" value="{{.Path}}"{{else}}name="abs" value="{{.AbsPath}}"{{end}}>
                <button class="btn mini danger" name="action" value="delete">{{icon "trash"}}</button>
              </form>
            </div></td>
          </tr>{{end}}
        </tbody>
      </table>
    </div>
    {{else}}
      <div class="card empty">
        <div class="empty-ic">{{icon "check"}}</div>
        <div><h3 style="margin:0 0 4px;color:var(--ink)">Clean</h3><p class="muted" style="margin:0">No suspicious patterns found in {{.Scan.Scanned}} scanned files. Run again any time after a deploy or plugin install.</p></div>
      </div>
    {{end}}
  {{else}}
    <div class="card empty">
      <div class="empty-ic">{{icon "shield"}}</div>
      <div>
        <h3 style="margin:0 0 4px;color:var(--ink)">No scans yet</h3>
        <p class="muted" style="margin:0">The scanner walks every PHP / HTML / JS / .htaccess file{{if .Customer}} of this website{{else}} under <span class="mono">{{.Site.Root}}</span>{{end}} and checks them against a curated set of malware patterns (known webshells, eval-decode, RCE callbacks, hidden iframes, PHP in uploads, etc.).</p>
        <p class="muted" style="margin:6px 0 0">Findings can be <strong>quarantined</strong> ({{if .Customer}}taken out of the website and kept aside{{else}}moved to <span class="mono">/var/backups/hostq/quarantine/{{.Site.Domain}}/&lt;timestamp&gt;/</span>{{end}}) or deleted from this page.</p>
      </div>
    </div>
  {{end}}
{{end}}

{{define "grantmodal"}}{{if .DBLogins}}<div class="modal-bg" id="m-grant"><div class="modal"><h3>Give access to <span class="mono" id="gr-name"></span></h3>
  <p class="muted">The user can then read and change everything in this database. The access it already has stays.</p>
  <form method="post" action="/databases">{{with .Site}}{{if $.Tab}}<input type="hidden" name="site" value="{{$.Site.Domain}}">{{end}}{{end}}<input type="hidden" name="target" id="gr-db">
    <div class="field"><label for="gr-user">Database user</label><select class="input mono" id="gr-user" name="user">{{range .DBLogins}}<option>{{.}}</option>{{end}}</select></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-grant">Cancel</button><button class="btn primary" name="action" value="user-grant">Give access</button></div></form></div></div>
<script data-keep>function openGrant(db){ document.getElementById('gr-name').textContent=db; document.getElementById('gr-db').value=db; openModal('m-grant'); }</script>{{end}}{{end}}

{{define "t-web"}}{{$d := .Site.Domain}}
{{if .Customer}}{{$ap := eq .Site.Backend "apache"}}<div class="card"><h3>Web server program</h3>
  <p>{{if $ap}}This website runs on <b>Apache</b>, so <span class="mono">.htaccess</span> files work.{{else}}This website runs on <b>Nginx</b>, the faster choice. It does not read <span class="mono">.htaccess</span> files; Apache does.{{end}}</p>
  {{if and .MaySwitch (or $ap .ApacheOK)}}<form method="post" action="/site-action" data-busy="Switching…"><input type="hidden" name="domain" value="{{$d}}">
    {{if $ap}}<button class="btn" name="action" value="backend-nginx" data-confirm="Run {{$d}} on Nginx? Rules in .htaccess files stop working.">Switch to Nginx</button>
    {{else}}<button class="btn" name="action" value="backend-apache" data-confirm="Run {{$d}} on Apache? Page caching and your own Nginx rules rest while it does.">Switch to Apache</button>{{end}}</form>
  {{else}}<button class="btn" type="button" disabled>Switch to {{if $ap}}Nginx{{else}}Apache{{end}}</button>
  <p class="muted" style="margin:8px 0 0">{{if and (not $ap) (not .ApacheOK)}}Apache is not installed on this server.{{else}}This switch is not turned on for your account.{{end}} Ask your administrator to enable it.</p>{{end}}</div>{{end}}
<div class="card" style="padding:0"><div class="pk-box-h">Redirects</div>
  <table><thead><tr><th>Old address</th><th>Leads to</th><th></th></tr></thead><tbody>
  {{range .Web.Redirects}}<tr><td class="mono" style="overflow-wrap:anywhere">{{.From}}</td><td class="mono" style="overflow-wrap:anywhere">{{.To}}</td><td class="right-col">
    <form method="post" action="/site-tool" data-confirm="Remove the redirect of {{.From}}?"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="from" value="{{.From}}"><button class="btn mini danger" name="action" value="web-redirect-remove">{{icon "x"}} Remove</button></form></td></tr>
  {{else}}<tr><td colspan="3" class="muted">No redirects yet.</td></tr>{{end}}</tbody></table>
  <form method="post" action="/site-tool" style="padding:14px 16px"><input type="hidden" name="domain" value="{{$d}}">
    <div class="row"><div class="field"><label for="wr-from">Old address</label><input class="input mono" id="wr-from" name="from" placeholder="/old-page" required autocapitalize="none" autocomplete="off"></div>
      <div class="field"><label for="wr-to">New address</label><input class="input mono" id="wr-to" name="to" placeholder="/new-page" required autocapitalize="none" autocomplete="off"></div>
      <button class="btn primary" name="action" value="web-redirect-add" style="align-self:flex-end">{{icon "plus"}} Add redirect</button></div>
    <p class="muted" style="margin:8px 0 0">To move a whole folder, end both with a star: <span class="mono">/old/*</span> to <span class="mono">/new/*</span>. Another website works too: <span class="mono">https://example.org/</span>. Browsers remember a redirect for a long time.</p></form></div>
<form method="post" action="/site-tool" data-busy="Saving…"><input type="hidden" name="domain" value="{{$d}}">
<div class="card"><h3>Protection</h3>
  <label class="pk-check"><input type="checkbox" name="guarduploads" value="1" {{if not .Web.UploadPHP}}checked{{end}}> <span><b>Block programs in uploads</b><br><span class="muted">Uploads are pictures and documents. A PHP file among them is nearly always from a hacker.</span></span></label>
  <label class="pk-check"><input type="checkbox" name="guardlogins" value="1" {{if not .Web.FreeLogins}}checked{{end}}> <span><b>Slow down password guessing</b><br><span class="muted">WordPress accepts ten logins at once from one address, then one every ten seconds.</span></span></label>
  <label class="pk-check"><input type="checkbox" name="headers" value="1" {{if .Web.Headers}}checked{{end}}> <span><b>Security headers</b><br><span class="muted">Other websites cannot show yours inside a frame, and browsers do not guess file types.</span></span></label>
  <label class="pk-check"><input type="checkbox" name="hsts" value="1" {{if .Web.HSTS}}checked{{end}}> <span><b>Always use HTTPS</b><br><span class="muted">Browsers open the website only with HTTPS for one year, even if you turn this off again.{{if not .Site.SSL}} This starts once HTTPS is on.{{end}}</span></span></label>
  <label class="pk-check"><input type="checkbox" name="noxmlrpc" value="1" {{if .Web.NoXMLRPC}}checked{{end}}> <span><b>Block xmlrpc.php</b><br><span class="muted">Attackers use it to guess WordPress passwords. The WordPress app and Jetpack need it.</span></span></label>
  <label class="pk-check"><input type="checkbox" name="hotlink" value="1" {{if .Web.Hotlink}}checked{{end}}> <span><b>Protect images and videos</b><br><span class="muted">Other websites cannot show them in their pages and use up your traffic.</span></span></label>
  <div class="field" style="margin-top:14px"><label for="wr-ips">Blocked visitors</label><textarea class="input mono" id="wr-ips" name="blocked" rows="3" spellcheck="false" placeholder="203.0.113.7">{{range .Web.Blocked}}{{.}}
{{end}}</textarea><p class="muted" style="margin:6px 0 0">One address or range in each line.{{if .YourIP}} Your own address is <span class="mono">{{.YourIP}}</span>: do not block it.{{end}}</p></div>
  <button class="btn primary" name="action" value="web-save">{{icon "check"}} Save</button></div></form>
{{template "filtercard" .}}
{{template "guardcard" .}}
<div class="card"><h3>Your own Nginx rules</h3>
  {{if eq .Site.Backend "apache"}}<p class="muted">This website runs on Apache, so these rules rest. Use an <span class="mono">.htaccess</span> file instead.</p>{{end}}
  <p class="muted">hostQ checks every line, and Nginx tests it before it is used. If something is wrong, the old rules stay. You can use <span class="mono">rewrite</span>, <span class="mono">return</span>, <span class="mono">location</span>, <span class="mono">if</span>, <span class="mono">try_files</span>, <span class="mono">add_header</span>, <span class="mono">expires</span>, <span class="mono">error_page</span>, <span class="mono">allow</span> and <span class="mono">deny</span>.</p>
  <form method="post" action="/site-tool" data-busy="Checking…"><input type="hidden" name="domain" value="{{$d}}">
    <textarea class="input mono" name="rules" rows="9" spellcheck="false" aria-label="Nginx rules" placeholder="rewrite ^/shop/([^/]+)/?$ /index.php?route=shop&amp;cat=$1 last;

location /downloads/ {
    expires 7d;
}">{{.Web.Rules}}</textarea>
    <button class="btn primary" name="action" value="web-rules" style="margin-top:10px">{{icon "check"}} Check and save</button></form></div>
{{end}}

{{define "missing"}}{{.Missing}} is not installed on this server. {{if .Customer}}Ask your administrator to enable it.{{else}}<a href="/services">Open Services</a>{{end}}{{end}}

{{define "startcard"}}<label class="mode-card{{if .On}} checked{{end}}{{if .Missing}} off{{end}}"><input type="radio" name="mode" value="{{.V}}"{{if .On}} checked{{end}}{{if .Missing}} disabled{{end}} data-change="pickMode"><span class="mode-ic">{{icon .I}}</span><span class="mode-title">{{.N}}</span><span class="mode-desc">{{if .Missing}}{{template "missing" .}}{{else}}{{.Text}}{{end}}</span></label>{{end}}

{{define "starters"}}<div class="mode-row big">
  {{template "startcard" (dict "V" "blank" "I" "folder" "N" "Start from scratch" "Text" "A starter page you replace with your own files." "On" true)}}
  {{template "startcard" (dict "V" "wordpress" "I" "wordpress" "N" "Install WordPress" "Text" "Database and admin account included, ready to sign in." "Customer" .Customer "Missing" (missing "wp"))}}
  {{template "startcard" (dict "V" "laravel" "I" "laravel" "N" "Install Laravel" "Text" "A new project with its database and settings in place." "Customer" .Customer "Missing" (missing "composer"))}}
</div>{{end}}

{{define "sitestart"}}{{if .Blank}}{{$d := .Site.Domain}}{{$wp := missing "wp"}}{{$lv := missing "composer"}}<div class="pk-box"><div class="pk-box-h">This website is empty. What should it be?</div><div class="pk-box-b"><div class="mode-row big" style="margin:0">
  {{if $wp}}<div class="mode-card off"><span class="mode-ic">{{icon "wordpress"}}</span><span class="mode-title">Install WordPress</span><span class="mode-desc">{{template "missing" (dict "Missing" $wp "Customer" .Customer)}}</span></div>
  {{else}}<a class="mode-card" href="/site?domain={{$d}}&tab=wordpress"><span class="mode-ic">{{icon "wordpress"}}</span><span class="mode-title">Install WordPress</span><span class="mode-desc">Database and admin account included, ready to sign in.</span></a>{{end}}
  {{if $lv}}<div class="mode-card off"><span class="mode-ic">{{icon "laravel"}}</span><span class="mode-title">Install Laravel</span><span class="mode-desc">{{template "missing" (dict "Missing" $lv "Customer" .Customer)}}</span></div>
  {{else}}<form method="post" action="/site-tool" data-busy="Installing Laravel…" data-hint="This takes a few minutes. You can leave this page open." data-confirm="Install Laravel on {{$d}}?"><input type="hidden" name="domain" value="{{$d}}"><button class="mode-card" name="action" value="app-laravel"><span class="mode-ic">{{icon "laravel"}}</span><span class="mode-title">Install Laravel</span><span class="mode-desc">A new project with its database and settings in place.</span></button></form>{{end}}
  <a class="mode-card" href="/files?path=/{{$d}}/htdocs"><span class="mode-ic">{{icon "upload"}}</span><span class="mode-title">Upload your files</span><span class="mode-desc">Open the file manager and replace the starter page.</span></a>
</div></div></div>{{end}}{{end}}

{{define "c-siteadd"}}
<div class="page-head"><div><h1>Add website</h1><p>You can add {{.SitesLeft}} more.</p></div></div>
<form method="post" action="/sites/add" class="card" data-busy="Making the website…" data-hint="WordPress takes about a minute, Laravel a few.">
  <h3>How do you want to start?</h3>
  {{template "starters" .}}
  <div class="field"><label for="ns-d">Domain</label><input class="input" id="ns-d" name="domain" placeholder="example.com" autocapitalize="none" autocomplete="off" required><span class="muted" style="font-size:13px">A name you own. Its DNS must point to this server before visitors can open it.</span></div>
  <fieldset class="pick" id="ns-wp" hidden disabled>{{template "wpfields"}}</fieldset>
  <button class="btn primary">Add website</button></form>
<script>
function pickMode(){ document.querySelectorAll('.mode-card').forEach(function(c){ c.classList.toggle('checked', c.querySelector('input').checked); });
  var on=document.querySelector('[name=mode]:checked').value==='wordpress', f=document.getElementById('ns-wp'); f.hidden=!on; f.disabled=!on; }
</script>
{{end}}
`

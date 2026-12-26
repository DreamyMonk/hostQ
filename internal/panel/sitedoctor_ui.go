package panel

const doctorTemplates = `
{{define "docfix"}}{{if .F.Link}}<a class="btn{{if .F.Primary}} primary{{end}}" href="{{.F.Link}}">{{.F.Label}}</a>
{{else}}<form method="post" action="/site-doctor" data-busy="Working…"{{if .F.Confirm}} data-confirm="{{.F.Confirm}}"{{end}}><input type="hidden" name="domain" value="{{.D}}"><input type="hidden" name="value" value="{{.F.Value}}"><button class="btn{{if .F.Primary}} primary{{end}}" name="action" value="{{.F.Action}}">{{.F.Label}}</button></form>{{end}}{{end}}

{{define "sitedoctor"}}{{$d := .Site.Domain}}
{{if .NewPass}}<div class="pk-alert ok" role="status">{{icon "check"}}<div class="grow"><b>New WordPress password for {{.NewUser}}</b><div>Copy it now. It is not shown again.</div><div class="mono" style="margin-top:4px">{{.NewPass}}</div></div></div>{{end}}
<div class="pk-toolbar"><form method="post" action="/site-doctor" data-busy="Checking…" data-hint="This takes up to a minute."><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="check">{{icon "activity"}} {{if .Report}}Check again{{else}}Check this website{{end}}</button></form>
  <span class="muted">{{if .Report}}Checked {{.Report.When.Format "Jan 2, 15:04"}}.{{else}}Looks for the usual problems. Checking changes nothing.{{end}}</span></div>
{{with .Report}}<div class="pk-box"><div class="pk-box-h">{{if .Bad}}{{.Bad}} thing{{if gt .Bad 1}}s{{end}} to look at{{else}}No problems found{{end}}</div>
  {{range .Checks}}{{if ne .Level "ok"}}<div class="doc-row {{.Level}}"><span class="doc-ic" aria-hidden="true">{{if eq .Level "info"}}{{icon "info"}}{{else}}{{icon "alert"}}{{end}}</span>
    <div class="grow"><b>{{.Title}}</b><p>{{.Text}}</p>{{if .Detail}}<details><summary>Details</summary><pre class="pk-log">{{.Detail}}</pre></details>{{end}}</div>
    {{if .Fixes}}<div class="actions">{{range .Fixes}}{{template "docfix" (dict "F" . "D" $d)}}{{end}}</div>{{end}}</div>{{end}}{{end}}
  <div class="doc-good">{{range .Checks}}{{if eq .Level "ok"}}<span>{{icon "check"}}{{.Title}}</span>{{end}}{{end}}</div>
</div>{{end}}

{{if .HasWP}}<div class="pk-box"><div class="pk-box-h">Locked out of WordPress?</div><div class="pk-box-b">
  <p style="margin-top:0">Sign in without a password, or give an administrator a new one.</p>
  <div class="actions"><form method="post" action="/site-action" target="_blank" rel="noopener"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="wp-login">{{icon "wordpress"}} Sign in to WordPress</button></form></div>
  {{with .Report}}{{if .Admins}}<table style="margin-top:12px"><tbody>{{range .Admins}}<tr><td><b>{{.Login}}</b></td><td class="muted">{{.Email}}</td><td class="right-col"><form method="post" action="/site-doctor" data-busy="Changing…" data-confirm="Give {{.Login}} a new password? The old one stops working."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="value" value="{{.ID}}"><button class="btn mini" name="action" value="password">New password</button></form></td></tr>{{end}}</tbody></table>{{end}}{{end}}
</div></div>{{end}}

<div class="pk-box"><div class="pk-box-h">Uploads, memory and time limits</div><div class="pk-box-b">
  <p style="margin-top:0">For messages such as "exceeds the maximum upload size", "allowed memory size exhausted" or a time-out during an import.</p>
  <div class="halves">{{range .Presets}}<div class="preset"><b>{{.Name}}</b><p>{{.For}}</p>
    <form method="post" action="/site-doctor" data-busy="Applying…" data-confirm="Use the limits of {{.Name}} for {{$d}}? Uploads {{index .Values "upload_max_filesize"}}, memory {{index .Values "memory_limit"}}, time {{index .Values "max_execution_time"}} seconds. Your other PHP settings stay."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="value" value="{{.ID}}"><button class="btn" name="action" value="php-preset">Use these limits</button></form></div>{{end}}</div>
</div></div>

<div class="pk-box"><div class="pk-box-h">Other repairs</div>
  <div class="doc-row"><div class="grow"><b>File permissions</b><p>For "permission denied", or updates that ask for FTP details. Folders become 755 and files 644, only inside this website. Links are not followed.</p></div>
    <form method="post" action="/site-doctor" data-busy="Resetting…" data-confirm="Reset the owner and permissions of every file of {{$d}}? The contents do not change."><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="permissions">Reset permissions</button></form></div>
  <div class="doc-row"><div class="grow"><b>Broken links</b><p>For pages that show "404 not found" while the front page works. Checks and writes the link rules again.</p></div>
    <form method="post" action="/site-doctor" data-busy="Repairing…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="permalinks">Repair the links</button></form></div>
  {{if .HasWP}}{{$on := false}}{{with .Report}}{{$on = .Debug}}{{end}}<div class="doc-row"><div class="grow"><b>White screen without a message</b><p>Records error details in a file that visitors cannot open. Nothing is shown on the website.</p></div>
    <form method="post" action="/site-doctor" data-busy="Working…"><input type="hidden" name="domain" value="{{$d}}">{{if $on}}<button class="btn" name="action" value="debug-off">Stop recording</button>{{else}}<button class="btn" name="action" value="debug-on">Record error details</button>{{end}}</form></div>{{end}}
</div>

{{if not .Customer}}<div class="pk-box"><div class="pk-box-h">Disk space of this server <span class="muted" style="font-size:13px;font-weight:400">{{.DiskUsed}} of {{.DiskTotal}} used ({{.DiskPercent}}%)</span></div>
  {{if .Clean}}<table><tbody>{{range .Clean}}<tr><td>{{.Name}}</td><td class="right-col">{{.Human}}</td></tr>{{end}}</tbody></table>
  <div class="pk-box-b"><form method="post" action="/site-doctor" data-busy="Cleaning…" data-confirm="Remove the files in this list? Websites, databases and backups are not touched."><input type="hidden" name="domain" value="{{$d}}"><button class="btn{{if gt .DiskPercent 80}} primary{{end}}" name="action" value="clean">{{icon "trash"}} Clean up</button></form></div>
  {{else}}<div class="pk-box-b muted">There is nothing to clean up.</div>{{end}}</div>{{end}}
{{end}}
`

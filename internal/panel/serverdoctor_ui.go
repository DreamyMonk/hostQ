package panel

const serverDoctorTemplates = `
{{define "srvmode"}}<form method="post" action="/server-doctor"><input type="hidden" name="action" value="mode"><button class="mode-card{{if eq .Now .Is}} on{{end}}" name="value" value="{{.Is}}" aria-pressed="{{if eq .Now .Is}}true{{else}}false{{end}}"><b>{{.Name}}</b><span>{{.Text}}</span></button></form>{{end}}

{{define "serverdoctor"}}
<div class="page-head"><div><h1>Server Doctor</h1><p>Looks after the web server, PHP, the database and the disk. Site Doctor does the same for one website.</p></div>
  <div class="actions"><form method="post" action="/server-doctor" data-busy="Checking…"><button class="btn primary" name="action" value="check">{{icon "activity"}} Check now</button></form></div></div>

<div class="mode-cards" role="group" aria-label="What Server Doctor may do">
  {{template "srvmode" (dict "Now" .Heal.Mode "Is" "auto" "Name" "Automatic" "Text" "Looks every minute and repairs by itself.")}}
  {{template "srvmode" (dict "Now" .Heal.Mode "Is" "ask" "Name" "Ask first" "Text" "Looks every minute. Repairs only when you press Repair.")}}
  {{template "srvmode" (dict "Now" .Heal.Mode "Is" "off" "Name" "Off" "Text" "Does not look and repairs nothing.")}}
</div>

{{with .Report}}<div class="pk-box"><div class="pk-box-h">{{if .Bad}}{{.Bad}} thing{{if gt .Bad 1}}s{{end}} to look at{{else}}Everything is working{{end}} <span class="muted" style="font-size:13px;font-weight:400">Checked {{.When.Format "Jan 2, 15:04"}}</span></div>
  {{range .Checks}}{{if ne .Level "ok"}}<div class="doc-row {{.Level}}"><span class="doc-ic" aria-hidden="true">{{if eq .Level "info"}}{{icon "info"}}{{else}}{{icon "alert"}}{{end}}</span>
    <div class="grow"><b>{{.Title}}</b><p>{{.Text}}</p>{{if .Detail}}<details><summary>Details</summary><pre class="pk-log">{{.Detail}}</pre></details>{{end}}</div>
    {{if .Fixes}}<div class="actions">{{range .Fixes}}{{if .Link}}<a class="btn{{if .Primary}} primary{{end}}" href="{{.Link}}">{{.Label}}</a>
      {{else}}<form method="post" action="/server-doctor" data-busy="Working…" data-hint="This can take a minute."{{if .Confirm}} data-confirm="{{.Confirm}}"{{end}}><input type="hidden" name="value" value="{{.Value}}"><button class="btn{{if .Primary}} primary{{end}}" name="action" value="{{.Action}}">{{.Label}}</button></form>{{end}}{{end}}</div>{{end}}</div>{{end}}{{end}}
  <div class="doc-good">{{range .Checks}}{{if eq .Level "ok"}}<span>{{icon "check"}}{{.Title}}</span>{{end}}{{end}}</div>
</div>{{else}}<div class="pk-box"><div class="pk-box-b muted">{{if eq .Heal.Mode "off"}}Server Doctor is off. Check now looks once and repairs nothing.{{else}}The first look follows within a minute.{{end}}</div></div>{{end}}

<div class="pk-alert {{if .AlertsBad}}bad{{else}}info{{end}}">{{icon "mail"}}<div class="grow">{{if .AlertsBad}}<b>Alerts do not reach you.</b> {{.AlertsBad}}{{else if .Alerts}}<b>Alerts are on.</b> hostQ writes to you when something needs you.{{else}}<b>Not here every day?</b> hostQ can write to you by email or Telegram when something needs you.{{end}}</div><a class="btn" href="/alerts">{{if .Alerts}}Change{{else}}Set up alerts{{end}}</a></div>

<div class="pk-box"><div class="pk-box-h">What was repaired</div>
  {{if .Heal.List}}<table><tbody>{{range .Heal.List}}<tr><td style="white-space:nowrap" class="muted">{{.When.Format "Jan 2, 15:04"}}</td><td><b>{{.What}}</b>{{if .Note}}<div class="muted">{{.Note}}</div>{{end}}</td><td class="right-col">{{if .OK}}<span class="ok">Repaired</span>{{else}}<span class="bad">Failed</span>{{end}}</td></tr>{{end}}</tbody></table>
  {{else}}<div class="pk-box-b muted">Nothing yet. That is good news.</div>{{end}}</div>

<div class="pk-box"><div class="pk-box-h">What it does, and what it never does</div><div class="pk-box-b">
  <p style="margin-top:0"><b>Repairs:</b> services that crashed, a web server that no longer answers, a mistake in the settings of one website that keeps Nginx off, lost connections to PHP, missing system folders, a disk that is {{.DiskFull}}% full, and the renewal of certificates when it is off.</p>
  <p style="margin-bottom:0"><b>Never touches:</b> the files and databases of websites, the firewall, old log files, and services that somebody stopped on purpose. After {{.Tries}} failed attempts it waits an hour before the next one. It cannot repair broken hardware, or a server that is too small.</p></div></div>
{{end}}
`

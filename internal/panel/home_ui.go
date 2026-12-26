package panel

// homeTemplates is the start page, with the small parts that many pages use: the
// question "Why?" behind a short notice, the button that copies, and the switch.
const homeTemplates = `
{{define "why"}}<button type="button" class="why" data-click="toggleWhy" data-self aria-expanded="false">Why?</button><div class="why-text" hidden>{{.}}</div>{{end}}

{{/* copy puts one value on the clipboard. T is the value, N what it is. */}}
{{define "copy"}}<button type="button" class="copy" data-click="copyText" data-arg="{{.T}}" data-self title="Copy the {{.N}}" aria-label="Copy the {{.N}}">{{icon "copy"}}</button>{{end}}

{{/* switch sends A when it is turned on and B when it is turned off. */}}
{{define "switch"}}<form method="post" action="{{.To}}" class="sw-form"><input type="hidden" name="domain" value="{{.D}}"><button class="sw" role="switch" aria-checked="{{if .On}}true{{else}}false{{end}}" aria-label="{{.N}}" name="action" value="{{if .On}}{{.B}}{{else}}{{.A}}{{end}}"><i></i></button></form>{{end}}

{{define "noswap"}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>This server has no swap.</b> {{template "why" "Without swap, a busy moment or an update can run out of memory and stop a service. hostQ can set aside 2 GB of disk for it."}}</div>
  <form method="post" action="/monitoring" data-busy="Adding swap…"><button class="btn" name="action" value="swap">Add 2 GB swap</button></form></div>{{end}}

{{define "dashboard"}}
<div class="page-head home-head"><div><h1>{{.Stats.Hostname}}</h1>
  <div class="facts-line"><span>Running for {{.Stats.Uptime}}</span>{{with .IP}}<span><span class="mono">{{.}}</span>{{template "copy" (dict "T" . "N" "IP address")}}</span>{{end}}{{with .OS}}<span>{{.}}</span>{{end}}</div></div>
  <div class="actions"><a class="btn primary" href="/sites/add">{{icon "plus"}} Add website</a></div></div>
{{if .News}}{{template "news" .}}{{end}}
<div class="notices">
{{with .Stack}}{{if gt .Bad 0}}
<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>Nginx or PHP needs {{.Bad}} security fix{{if ne .Bad 1}}es{{end}}.</b> {{template "why" "Attacks against these versions are public, so update soon."}}</div><a class="btn primary" href="/security-updates">Review and update</a></div>
{{else if gt .Warn 0}}
<div class="pk-alert warn">{{icon "info"}}<div class="grow"><b>{{.Warn}} security recommendation{{if ne .Warn 1}}s{{end}}</b> for Nginx and PHP.</div><a class="btn" href="/security-updates">Review</a></div>
{{end}}{{end}}
{{range .Trouble}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Title}}.</b> {{.Text}}</div><a class="btn primary" href="/server-doctor">Open Server Doctor</a></div>{{end}}
{{if .Crashes}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>A part of hostQ crashed.</b> {{template "why" "The panel and your websites kept running. A report helps to fix it, and nothing is sent unless you do it."}}</div><a class="btn" href="/support">Look at the report</a></div>{{end}}
{{if .Repaired}}<div class="pk-alert ok">{{icon "check"}}<div class="grow"><b>The server repaired itself.</b> {{(index .Repaired 0).What}}{{if gt (len .Repaired) 1}} and {{add (len .Repaired) -1}} more{{end}} in the last 24 hours.</div><a class="btn" href="/server-doctor">See what happened</a></div>{{end}}
{{if .SetupNew}}<div class="pk-alert">{{icon "shield"}}<div class="grow"><b>Protect this server.</b> {{template "why" "Security setup goes through it step by step and shows what is already done."}}</div><a class="btn" href="/security-setup">Start</a></div>
{{else if .Direct}}<div class="pk-alert">{{icon "lock"}}<div class="grow"><b>Give the panel its own address.</b> {{template "why" "With a hostname and a free certificate the browser stops warning, and you can close the setup port."}}</div><a class="btn" href="/account">Set it up</a></div>{{end}}
{{if .NoSwap}}{{template "noswap"}}{{end}}
{{if .Untuned}}<div class="pk-alert">{{icon "activity"}}<div class="grow"><b>{{.Untuned}}</b> {{template "why" "hostQ can divide the memory between PHP, the database and the rest, so that they all fit. Nothing changes until you press the button there."}}</div><a class="btn" href="/performance">Look at it</a></div>{{end}}
</div>

<div class="home-top">
  {{template "graphs" (dict "Domain" "" "Home" true "Memory" (print .Stats.MemUsed " of " .Stats.MemTotal) "Load" .Stats.LoadAvg "Cores" .Stats.CPUCount)}}
  <div class="home-side">
    <div class="vital"><span>Disk</span><b>{{.Stats.DiskPercent}}%</b><small>{{.Stats.DiskUsed}} of {{.Stats.DiskTotal}}</small><div class="meter"><i {{if gt .Stats.DiskPercent 89}}class="high" {{end}}style="width:{{.Stats.DiskPercent}}%"></i></div></div>
    <a class="vital" href="/sites"><span>Websites</span><b>{{len .Sites}}</b><small>{{if .Offline}}{{.Offline}} suspended{{else if .Sites}}All active{{else}}None yet{{end}}</small></a>
  </div>
</div>

<div class="cols">
<div style="min-width:0">
  {{if .Sites}}{{template "sitelist" .Sites}}{{else}}{{template "nosites"}}{{end}}
</div>
<aside style="min-width:0">
  <div class="pk-box">
    <div class="pk-box-h">Services <a href="/services">Manage</a></div>
    <div class="pk-box-b tight">
      {{$n := 0}}{{range .Services}}{{if and .Installed .Service}}{{$n = 1}}<div class="pk-stack-row"><span class="nm">{{.Name}}</span>{{if .Active}}<span class="state on">Running</span>{{else}}<span class="state off">Stopped</span>{{end}}</div>{{end}}{{end}}
      {{if eq $n 0}}<p class="muted" style="margin:8px 0">Nothing is installed yet. <a href="/services">Choose services</a></p>{{end}}
    </div>
  </div>
  <div class="pk-box">
    <div class="pk-box-h">Nginx and PHP security <a href="/security-updates">Details</a></div>
    <div class="pk-box-b tight">
      {{with .Stack}}{{range .Items}}<div class="pk-stack-row"><span class="nm">{{.Name}}</span><span class="v">{{.Installed}}</span><span class="badge {{.Level}}">{{.Status}}</span></div>{{end}}
      {{else}}<p class="muted" style="margin:8px 0">Checking the installed versions…</p>{{end}}
    </div>
  </div>
</aside>
</div>
{{end}}

{{define "audit"}}
<div class="page-head"><div><h1>Activity Log</h1><p>The last 200 things done in this panel, newest first.</p></div>
  {{if gt (len .Entries) 8}}<div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find in the log" aria-label="Find in the log" data-find="#log tr"></div>{{end}}</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>When</th><th>What</th><th>About</th></tr></thead>
    <tbody id="log">
      {{range .Entries}}<tr>
        <td class="muted" style="white-space:nowrap">{{.When}}</td>
        <td><span class="act{{if .Bad}} bad{{else if ne .Status "success"}} busy{{end}}" title="{{.Code}}">{{.Text}}</span></td>
        <td class="muted" style="overflow-wrap:anywhere">{{.About}}</td>
      </tr>{{else}}<tr><td colspan="3" class="muted">Nothing has happened yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}
`

package panel

// cloudflareTemplates is the Cloudflare page of a website, for the
// administrator and for customers.
const cloudflareTemplates = `
{{define "cf-fields"}}{{$r := .R}}<div class="row"><div class="field"><label>Name<input class="input mono" name="name" value="{{if $r}}{{$r.Name}}{{end}}" placeholder="@ or www" required autocapitalize="none" autocomplete="off"></label></div>
  <div class="field" style="flex:2 1 240px"><label>Value<input class="input mono" name="content" value="{{if $r}}{{$r.Text}}{{end}}" required autocapitalize="none" autocomplete="off"></label></div>
  {{if or (not $r) (eq .Type "MX")}}<div class="field" style="flex:0 1 110px"><label>Priority<input class="input" name="priority" inputmode="numeric" value="{{if $r}}{{$r.Prio}}{{else}}10{{end}}"></label></div>{{end}}</div>
  {{if or (not $r) (eq .Type "A" "AAAA" "CNAME")}}<label class="pk-check"><input type="checkbox" name="proxied" value="1"{{if $r}}{{if $r.Orange}} checked{{end}}{{end}}> <span>Through Cloudflare (orange cloud)<br><span class="muted">For websites. Leave it off for mail servers and other programs.</span></span></label>{{end}}{{end}}

{{define "t-cf"}}{{$d := .Site.Domain}}{{$c := .CF}}
{{if not $c.On}}
<div class="card"><h3>{{icon "cloudflare"}} Connect Cloudflare</h3>
  <p>For websites that use Cloudflare. You can then clear its cache, fix endless redirects, change DNS and turn on Under Attack mode here, without opening Cloudflare.</p>
  {{if $c.Others}}<form method="post" action="/site-tool" data-busy="Connecting…"><input type="hidden" name="domain" value="{{$d}}">
    <div class="field"><label for="cf-from">Use the token of another website</label><select class="input" id="cf-from" name="from">{{range $c.Others}}<option>{{.}}</option>{{end}}</select></div>
    <button class="btn primary" name="action" value="cf-connect">Connect with this token</button></form>
  <h3 style="margin-top:22px">Or use a new token</h3>{{end}}
  <ol class="steps"><li><a href="{{$c.TokenURL}}" target="_blank" rel="noopener noreferrer">Open the token page at Cloudflare</a>. Most permissions are already chosen.</li>
    <li>Add one more permission: <b>Zone</b>, <b>Cache Rules</b>, <b>Edit</b>.</li>
    <li>Under <b>Zone Resources</b>, choose only the domain of this website.</li>
    <li>Create the token, copy it and paste it here. Never use the Global API Key.</li></ol>
  <form method="post" action="/site-tool" data-busy="Connecting…"><input type="hidden" name="domain" value="{{$d}}">
    <div class="field"><label for="cf-token">API token</label><input class="input mono" type="password" id="cf-token" name="token" required autocomplete="off" spellcheck="false"></div>
    <button class="btn primary" name="action" value="cf-connect">Connect {{$d}}</button></form>
  <p class="muted" style="margin:12px 0 0">The token is kept on this server in a file that only the system administrator can read. It is not shown again.</p></div>
{{else}}
{{if $c.Err}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>Cloudflare did not answer as expected.</b> {{$c.Err}} You can disconnect below and connect again with a new token.</div></div>{{end}}
{{if $c.Problem}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>Under Attack mode could not be turned off in time.</b> {{$c.Problem}}. Press Turn off now, or turn it off at Cloudflare.</div></div>{{end}}
{{if $c.SSLBad}}<div class="pk-alert bad" id="ssl">{{icon "alert"}}<div class="grow"><b>Cloudflare's SSL mode is {{$c.SSLName}}.</b> This is the usual cause of "too many redirects".{{if not .Site.SSL}} Install HTTPS on this website first.{{else if not $c.Whole}} Ask your administrator to change it.{{end}}</div>
  {{if and .Site.SSL $c.Whole}}<form method="post" action="/site-tool" data-busy="Changing…" data-confirm="Use Full (strict) for all of {{$c.Zone}}? Every website of this domain behind Cloudflare then needs a valid certificate."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="value" value="strict"><button class="btn primary" name="action" value="cf-ssl">Switch to Full (strict)</button></form>{{end}}</div>{{end}}

<div class="card"><h3>{{icon "cloudflare"}} {{$c.Zone}} is connected</h3>
  <table class="kv"><tbody>
    <tr><td>This website goes through Cloudflare</td><td>{{if $c.Orange}}Yes{{else}}No. Turn on the orange cloud of its DNS record below.{{end}}</td></tr>
    <tr><td>SSL mode</td><td>{{with $c.SSLName}}{{.}}{{else}}Not known{{end}}{{if and (eq $c.SSL "full") .Site.SSL $c.Whole}}
      <form method="post" action="/site-tool" style="display:inline-block;margin-left:10px" data-confirm="Use Full (strict) for all of {{$c.Zone}}? Every website of this domain behind Cloudflare then needs a valid certificate."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="value" value="strict"><button class="btn mini" name="action" value="cf-ssl">Switch to Full (strict)</button></form>{{end}}</td></tr></tbody></table>
  <div class="actions" style="margin-top:14px"><form method="post" action="/site-action" data-busy="Clearing…"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="back" value="cloudflare"><button class="btn primary" name="action" value="purge-cache">{{icon "refresh"}} Clear cache</button></form>
    <span class="muted">Clears this server and Cloudflare together.</span></div></div>

<div class="card"><h3>{{icon "shield"}} Under Attack mode {{if $c.Attack}}<span class="badge bad">on</span>{{else}}<span class="badge">off</span>{{end}}</h3>
  <p>Visitors see a short check before the website opens, which stops floods of fake visitors. Use it only during an attack: payment messages, apps and search engines can be stopped too.</p>
  {{if $c.Attack}}<p>{{if $c.Until}}It turns itself off at <b>{{$c.Until}}</b>.{{else}}It was turned on at Cloudflare, so hostQ does not turn it off by itself.{{end}}</p>{{end}}
  {{if $c.Whole}}<div class="actions">
    <form method="post" action="/site-tool" data-busy="Turning on…" data-confirm="Turn on Under Attack mode for all of {{$c.Zone}}? It turns itself off after one hour."><input type="hidden" name="domain" value="{{$d}}"><button class="btn{{if not $c.Attack}} danger solid{{end}}" name="action" value="cf-attack-on">{{if $c.Attack}}One hour from now{{else}}Turn on for one hour{{end}}</button></form>
    {{if $c.Attack}}<form method="post" action="/site-tool" data-busy="Turning off…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="cf-attack-off">Turn off now</button></form>{{end}}</div>
  {{else}}<p class="muted">This counts for all of {{$c.Zone}}. Ask your administrator to turn it on.</p>{{end}}</div>

<div class="card"><h3>{{icon "layers"}} Keep pages at Cloudflare {{if $c.Edge}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge">off</span>{{end}}</h3>
  <p>Cloudflare answers visitors from a place near them, and this server has less work. Pages are kept for ten minutes. People who are signed in or have something in their basket always get a fresh page. After a change, press Clear cache to show it at once.</p>
  {{if and $c.Edge $c.EdgeMissing}}<p class="muted">Nothing is kept at the moment. {{$c.EdgeMissing}}</p>{{end}}
  {{if $c.Edge}}<form method="post" action="/site-tool" data-busy="Turning off…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn" name="action" value="cf-edge-off">Turn off</button></form>
  {{else if $c.EdgeMissing}}<p class="muted">{{$c.EdgeMissing}}</p>
  {{else}}<form method="post" action="/site-tool" data-busy="Turning on…"><input type="hidden" name="domain" value="{{$d}}"><button class="btn primary" name="action" value="cf-edge-on">Turn on</button></form>{{end}}</div>

<div class="card" id="dns"><h3>{{icon "globe"}} Point {{$d}} to this server</h3>
  {{if $c.PlanErr}}<p class="muted">{{$c.PlanErr}}</p>
  {{else if $c.Plan}}<p>These records change. Mail (MX) and TXT records stay as they are.</p>
  <table><thead><tr><th>Name</th><th>Now</th><th>After</th></tr></thead><tbody>{{range $c.Plan}}<tr><td class="mono" style="overflow-wrap:anywhere">{{.Name}}</td><td class="mono" style="overflow-wrap:anywhere">{{with .Old}}{{.}}{{else}}nothing{{end}}</td><td class="mono" style="overflow-wrap:anywhere">{{if .New}}{{.New}}{{if .Orange}} (through Cloudflare){{end}}{{else}}deleted{{end}}</td></tr>{{end}}</tbody></table>
  <form method="post" action="/site-tool" style="margin-top:12px" data-busy="Changing DNS…" data-confirm="Make these changes? Visitors of {{$d}} then come to this server."><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="plan" value="{{$c.PlanKey}}"><button class="btn primary" name="action" value="cf-dns-point">Point the domain here</button></form>
  {{else if not $c.Err}}<p>{{icon "check"}} It already points here.</p>{{end}}</div>

<div class="card" style="padding:0"><div class="pk-box-h">DNS records</div>
  <table><thead><tr><th>Type</th><th style="width:28%">Name</th><th>Value</th><th></th></tr></thead><tbody>
  {{range $c.Records}}<tr><td><b>{{.Type}}</b></td><td class="mono" style="overflow-wrap:anywhere">{{.Name}}</td>
    <td class="mono" style="overflow-wrap:anywhere">{{if eq .Type "MX"}}{{.Prio}} {{end}}{{.Text}}{{if .Orange}} <span class="badge">Cloudflare</span>{{end}}
      <details style="margin-top:6px"><summary>Change</summary>
        <form method="post" action="/site-tool" style="margin-top:8px" data-busy="Saving…"{{if eq .Type "MX" "TXT"}} data-confirm="Save this {{.Type}} record? A wrong value can stop your mail."{{end}}><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="id" value="{{.ID}}"><input type="hidden" name="type" value="{{.Type}}">
          {{template "cf-fields" (dict "R" . "Type" .Type)}}<button class="btn primary mini" name="action" value="cf-dns-save">Save</button></form></details></td>
    <td class="right-col"><form method="post" action="/site-tool" data-confirm="Delete the {{.Type}} record of {{.Name}} ({{.Text}})? {{if eq .Type "MX" "TXT"}}Your mail can stop working.{{else}}This name can stop working.{{end}}"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="cf-dns-delete">{{icon "trash"}} Delete</button></form></td></tr>
  {{else}}<tr><td colspan="4" class="muted">No records to show.</td></tr>{{end}}</tbody></table>
  <form method="post" action="/site-tool" style="padding:14px 16px" data-busy="Adding…"><input type="hidden" name="domain" value="{{$d}}"><h3>Add a record</h3>
    <div class="field" style="max-width:320px"><label for="cf-type">Type</label><select class="input" id="cf-type" name="type"><option value="A">A: a server's IPv4 address</option><option value="AAAA">AAAA: a server's IPv6 address</option><option value="CNAME">CNAME: another name</option><option value="MX">MX: where mail goes</option><option value="TXT">TXT: text, such as a proof of ownership</option></select></div>
    {{template "cf-fields" (dict)}}<p class="muted">Priority counts only for MX.</p><button class="btn primary" name="action" value="cf-dns-save">{{icon "plus"}} Add record</button></form></div>

<div class="card"><h3>Disconnect</h3>
  {{if $c.Mine}}<p class="muted">hostQ forgets the token. Your DNS records stay.</p><form method="post" action="/site-tool" data-busy="Disconnecting…" data-confirm="Disconnect {{$d}} from Cloudflare?"><input type="hidden" name="domain" value="{{$d}}"><button class="btn danger" name="action" value="cf-disconnect">Disconnect</button></form>
  {{else}}<p class="muted">Somebody else connected this website. Ask your administrator to change it.</p>{{end}}</div>
{{end}}{{end}}
`

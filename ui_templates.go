package main

import "html/template"

// icon returns a small inline SVG for the given Lucide icon name.
// We embed a curated subset to avoid an external CDN call and stay within CSP.
func icon(name string) template.HTML {
	if brandIcons[name] != "" { // a real product keeps its own logo
		return brandSVG(name, "18")
	}
	if svg, ok := lucideIcons[name]; ok {
		return template.HTML(svg)
	}
	return template.HTML(lucideIcons["circle"])
}

// Lucide-licensed SVG paths (ISC). 18x18, stroke=currentColor, strokeWidth=2.
var lucideIcons = map[string]string{
	"layout":     svg(`<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18"/><path d="M9 21V9"/>`),
	"globe":      svg(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`),
	"folder":     svg(`<path d="M4 5a2 2 0 0 1 2-2h4l2 3h6a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/>`),
	"folderOpen": svg(`<path d="M3 7a2 2 0 0 1 2-2h4l2 3h8a2 2 0 0 1 2 2v1H5a2 2 0 0 0-2 2z"/><path d="M3 13l1.5 6a1 1 0 0 0 1 .8h13a1 1 0 0 0 1-.8L21 13z"/>`),
	"file":       svg(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/>`),
	"database":   svg(`<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v6c0 1.7 4 3 9 3s9-1.3 9-3V5"/><path d="M3 11v6c0 1.7 4 3 9 3s9-1.3 9-3v-6"/>`),
	"shield":     svg(`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`),
	"cpu":        svg(`<rect x="4" y="4" width="16" height="16" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 1v3M15 1v3M9 20v3M15 20v3M1 9h3M1 15h3M20 9h3M20 15h3"/>`),
	"clock":      svg(`<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`),
	"settings":   svg(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.36.16.65.46.81.79.16.33.21.7.13 1.06"/>`),
	"server":     svg(`<rect x="2" y="3" width="20" height="8" rx="2"/><rect x="2" y="13" width="20" height="8" rx="2"/><path d="M6 7h.01M6 17h.01"/>`),
	"archive":    svg(`<rect x="2" y="3" width="20" height="5" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`),
	"users":      svg(`<path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>`),
	"logout":     svg(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="M16 17l5-5-5-5"/><path d="M21 12H9"/>`),
	"plus":       svg(`<path d="M12 5v14M5 12h14"/>`),
	"trash":      svg(`<polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`),
	"edit":       svg(`<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4z"/>`),
	"copy":       svg(`<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`),
	"move":       svg(`<path d="M5 9l-3 3 3 3M9 5l3-3 3 3M15 19l-3 3-3-3M19 9l3 3-3 3M2 12h20M12 2v20"/>`),
	"download":   svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><path d="M12 15V3"/>`),
	"upload":     svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><path d="M12 3v12"/>`),
	"refresh":    svg(`<polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/>`),
	"check":      svg(`<polyline points="20 6 9 17 4 12"/>`),
	"x":          svg(`<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`),
	"chevronUp":  svg(`<polyline points="18 15 12 9 6 15"/>`),
	"chevron":    svg(`<polyline points="9 18 15 12 9 6"/>`),
	"home":       svg(`<path d="M3 9l9-7 9 7v11a2 2 0 0 1-2 2h-4v-7h-6v7H5a2 2 0 0 1-2-2z"/>`),
	"key":        svg(`<path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4"/>`),
	"info":       svg(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>`),
	"alert":      svg(`<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4M12 17h.01"/>`),
	"power":      svg(`<path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/>`),
	"play":       svg(`<polygon points="5 3 19 12 5 21 5 3"/>`),
	"stop":       svg(`<rect x="6" y="6" width="12" height="12" rx="1"/>`),
	"terminal":   svg(`<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>`),
	"mail":       svg(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="m22 7-10 6L2 7"/>`),
	"box":        svg(`<path d="M21 16V8l-9-5-9 5v8l9 5z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>`),
	"hardDrive":  svg(`<line x1="22" y1="12" x2="2" y2="12"/><path d="M5.45 5.11L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><line x1="6" y1="16" x2="6.01" y2="16"/>`),
	"doctor":     svg(`<path d="M11 2v2"/><path d="M5 2v2"/><path d="M5 3H4a2 2 0 0 0-2 2v4a6 6 0 0 0 12 0V5a2 2 0 0 0-2-2h-1"/><path d="M8 15a6 6 0 0 0 12 0v-3"/><circle cx="20" cy="10" r="2"/>`),
	"activity":   svg(`<polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>`),
	"circle":     svg(`<circle cx="12" cy="12" r="9"/>`),
	"code":       svg(`<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>`),
	"layers":     svg(`<polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/>`),
	"search":     svg(`<circle cx="11" cy="11" r="8"/><path d="M21 21l-4.35-4.35"/>`),
	"external":   svg(`<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/>`),
	"lock":       svg(`<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`),
	"bar":        svg(`<path d="M12 20V10M18 20V4M6 20v-4"/>`),
	"sliders":    svg(`<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>`),
	"moon":       svg(`<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>`),
	"menu":       svg(`<path d="M4 6h16M4 12h16M4 18h16"/>`),
	"more":       svg(`<circle cx="12" cy="5" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="12" cy="19" r="1"/>`),
	"collapse":   svg(`<path d="M11 17l-5-5 5-5M18 17l-5-5 5-5"/>`),
}

func svg(inner string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
}

const layoutTemplate = styleTemplates + `
{{define "layout"}}<!doctype html>
<html lang="en"><head>
<link rel="icon" type="image/svg+xml" href="` + logoIcon + `">
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>hostQ — {{.Title}}</title>
{{template "styles"}}
<script>
// Before the first paint, so the page never flashes the wrong theme or menu.
(function(d){
  var get=function(k){ try{ return localStorage.getItem(k); }catch(e){ return null; } };
  d.dataset.theme=get('hostq-theme')||(matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light');
  if(get('hostq-nav')==='mini') d.dataset.nav='mini';
  // The menu of a phone stays open while somebody changes between Website and Admin.
  try{ if(sessionStorage.getItem('hostq-menu')){ sessionStorage.removeItem('hostq-menu'); if(matchMedia('(max-width:900px)').matches) d.dataset.drawer='open'; } }catch(e){}
})(document.documentElement);
</script>
</head><body{{if .Nav}}{{if .Nav.Domain}} data-site="{{.Nav.Domain}}"{{end}}{{end}}>
{{if eq .View "login"}}
  {{template "login" .}}
{{else if eq .View "updating"}}
  {{template "updating" .}}
{{else}}
<div class="shell">
  <aside class="side" id="side">
    <a class="brand" href="/">{{template "logo" .}}</a>
    <div class="side-scroll">
{{if not .Customer}}<nav class="seg in-side" aria-label="Area">{{template "seg" .}}</nav>{{end}}
{{range .Nav.Groups}}    <div class="navgroup">{{.Name}}</div>
    <nav class="nav" aria-label="{{.Name}}">{{range .Items}}
      <a href="{{.Href}}" title="{{.Name}}"{{if .On}} class="active" aria-current="page"{{end}}>{{icon .Icon}}<span>{{.Name}}</span>{{if .Count}}<span class="cnt{{if not .Bad}} up{{end}}">{{.Count}}</span>{{end}}</a>{{end}}
    </nav>
{{end}}    </div>
    <div class="side-foot"><span>{{if .Customer}}{{else}}hostQ {{.Version}}{{end}}</span><button type="button" data-click="toggleNav" title="Collapse or expand the menu" aria-label="Collapse or expand the menu">{{icon "collapse"}}</button></div>
  </aside>
  <div class="scrim" data-click="closeDrawer"></div>
  <main class="main">
    <header class="topbar">
      <button type="button" class="iconbtn burger" data-click="openDrawer" aria-label="Open the menu" aria-controls="side">{{icon "menu"}}</button>
      <button type="button" class="pk-search" data-click="openPalette">{{icon "search"}}<span>Search</span><span class="kbd">Ctrl K</span></button>
      {{template "switcher" .}}
      <div class="right">
        {{if not .Customer}}<nav class="seg" aria-label="Area">{{template "seg" .}}</nav>{{else if and .SitesLeft (ne .View "c-siteadd")}}<a class="btn primary top-new" href="/sites/add{{with .Nav.Domain}}?site={{.}}{{end}}" title="Add website">{{icon "plus"}}<span>Add website</span></a>{{end}}
        {{if .Updates}}<a class="iconbtn" href="/updates" title="{{.Updates}} hostQ update{{if gt .Updates 1}}s{{end}} available" aria-label="Updates">{{icon "download"}}<span class="n">{{.Updates}}</span></a>{{end}}
        <button type="button" class="iconbtn" id="themeBtn" data-click="toggleTheme" title="Light or dark theme" aria-label="Light or dark theme">{{icon "moon"}}</button>
        <details class="menu">
          <summary class="pk-user"><span class="av">{{if .Customer}}{{printf "%.1s" .Customer}}{{else}}A{{end}}</span><span>{{if .Customer}}{{.Customer}}{{else}}Administrator{{end}}</span>{{icon "chevron"}}</summary>
          <div class="menu-pop">{{if .Customer}}<a href="/account{{with .Nav.Domain}}?site={{.}}{{end}}">{{icon "key"}} Change password</a>{{else}}<a href="/account">{{icon "key"}} Account and password</a><a href="/?news=1">{{icon "info"}} What's new</a><a href="/audit">{{icon "activity"}} Activity log</a>{{end}}<hr><a href="/logout">{{icon "logout"}} Sign out</a></div>
        </details>
      </div>
    </header>
    <div class="content">
      {{if .Nav.Domain}}{{else if .Customer}}
      {{else if ne .View "dashboard"}}<nav class="pk-crumb" aria-label="Breadcrumb"><a href="/">Home</a>{{if eq .View "siteadd"}}<span class="sep">›</span><a href="/sites">Websites</a>{{end}}</nav>{{end}}
      {{if eq .View "dashboard"}}{{template "dashboard" .}}
      {{else if eq .View "sites"}}{{template "sites" .}}
      {{else if eq .View "site"}}{{template "site" .}}
      {{else if eq .View "backups"}}{{template "backups" .}}
      {{else if eq .View "wordpress"}}{{template "wordpress" .}}
      {{else if eq .View "files"}}{{template "files" .}}
      {{else if eq .View "databases"}}{{template "databases" .}}
      {{else if eq .View "php"}}{{template "php" .}}
      {{else if eq .View "ssl"}}{{template "ssl" .}}
      {{else if eq .View "services"}}{{template "services" .}}
      {{else if eq .View "cron"}}{{template "cron" .}}
      {{else if eq .View "account"}}{{template "account" .}}
      {{else if eq .View "audit"}}{{template "audit" .}}
      {{else if eq .View "redis"}}{{template "redis" .}}
      {{else if eq .View "firewall"}}{{template "firewall" .}}
      {{else if eq .View "monitoring"}}{{template "monitoring" .}}
      {{else if eq .View "performance"}}{{template "performance" .}}
      {{else if eq .View "serverdoctor"}}{{template "serverdoctor" .}}
      {{else if eq .View "alerts"}}{{template "alerts" .}}
      {{else if eq .View "fileedit"}}{{template "fileedit" .}}
      {{else if eq .View "siteadd"}}{{template "siteadd" .}}
      {{else if eq .View "updates"}}{{template "updates" .}}{{else if eq .View "support"}}{{template "support" .}}
      {{else if eq .View "secsetup"}}{{template "secsetup" .}}
      {{else if eq .View "secupdates"}}{{template "secupdates" .}}
      {{else if eq .View "backupstorage"}}{{template "backupstorage" .}}
      {{else if eq .View "customers"}}{{template "customers" .}}
      {{else if eq .View "c-home"}}{{template "c-home" .}}
      {{else if eq .View "c-site"}}{{template "c-site" .}}
      {{else if eq .View "c-siteadd"}}{{template "c-siteadd" .}}
      {{else if eq .View "c-account"}}{{template "c-account" .}}
      {{end}}
    </div>
  </main>
</div>
<div id="toasts" class="toasts" aria-live="polite"></div>

<!-- Cmd+K command palette -->
<div class="modal-bg mid" id="hq-confirm"><div class="modal" role="alertdialog" aria-labelledby="hq-ct" aria-describedby="hq-cm">
  <h3 id="hq-ct"></h3><p id="hq-cm"></p>
  <div class="field" id="hq-ctype" hidden><label for="hq-cword">Type <b class="mono" id="hq-cname"></b> to confirm</label><input class="input mono" id="hq-cword" autocomplete="off" autocapitalize="none" autocorrect="off" spellcheck="false"></div>
  <div class="modal-foot"><button type="button" class="btn" id="hq-cno">Cancel</button><button type="button" class="btn" id="hq-cyes"></button></div>
</div></div>
<div class="modal-bg mid" id="palette">
  <div class="modal palette" role="dialog" aria-label="Quick search">
    <input class="input palette-input" id="paletteInput" placeholder="Search websites and pages" aria-label="Search websites and pages" autocomplete="off">
    <div class="palette-list" id="paletteList"></div>
    <div class="palette-foot"><span><span class="kbd">↑↓</span> navigate</span><span><span class="kbd">↵</span> open</span><span><span class="kbd">esc</span> close</span></div>
  </div>
</div>
<div id="palette-data" hidden>
{{if .Nav.Domain}}{{range .Nav.Groups}}{{range .Items}}<a data-cat="{{$.Nav.Domain}}" href="{{.Href}}">{{.Name}}</a>{{end}}{{end}}{{end}}
{{if .Customer}}  <a data-cat="Pages" data-icon="key" href="/account">Change password</a>
{{else}}  <a data-cat="Pages" data-icon="layout" href="/">Home</a>
  <a data-cat="Pages" data-icon="globe" href="/sites">Websites &amp; Domains</a>
  <a data-cat="Pages" data-icon="plus" href="/sites/add">Add a website</a>
  <a data-cat="Pages" data-icon="bar" href="/monitoring">Monitoring</a>
  <a data-cat="Pages" data-icon="doctor" href="/server-doctor">Server Doctor (repairs the server)</a>
  <a data-cat="Pages" data-icon="mail" href="/alerts">Alerts (email and Telegram)</a>
  <a data-cat="Pages" data-icon="cpu" href="/performance">Performance (memory and tuning)</a>
  <a data-cat="Pages" data-icon="folder" href="/files?path=/">File manager</a>
  <a data-cat="Pages" data-icon="server" href="/services">Services</a>
  <a data-cat="Pages" data-icon="clock" href="/cron">Scheduled Tasks</a>
  <a data-cat="Pages" data-icon="cpu" href="/php">PHP versions</a>
  <a data-cat="Pages" data-icon="activity" href="/redis">Redis cache</a>
  <a data-cat="Pages" data-icon="database" href="/databases">Databases</a>
  <a data-cat="Pages" data-icon="wordpress" href="/wordpress">WordPress</a>
  <a data-cat="Pages" data-icon="shield" href="/ssl">SSL/TLS Certificates</a>
  <a data-cat="Admin" data-icon="archive" href="/backup-storage">Backup storage (S3, R2, Google Drive, OneDrive)</a>
  <a data-cat="Admin" data-icon="shield" href="/security-setup">Security setup, step by step</a>
  <a data-cat="Admin" data-icon="info" href="/?news=1">What is new in hostQ</a>
  <a data-cat="Admin" data-icon="shield" href="/security-updates">Security updates (Nginx / PHP CVEs)</a>
  <a data-cat="Admin" data-icon="download" href="/updates">Updates (hostQ version)</a>
  <a data-cat="Admin" data-icon="info" href="/support">Send a report, help and diagnostics</a>
  <a data-cat="Admin" data-icon="shield" href="/firewall">Firewall</a>
  <a data-cat="Admin" data-icon="users" href="/customers">Customers</a>
  <a data-cat="Admin" data-icon="users" href="/account">Account &amp; Access</a>
  <a data-cat="Admin" data-icon="activity" href="/audit">Activity Log</a>
  <a data-cat="Admin" data-icon="logout" href="/logout">Sign out</a>
{{end}}  {{range .PaletteSites}}<a data-cat="Websites" data-icon="globe" href="/site?domain={{.Domain}}">{{.Domain}}</a>{{end}}
</div>

<script data-shared>
function remember(k,v){ try{ localStorage.setItem(k,v); }catch(e){} }
function toggleTheme(){
  var d=document.documentElement, cur=d.dataset.theme==='dark'?'light':'dark';
  d.dataset.theme=cur; remember('hostq-theme',cur);
}
// "Website" in the top bar goes back to the website that was open last.
(function(){
  var last=document.body.dataset.site;
  if(last){ remember('hostq-site',last); return; }
  try{ last=localStorage.getItem('hostq-site'); }catch(e){}
  if(!last) return;
  var known=Array.prototype.some.call(document.querySelectorAll('.switch [data-domain]'),function(a){ return a.dataset.domain===last; });
  if(known) document.querySelectorAll('.seg-site').forEach(function(a){ a.href='/site?domain='+encodeURIComponent(last); });
})();
// Menu: narrow or wide on a computer, a sliding panel on a phone.
function toggleNav(){
  var d=document.documentElement, mini=d.dataset.nav!=='mini';
  if(mini) d.dataset.nav='mini'; else delete d.dataset.nav;
  remember('hostq-nav',mini?'mini':'');
}
function openDrawer(){ document.documentElement.dataset.drawer='open'; var a=document.querySelector('.side .nav a.active')||document.querySelector('.side a'); if(a) a.focus(); }
document.querySelectorAll('.seg.in-side a').forEach(function(a){ a.addEventListener('click',function(){
  // The list of websites is the place to choose one, so the menu must not cover it.
  if(a.pathname==='/sites'||a.classList.contains('on')) return;
  try{ sessionStorage.setItem('hostq-menu','1'); }catch(e){}
}); });
// The raw tools of a website stay folded away until asked for.
function closeDrawer(){ if(document.documentElement.dataset.drawer){ delete document.documentElement.dataset.drawer; document.querySelector('.burger').focus(); } }
// Drop-down menus close when you click elsewhere or press Escape.
document.addEventListener('click',function(e){ document.querySelectorAll('.menu[open]').forEach(function(m){ if(!m.contains(e.target)) m.open=false; }); });
document.addEventListener('keydown',function(e){ if(e.key!=='Escape') return; document.querySelectorAll('.menu[open]').forEach(function(m){ m.open=false; m.querySelector('summary').focus(); }); closeDrawer(); });

// Cmd+K palette
var paletteItems=[], paletteIndex=0;
function buildPalette(){
  var data=document.getElementById('palette-data');
  if(!data) return;
  paletteItems = Array.prototype.slice.call(data.querySelectorAll('a')).map(function(a){
    return {label:a.textContent.trim(), cat:a.dataset.cat||'', href:a.getAttribute('href'), icon:a.dataset.icon||''};
  });
}
function renderPalette(q){
  q = (q||'').trim().toLowerCase();
  var list = document.getElementById('paletteList');
  list.innerHTML = '';
  var filtered = paletteItems;
  if(q){
    filtered = paletteItems.filter(function(it){ return it.label.toLowerCase().indexOf(q)>=0 || it.cat.toLowerCase().indexOf(q)>=0; });
  }
  if(filtered.length===0){
    list.innerHTML = '<div class="palette-empty">No matches</div>';
    paletteIndex = -1; return;
  }
  paletteIndex = 0;
  var byCat = {};
  filtered.forEach(function(it,i){ (byCat[it.cat] = byCat[it.cat]||[]).push({it:it,i:i}); });
  Object.keys(byCat).forEach(function(cat){
    var h=document.createElement('div'); h.className='palette-cat'; h.textContent=cat; list.appendChild(h);
    byCat[cat].forEach(function(entry){
      var row=document.createElement('a'); row.className='palette-row'; row.href=entry.it.href;
      row.innerHTML='<span class="palette-label">'+escapeHtml(entry.it.label)+'</span><span class="palette-hint">'+escapeHtml(entry.it.cat)+'</span>';
      row.dataset.idx = entry.i;
      list.appendChild(row);
    });
  });
  highlightRow();
}
function escapeHtml(s){ return s.replace(/[&<>"]/g, function(c){ return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]; }); }
function highlightRow(){
  var rows = document.querySelectorAll('#paletteList .palette-row');
  rows.forEach(function(r,i){ r.classList.toggle('on', i===paletteIndex); });
  if(rows[paletteIndex]) rows[paletteIndex].scrollIntoView({block:'nearest'});
}
function openPalette(){
  if(!paletteItems.length) buildPalette();
  var bg=document.getElementById('palette'); bg.classList.add('show');
  var inp=document.getElementById('paletteInput'); inp.value=''; renderPalette('');
  inp.focus();
}
function closePalette(){ document.getElementById('palette').classList.remove('show'); }
document.addEventListener('keydown',function(e){
  var k=(e.key||'').toLowerCase();
  if((e.ctrlKey||e.metaKey) && k==='k'){ e.preventDefault(); openPalette(); return; }
  var open = document.getElementById('palette') && document.getElementById('palette').classList.contains('show');
  if(!open) return;
  if(k==='escape'){ closePalette(); return; }
  var rows = document.querySelectorAll('#paletteList .palette-row');
  if(k==='arrowdown'){ e.preventDefault(); paletteIndex=Math.min(rows.length-1,paletteIndex+1); highlightRow(); }
  else if(k==='arrowup'){ e.preventDefault(); paletteIndex=Math.max(0,paletteIndex-1); highlightRow(); }
  else if(k==='enter'){ e.preventDefault(); if(rows[paletteIndex]) window.location = rows[paletteIndex].getAttribute('href'); }
});
document.addEventListener('input',function(e){
  if(e.target && e.target.id==='paletteInput') renderPalette(e.target.value);
});
// Websites: a row unfolds to show its tools, and stays open next time.
(function(){
  var KEY='hostq-open';
  function saved(){ try{ return JSON.parse(localStorage.getItem(KEY))||[]; }catch(e){ return []; } }
  function set(item,open){ item.classList.toggle('open',open); item.querySelector('.twist').setAttribute('aria-expanded',open); }
  var items=document.querySelectorAll('.site-item'), list=saved();
  items.forEach(function(i){ if(items.length===1||list.indexOf(i.dataset.domain)>=0) set(i,true); });
  document.addEventListener('click',function(e){
    var row=e.target.closest('.site-row');
    if(!row||e.target.closest('a,.btn')) return;
    var item=row.parentNode, open=!item.classList.contains('open'), d=item.dataset.domain;
    set(item,open);
    var l=saved().filter(function(x){ return x!==d; }); if(open) l.push(d);
    remember(KEY,JSON.stringify(l.slice(-20)));
  });
})();
// Search boxes above lists: data-find holds the selector of the rows.
document.addEventListener('input',function(e){
  var sel=e.target.getAttribute&&e.target.getAttribute('data-find'); if(!sel) return;
  var q=e.target.value.trim().toLowerCase(), shown=0;
  document.querySelectorAll(sel).forEach(function(r){ var hit=(r.dataset.domain||r.textContent).toLowerCase().indexOf(q)>=0; r.hidden=!hit; if(hit) shown++; });
  var none=document.getElementById(e.target.getAttribute('aria-describedby')); if(none) none.hidden=shown>0;
});
</script>

<script data-shared>
// Toast system: also shown for ?output= flash redirects, then URL is cleaned.
function toast(msg, kind){
  var c=document.getElementById('toasts'); if(!c) return;
  var el=document.createElement('div');
  el.className='toast '+(kind||'info');
  var dot=document.createElement('span'); dot.className='dot';
  var body=document.createElement('div'); body.className='msg'; body.textContent=msg;
  var x=document.createElement('button'); x.className='x'; x.type='button'; x.innerHTML='&times;';
  x.addEventListener('click',function(){ dismiss(el); });
  el.appendChild(dot); el.appendChild(body); el.appendChild(x);
  c.appendChild(el);
  requestAnimationFrame(function(){ el.classList.add('show'); });
  // Errors stay until they are closed, so the reason can be read.
  if(kind!=='bad') setTimeout(function(){ dismiss(el); }, 6000);
}
function dismiss(el){ if(!el) return; el.classList.remove('show'); setTimeout(function(){ if(el.parentNode){ el.parentNode.removeChild(el); } }, 280); }
(function(){
  try{
    var p=new URLSearchParams(location.search);
    var out=p.get('output');
    if(out){
      var kind=/fail|invalid|error|cannot|could not|unable|denied|kept:|unknown|incorrect|do not match|not (found|installed|changed|switched|blocked|on this server|managed)|at least \d|^enter |first\.$/i.test(out) ? 'bad' : 'ok';
      toast(out, kind);
      p.delete('output');
      var q=p.toString();
      history.replaceState({}, '', location.pathname + (q?'?'+q:''));
    }
  }catch(e){}
})();
// Ask before anything destructive, inside the page. Resolves to true or false.
// word is what somebody has to type first, for things that cannot be undone.
function hqConfirm(question,go,danger,word){
  return new Promise(function(done){
    var yes=document.getElementById('hq-cyes'), no=document.getElementById('hq-cno'), bg=document.getElementById('hq-confirm');
    // The first sentence is the question, the rest explains it.
    var m=/^(.+?[?.!])\s+([\s\S]+)$/.exec(question);
    document.getElementById('hq-ct').textContent=m?m[1]:question;
    document.getElementById('hq-cm').textContent=m?m[2]:''; 
    yes.textContent=go||'Continue'; yes.className='btn '+(danger?'danger solid':'primary');
    var box=document.getElementById('hq-ctype'), typed=document.getElementById('hq-cword');
    var right=function(){ return !word||typed.value.trim().toLowerCase()===word.toLowerCase(); };
    box.hidden=!word; typed.value=''; document.getElementById('hq-cname').textContent=word||''; yes.disabled=!right();
    typed.oninput=function(){ yes.disabled=!right(); };
    typed.onkeydown=function(e){ if(e.key==='Enter'){ e.preventDefault(); if(right()) yes.click(); } };
    var answer=false;
    yes.onclick=function(){ if(!right()) return; answer=true; closeModal('hq-confirm'); };
    no.onclick=function(){ closeModal('hq-confirm'); };
    bg.hqClosed=function(){ bg.hqClosed=null; done(answer); };
    openModal('hq-confirm'); (word?typed:no).focus();
  });
}
document.addEventListener('submit',function(e){
  var f=e.target, b=e.submitter, m=(b&&b.getAttribute('data-confirm'))||f.getAttribute('data-confirm');
  if(!m) return;
  if(f.hqSure){ f.hqSure=false; return; }
  e.preventDefault();
  var word=f.getAttribute('data-type-name');
  var label=b?(b.textContent.trim()||b.getAttribute('aria-label')||b.title):'';
  hqConfirm(m,label||'Continue',b&&b.classList.contains('danger'),word).then(function(ok){
    if(!ok) return;
    if(word&&f.elements.typed) f.elements.typed.value=document.getElementById('hq-cword').value;
    f.hqSure=true; if(b) f.requestSubmit(b); else f.requestSubmit();
  });
});
// Side panels and dialogs. Ones marked "persistent" survive a click outside
// and Escape, so an upload in progress cannot be hidden by accident.
var hqLast=[];
// Buttons name what they do in data-click; the browser refuses code in the page.
// This runs first, before a menu that the button is in closes itself.
var hqActions={};
['click','change'].forEach(function(kind){
  document.addEventListener(kind,function(e){
    var el=e.target.closest&&e.target.closest('[data-'+kind+']'); if(!el||el.disabled) return;
    var name=el.dataset[kind], fn=hqActions[name]||window[name], args=[];
    if(typeof fn!=='function') return;
    if(el.dataset.arg!==undefined) args.push(el.dataset.arg);
    if(el.dataset.self!==undefined) args.push(el);
    if(el.dataset.stop!==undefined) e.preventDefault();
    fn.apply(null,args);
  },true);
});
function openModal(id){
  var el=document.getElementById(id); if(!el||el.classList.contains('show')) return;
  hqLast.push(document.activeElement); el.classList.add('show');
  var first=el.querySelector('input:not([type=hidden]):not([readonly]),select,textarea'); if(first) first.focus();
}
function closeModal(id){
  var el=document.getElementById(id); if(!el||!el.classList.contains('show')) return;
  el.classList.remove('show');
  var back=hqLast.pop(); if(back&&back.isConnected&&back.focus) back.focus();
  if(el.hqClosed) el.hqClosed();
}
function topModal(){ var l=Array.prototype.filter.call(document.querySelectorAll('.modal-bg.show'),function(m){ return m.id!=='palette'; }); l.sort(function(a,b){ return a.classList.contains('mid')-b.classList.contains('mid'); }); return l[l.length-1]; }
document.querySelectorAll('.modal-bg').forEach(function(bg){
  var m=bg.querySelector('.modal'); if(!m.getAttribute('role')) m.setAttribute('role','dialog'); m.setAttribute('aria-modal','true');
  if(bg.classList.contains('persistent')||bg.id==='palette'||bg.id==='hq-confirm') return;
  var h=m.querySelector('h3'); if(h){ h.id=h.id||bg.id+'-t'; m.setAttribute('aria-labelledby',h.id); }
  var x=document.createElement('button'); x.type='button'; x.className='close'; x.setAttribute('aria-label','Close'); x.innerHTML='{{icon "x"}}';
  x.addEventListener('click',function(){ closeModal(bg.id); }); m.appendChild(x);
});
// Sliders: What's new and Security setup. Arrow keys and swiping work too.
document.querySelectorAll('[data-slides]').forEach(function(box){
  var s=Array.prototype.slice.call(box.querySelectorAll('.slide')), dots=box.querySelector('.sl-dots'), go=box.querySelectorAll('[data-go]');
  var back=box.querySelector('[data-sl="back"]'), next=box.querySelector('[data-sl="next"]'), modal=box.closest('.modal-bg'), at=-1;
  s.forEach(function(x,i){ var d=document.createElement('button'); d.type='button'; d.setAttribute('aria-label',(i+1)+' of '+s.length+': '+x.querySelector('h3').textContent); d.addEventListener('click',function(){ show(i); }); dots.appendChild(d); });
  function show(n){
    if(n<0||n>=s.length||n===at) return; at=n;
    var last=n===s.length-1;
    s.forEach(function(x,i){ x.classList.toggle('on',i===n); x.classList.toggle('past',i<n); if(i===n) x.removeAttribute('aria-hidden'); else x.setAttribute('aria-hidden','true'); });
    [dots.children,go].forEach(function(list){ Array.prototype.forEach.call(list,function(b,i){ if(i===n) b.setAttribute('aria-current','step'); else b.removeAttribute('aria-current'); }); });
    back.disabled=n===0; next.disabled=last&&!modal; next.textContent=last&&modal?'Close':'Next';
  }
  back.addEventListener('click',function(){ show(at-1); });
  next.addEventListener('click',function(){ if(at===s.length-1){ if(modal) closeModal(modal.id); } else show(at+1); });
  Array.prototype.forEach.call(go,function(b,i){ b.addEventListener('click',function(){ show(i); }); });
  (modal||box).addEventListener('keydown',function(e){ if(e.key==='ArrowRight') show(at+1); else if(e.key==='ArrowLeft') show(at-1); });
  var t=null, track=box.querySelector('.sl-track');
  track.addEventListener('touchstart',function(e){ t=e.changedTouches[0]; },{passive:true});
  track.addEventListener('touchend',function(e){ if(!t) return; var c=e.changedTouches[0], x=c.clientX-t.clientX; if(Math.abs(x)>50&&Math.abs(x)>2*Math.abs(c.clientY-t.clientY)) show(at+(x<0?1:-1)); t=null; },{passive:true});
  show(+box.dataset.slides||0);
  if(modal){
    // Closing them, or following a link in them, means that they were seen.
    var seen=function(){ fetch('/news',{method:'POST',keepalive:true}); if(location.search) history.replaceState(null,'','/'); };
    modal.hqClosed=seen; track.addEventListener('click',function(e){ if(e.target.closest('a')) seen(); });
    next.focus({preventScroll:true});
  }
});
document.addEventListener('mousedown',function(e){
  var c=e.target.classList; if(!c||!c.contains('modal-bg')||c.contains('persistent')) return;
  if(e.target.id==='palette') closePalette(); else closeModal(e.target.id);
});
document.addEventListener('keydown',function(e){
  var m=topModal(); if(!m) return;
  if(e.key==='Escape'){ if(!m.classList.contains('persistent')) closeModal(m.id); return; }
  if(e.key!=='Tab') return;
  var f=Array.prototype.filter.call(m.querySelectorAll('a[href],button,input,select,textarea'),function(x){ return !x.disabled&&x.offsetParent!==null&&getComputedStyle(x).visibility!=='hidden'; });
  if(!f.length) return;
  var a=document.activeElement;
  if(!m.contains(a)||(!e.shiftKey&&a===f[f.length-1])){ e.preventDefault(); f[0].focus(); }
  else if(e.shiftKey&&a===f[0]){ e.preventDefault(); f[f.length-1].focus(); }
});
</script>
{{template "feedbackscript"}}
{{end}}
</body></html>
{{end}}

{{define "seg"}}<a class="seg-site{{if .Nav.Domain}} on{{end}}" href="{{if .Nav.Domain}}/site?domain={{.Nav.Domain}}{{else}}/sites{{end}}"{{if .Nav.Domain}} aria-current="true"{{end}}>{{icon "globe"}} Website</a><a class="{{if not .Nav.Domain}}on{{end}}" href="/"{{if not .Nav.Domain}} aria-current="true"{{end}}>{{icon "server"}} Admin</a>{{end}}

{{define "switcher"}}{{if or .Nav.Switch (not .Customer)}}<details class="menu switch">
  <summary>{{if .Nav.Domain}}{{range .Nav.Switch}}{{if .On}}{{template "favicon" .}}{{end}}{{end}}<span class="nm">{{.Nav.Domain}}</span>{{else}}{{icon "globe"}}<span class="nm">Choose a website</span>{{end}}{{icon "chevron"}}</summary>
  <div class="menu-pop">{{if gt (len .Nav.Switch) 6}}<div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find a website" aria-label="Find a website" data-find=".switch a[data-domain]"></div>{{end}}
    <div class="switch-list">{{range .Nav.Switch}}<a href="{{.Href}}" data-domain="{{.Domain}}"{{if .On}} class="on" aria-current="true"{{end}}>{{template "favicon" .}}<span class="nm">{{.Domain}}</span>{{if not .Enabled}}<span class="state off">Off</span>{{else if .On}}{{icon "check"}}{{end}}</a>{{else}}<p class="muted">No websites yet.</p>{{end}}</div>
    {{if not .Customer}}<hr><a href="/sites">{{icon "layout"}} All websites</a>{{end}}</div>
</details>{{end}}{{end}}

{{define "sitetools"}}<div class="tool-grid">
  <a class="tool" href="/files?path=/{{.Domain}}/htdocs"><span class="t-ic ic-amber">{{tico "files"}}</span><span class="t-txt">File Manager<small>Upload and edit files</small></span></a>
  <a class="tool" href="/site?domain={{.Domain}}&tab=database"><span class="t-ic ic-blue">{{tico "database"}}</span><span class="t-txt">Databases<small>Databases and users</small></span></a>
  <a class="tool" href="/site?domain={{.Domain}}&tab=wordpress"><span class="t-ic ic-cyan">{{tico "wordpress"}}</span><span class="t-txt">WordPress<small>Install and manage</small></span></a>
  <a class="tool" href="/backups?site={{.Domain}}"><span class="t-ic ic-teal">{{tico "backup"}}</span><span class="t-txt">Backups<small>Copies and schedule</small></span></a>
  <a class="tool" href="/site?domain={{.Domain}}&tab=ssl"><span class="t-ic ic-green">{{tico "ssl"}}</span><span class="t-txt">HTTPS<small>Free certificate</small></span></a>
  <a class="tool" href="/site?domain={{.Domain}}&tab=doctor"><span class="t-ic ic-indigo">{{tico "analytics"}}</span><span class="t-txt">Site Doctor<small>Find and fix problems</small></span></a>
</div>{{end}}

{{define "sitefacts"}}<table class="kv"><tbody>
  <tr><td>Files in</td><td class="mono" style="overflow-wrap:anywhere"><a href="/files?path=/{{.Domain}}/htdocs">{{.Root}}</a></td></tr>
  <tr><td>PHP</td><td><a href="/site?domain={{.Domain}}&tab=php">{{.PHPVersion}}</a></td></tr>
  <tr><td>Web server</td><td>{{if eq .Backend "apache"}}Nginx and Apache{{else}}Nginx{{end}}</td></tr>
</tbody></table>{{end}}

{{define "favicon"}}<span class="dom-fav" style="background:hsl({{.HeroHue}} 48% 38%)" aria-hidden="true">{{.HeroLetter}}</span>{{end}}

{{define "sslstate"}}{{if .SSL}}<span class="sec-ok">{{icon "lock"}}Secured</span>{{else}}<a class="sec-none" href="/site?domain={{.Domain}}&tab=ssl">{{icon "lock"}}Set up HTTPS</a>{{end}}{{end}}

{{define "sitelist"}}
<div class="sites">
  <div class="site-cols" aria-hidden="true"><span></span><span>Website</span><span>Status</span><span>HTTPS</span><span>PHP</span><span>Disk</span><span></span></div>
  {{range .}}<div class="site-item" data-domain="{{.Domain}}">
    <div class="site-row">
      <button type="button" class="twist" aria-expanded="false" aria-label="Tools for {{.Domain}}">{{icon "chevron"}}</button>
      <div class="site-name">{{template "favicon" .}}<a href="/site?domain={{.Domain}}">{{.Domain}}</a></div>
      <span class="c-state">{{if .Enabled}}<span class="state on">Active</span>{{else}}<span class="state off">Suspended</span>{{end}}</span>
      <span class="c-hide">{{template "sslstate" .}}</span>
      <span class="c-hide">{{.PHPVersion}}</span>
      <span class="c-hide">{{if .SizeHuman}}{{.SizeHuman}}{{else}}<span class="muted">–</span>{{end}}</span>
      <a class="btn mini site-go" href="http{{if .SSL}}s{{end}}://{{.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open</a>
    </div>
    <div class="fold"><div><div class="fold-in">
      <div>{{template "sitetools" .}}</div>
      <div class="facts">{{template "sitefacts" .}}<a class="btn" href="/site?domain={{.Domain}}">Manage website</a></div>
    </div></div></div>
  </div>{{end}}
</div>
{{end}}

{{define "nosites"}}<div class="card empty">
  <span class="eic">{{icon "globe"}}</span>
  <h3>Add your first website</h3>
  <p>hostQ creates its folder, web server settings and PHP for you. You can start empty or with WordPress or Laravel.</p>
  <a class="btn primary" href="/sites/add">{{icon "plus"}} Add website</a>
</div>{{end}}

{{define "noswap"}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>This server has no swap.</b> Without it, a busy moment or an update can run out of memory and stop a service. hostQ can set aside 2 GB of disk for it.</div>
  <form method="post" action="/monitoring" data-busy="Adding swap…"><button class="btn" name="action" value="swap">{{icon "plus"}} Add 2 GB swap</button></form></div>{{end}}

{{define "dashboard"}}
<div class="page-head"><div><h1>{{.Stats.Hostname}}</h1><p>Running for {{.Stats.Uptime}}</p></div>
  <div class="actions"><a class="btn primary" href="/sites/add">{{icon "plus"}} Add website</a></div></div>
{{if .News}}{{template "news" .}}{{end}}
{{with .Stack}}{{if gt .Bad 0}}
<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>Nginx or PHP needs {{.Bad}} security fix{{if ne .Bad 1}}es{{end}}.</b> Attacks against these versions are public, so update soon.</div><a class="btn primary" href="/security-updates">Review and update</a></div>
{{else if gt .Warn 0}}
<div class="pk-alert warn">{{icon "info"}}<div class="grow"><b>{{.Warn}} security recommendation{{if ne .Warn 1}}s{{end}}</b> for Nginx and PHP.</div><a class="btn" href="/security-updates">Review</a></div>
{{end}}{{end}}
{{if .SetupNew}}<div class="pk-alert">{{icon "shield"}}<div class="grow"><b>Protect this server.</b> Security setup goes through it step by step and shows what is already done.</div><a class="btn" href="/security-setup">Start</a></div>
{{else if .Direct}}<div class="pk-alert">{{icon "lock"}}<div class="grow"><b>Give the panel its own address.</b> With a hostname and a free certificate the browser stops warning, and you can close the setup port.</div><a class="btn" href="/account">Set it up</a></div>{{end}}
{{if .Crashes}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>A part of hostQ crashed.</b> The panel and your websites kept running. A report helps to fix it, and nothing is sent unless you do it.</div><a class="btn" href="/support">Look at the report</a></div>{{end}}
{{range .Trouble}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Title}}.</b> {{.Text}}</div><a class="btn primary" href="/server-doctor">Open Server Doctor</a></div>{{end}}
{{if .Repaired}}<div class="pk-alert ok">{{icon "check"}}<div class="grow"><b>The server repaired itself.</b> {{(index .Repaired 0).What}}{{if gt (len .Repaired) 1}} and {{add (len .Repaired) -1}} more{{end}} in the last 24 hours.</div><a class="btn" href="/server-doctor">See what happened</a></div>{{end}}
{{if .NoSwap}}{{template "noswap"}}{{end}}
{{if .Untuned}}<div class="pk-alert">{{icon "activity"}}<div class="grow"><b>{{.Untuned}}</b> hostQ can divide the memory between PHP, the database and the rest, so that they all fit.</div><a class="btn" href="/performance">Look at it</a></div>{{end}}

<div class="vitals">
  <div class="vital"><span>Memory</span><b>{{.Stats.MemPercent}}%</b><span>{{.Stats.MemUsed}} of {{.Stats.MemTotal}}</span><div class="meter"><i {{if gt .Stats.MemPercent 89}}class="high" {{end}}style="width:{{.Stats.MemPercent}}%"></i></div></div>
  <div class="vital"><span>Disk</span><b>{{.Stats.DiskPercent}}%</b><span>{{.Stats.DiskUsed}} of {{.Stats.DiskTotal}}</span><div class="meter"><i {{if gt .Stats.DiskPercent 89}}class="high" {{end}}style="width:{{.Stats.DiskPercent}}%"></i></div></div>
  <div class="vital"><span>Load</span><b>{{.Stats.LoadAvg}}</b><span>{{.Stats.CPUCount}} processor core{{if ne .Stats.CPUCount 1}}s{{end}}</span></div>
  <div class="vital"><span>Websites</span><b>{{len .Sites}}</b><a href="/monitoring">See server graphs</a></div>
</div>

<div class="cols">
<div style="min-width:0">
  {{if .Sites}}{{template "sitelist" .Sites}}{{else}}{{template "nosites"}}{{end}}
</div>
<aside style="min-width:0">
  <div class="pk-box">
    <div class="pk-box-h">Services <a href="/services">Manage</a></div>
    <div class="pk-box-b" style="padding-top:6px;padding-bottom:6px">
      {{$n := 0}}{{range .Services}}{{if and .Installed .Service}}{{$n = 1}}<div class="pk-stack-row"><span class="nm">{{.Name}}</span>{{if .Active}}<span class="state on">Running</span>{{else}}<span class="state off">Stopped</span>{{end}}</div>{{end}}{{end}}
      {{if eq $n 0}}<p class="muted" style="margin:8px 0">Nothing is installed yet. <a href="/services">Choose services</a></p>{{end}}
    </div>
  </div>
  <div class="pk-box">
    <div class="pk-box-h">Nginx and PHP security <a href="/security-updates">Details</a></div>
    <div class="pk-box-b" style="padding-top:6px;padding-bottom:6px">
      {{with .Stack}}{{range .Items}}<div class="pk-stack-row"><span class="nm">{{.Name}}</span><span class="v">{{.Installed}}</span><span class="badge {{.Level}}">{{.Status}}</span></div>{{end}}
      {{else}}<p class="muted" style="margin:8px 0">Checking the installed versions…</p>{{end}}
    </div>
  </div>
</aside>
</div>
{{end}}

{{define "sites"}}
<div class="page-head"><div><h1>Websites &amp; Domains</h1></div></div>
{{if .Error}}<div class="alert bad">{{icon "alert"}} {{.Error}}</div>{{end}}
{{if .OldConfigs}}<form class="pk-alert warn" method="post" action="/sites"><input type="hidden" name="action" value="refresh-all">{{icon "alert"}}<span style="flex:1 1 320px">{{.OldConfigs}} website{{if gt .OldConfigs 1}}s{{end}} still use{{if eq .OldConfigs 1}}s{{end}} the settings of an older hostQ. The current ones block programs in the folders for uploads, slow down password guessing, block hidden files such as .env, never get your login to this panel, allow larger uploads, answer on IPv6 and no longer offer phpMyAdmin to every visitor.</span><button class="btn">{{icon "refresh"}} Refresh all websites</button></form>{{end}}
{{if .Shared}}<form class="pk-alert warn" method="post" action="/sites" data-busy="Separating…" data-hint="Large websites take a few minutes." data-confirm="Give each of these websites its own user? Their files change owner and their PHP restarts. Make a backup first. You can go back on the page of a website."><input type="hidden" name="action" value="separate-all">{{icon "shield"}}<span style="flex:1 1 320px">{{.Shared}} website{{if gt .Shared 1}}s share{{else}} uses{{end}} the common user of this server. If one of them is hacked, it can read the files of others, with their passwords. With its own user, a website is closed to the others and just as fast.</span><button class="btn">Separate them</button></form>{{end}}
<div class="pk-toolbar">
  <div class="actions"><a class="btn primary" href="/sites/add">{{icon "plus"}} Add website</a><a class="btn" href="/files?path=/">{{icon "folder"}} All files</a></div>
  {{if gt (len .Sites) 1}}<div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find a website" aria-label="Find a website" data-find=".site-item" aria-describedby="nohit"></div>{{end}}
</div>
{{if .Sites}}{{template "sitelist" .Sites}}<p class="muted" id="nohit" hidden>No website matches that.</p>{{else}}{{template "nosites"}}{{end}}
{{end}}

{{define "siteid"}}<div class="pk-site-head">
  {{template "favicon" .}}
  <div class="id"><h1>{{.Domain}}</h1>
    <div>{{if .Enabled}}<span class="state on">Active</span>{{else}}<span class="state off">Suspended</span>{{end}}{{template "sslstate" .}}</div></div>
  <a class="btn" href="http{{if .SSL}}s{{end}}://{{.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open website</a>
</div>{{end}}

{{/* sitehead is the heading of every page of one website; the menu is in the frame. */}}
{{define "sitehead"}}{{$t := .Tab}}{{with .Site}}
{{if eq $t "overview"}}{{template "siteid" .}}{{else}}<div class="page-head"><div><h1>{{$.Nav.Title}}</h1></div>{{if not .Enabled}}<span class="state off">{{.Domain}} is offline</span>{{end}}</div>{{end}}
{{if or (eq $t "domains") (eq $t "ssl")}}{{if or (not $.Customer) $.Tools}}<nav class="subtabs" aria-label="Domains and HTTPS">{{template "subtab" (dict "D" .Domain "T" $t "K" "domains" "N" "Domains")}}{{template "subtab" (dict "D" .Domain "T" $t "K" "ssl" "N" "HTTPS certificate")}}</nav>{{end}}
{{else if or (eq $t "usage") (eq $t "analytics")}}<nav class="subtabs" aria-label="Statistics">{{template "subtab" (dict "D" .Domain "T" $t "K" "analytics" "N" "Visitors")}}{{template "subtab" (dict "D" .Domain "T" $t "K" "usage" "N" "Usage")}}</nav>{{end}}
{{end}}{{end}}
{{define "subtab"}}<a href="/site?domain={{.D}}&tab={{.K}}"{{if eq .T .K}} class="active" aria-current="page"{{end}}>{{.N}}</a>{{end}}

{{define "site"}}
{{template "sitehead" .}}

{{if eq .Tab "overview"}}
{{template "sitepulse" (dict "Site" .Site "Health" .Health "Summary" .Summary "Admin" true "WP" .WPOnSite "Use" .Use)}}
{{template "sitestart" .}}
<div class="halves">
    <div class="pk-box"><div class="pk-box-h">Details</div><div class="pk-box-b" style="padding-top:6px;padding-bottom:6px">{{template "sitefacts" .Site}}</div></div>
    <div class="pk-box"><div class="pk-box-h">Manage</div><div class="pk-box-b">
      {{with .WPOnSite}}<div class="app-row"><div class="app-icon" style="background:#21759b">{{icon "wordpress"}}</div><div class="app-meta"><b>WordPress</b> {{.Version}}</div><a class="btn mini" href="/site?domain={{.Domain}}&tab=wordpress">Manage</a></div>{{end}}
      {{with .LaravelOnSite}}<div class="app-row"><div class="app-icon" style="background:#d63a2d">{{icon "laravel"}}</div><div class="app-meta"><b>Laravel</b> {{.Version}}</div><a class="btn mini" href="/files?path={{.Path}}">Files</a></div>{{end}}
      {{if and (not .WPOnSite) (not .LaravelOnSite) (not .Blank)}}<p class="muted" style="margin:0 0 12px">This website has its own app. <a href="/site?domain={{.Site.Domain}}&tab=wordpress">Install WordPress</a> or <a href="/files?path=/{{.Site.Domain}}/htdocs">upload your files</a>.</p>{{end}}
      <div class="actions" style="margin-top:10px">
      {{if .Site.Enabled}}<form method="post" action="/site-action"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn" name="action" value="disable" data-confirm="Suspend {{.Site.Domain}}? Visitors cannot open it until you activate it again. Nothing is deleted.">{{icon "power"}} Suspend</button></form>{{end}}
      <form method="post" action="/site-action" data-type-name="{{.Site.Domain}}" data-confirm="Delete {{.Site.Domain}}? This permanently deletes its files and web server settings. It cannot be undone."><input type="hidden" name="typed">
        <input type="hidden" name="domain" value="{{.Site.Domain}}"><button class="btn danger" name="action" value="delete">{{icon "trash"}} Delete website</button></form>
      </div>
    </div></div>
</div>
{{end}}

{{if eq .Tab "doctor"}}{{template "sitedoctor" .}}{{end}}

{{if eq .Tab "cron"}}{{template "t-cron" .}}{{end}}

{{if eq .Tab "cache"}}
  <div class="card">
    <h3>Page cache {{if .Site.Cache}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge">off</span>{{end}}</h3>
    <p class="muted">Nginx keeps a ready copy of each page, so visitors who are not signed in get it without waiting for PHP.{{if and .Site.Cache .Smart.On (not .Smart.Missing)}} Changes in WordPress reach visitors within seconds.{{else if .Site.Cache}} Changes reach visitors after about {{if eq .Site.CacheMin 1}}a minute{{else}}{{.Site.CacheMin}} minutes{{end}}, or at once when you clear the cache.{{end}}</p>
    <div class="actions" style="margin-top:12px">
      <form method="post" action="/site-action"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        {{if .Site.Cache}}<button class="btn" name="action" value="cache-off">{{icon "x"}} Turn off</button>
        {{else if eq .Site.Backend "apache"}}<p class="muted">This website runs through Apache. The page cache works only with Nginx.</p>
        {{else}}<button class="btn primary" name="action" value="cache-on">{{icon "check"}} Turn on</button>{{end}}
      </form>
      <form method="post" action="/site-action" data-busy="Clearing…"><input type="hidden" name="domain" value="{{.Site.Domain}}"><input type="hidden" name="back" value="cache">
        <button class="btn" name="action" value="purge-cache">{{icon "refresh"}} Clear this website's cache</button></form>
      <form method="post" action="/site-nginx" data-confirm="Clear the stored pages of every website on this server?"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn" name="action" value="flush">Clear all websites</button></form>
    </div>
  </div>
  {{template "smartcard" (dict "Use" .Smart "D" .Site.Domain)}}
  {{template "webpcard" (dict "Use" .WebP "D" .Site.Domain "CF" .WebPCF)}}
  <div class="card">
    <h3>Object cache (Redis) {{if .RedisStats.Active}}<span class="badge ok">{{icon "check"}} running</span>{{else}}<span class="badge">off</span>{{end}}</h3>
    <p class="muted">Remembers database results. WordPress uses it through the <span class="mono">redis-cache</span> plugin. All websites on this server share it.</p>
    {{if .RedisStats.Active}}<p>{{.RedisStats.UsedMemory}} used, {{.RedisStats.TotalKeys}} entries, hit rate {{.RedisStats.HitRate}}.</p>{{end}}
    <a class="btn" href="/redis">{{icon "settings"}} {{if .RedisStats.Active}}Manage Redis{{else}}Start Redis{{end}}</a>
  </div>
{{end}}

{{if eq .Tab "logs"}}{{template "sitelogs" .}}{{end}}

{{if eq .Tab "usage"}}
  {{template "graphs" (dict "Domain" .Site.Domain)}}
  <p class="muted">Sites share the server's PHP workers, so processor and memory use can only be measured for the whole server. See <a href="/monitoring">Monitoring</a>.</p>
{{end}}

{{if eq .Tab "analytics"}}{{template "visitors" .}}{{end}}

{{if eq .Tab "domains"}}{{template "t-domains" .}}{{end}}

{{if eq .Tab "sftp"}}{{template "t-sftp" .}}{{end}}

{{if eq .Tab "cloudflare"}}{{template "t-cf" .}}{{end}}

{{if eq .Tab "nginx"}}
  {{template "t-web" .}}
  <div class="card">
    <h3>{{icon "shield"}} Separate this website</h3>
    <p class="muted">{{if .OwnUser}}This website runs as its own Linux user, <span class="mono">{{.OwnUser}}</span>. Other websites cannot read its files or its database password.{{else}}This website shares one Linux user with the other websites. If one of them is hacked, it can read this website's files too. With its own user it cannot.{{end}}</p>
    <form method="post" action="/site-action"><input type="hidden" name="domain" value="{{.Site.Domain}}">
      {{if .OwnUser}}<button class="btn" name="action" value="join" data-confirm="Let {{.Site.Domain}} share the www-data user with the other websites again?">Share the common user again</button>
      {{else}}<button class="btn primary" name="action" value="separate" data-busy="Separating…" data-confirm="Give {{.Site.Domain}} its own user? All its files change owner, and its PHP restarts. If something fails, hostQ puts everything back. This is new in the beta: make a backup first.">Give it its own user</button>{{end}}
    </form>
    <p class="muted" style="font-size:12px;margin-top:8px">FTP or deploy accounts that write to this website need new permissions afterwards.</p>
  </div>
  <div class="toolbar">
    <div class="muted">Drop in custom Nginx directives (rewrite rules, location blocks, headers) so they survive every panel-driven vhost rewrite.</div>
    <form method="post" action="/site-nginx" style="display:inline">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <button class="btn" name="action" value="flush" data-confirm="Purge the shared FastCGI cache and reload Nginx?">{{icon "refresh"}} Flush cache</button>
    </form>
  </div>
  <div class="card">
    <h3>{{icon "layers"}} Web server backend</h3>
    <p class="muted">Nginx always receives the visitors. If this site depends on <span class="mono">.htaccess</span> rules, Apache can run its PHP behind Nginx.</p>
    <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">
      {{if eq .Site.Backend "apache"}}
        <span class="badge">{{icon "check"}} Serving via Apache backend — <span class="mono">.htaccess</span> active</span>
        <form method="post" action="/site-action" style="display:inline">
          <input type="hidden" name="domain" value="{{.Site.Domain}}">
          <button class="btn" name="action" value="backend-nginx" data-confirm="Switch {{.Site.Domain}} back to the Nginx + php-fpm backend?">{{icon "server"}} Switch to Nginx (php-fpm)</button>
        </form>
      {{else}}
        <span class="badge">Serving via Nginx + php-fpm</span>
        <form method="post" action="/site-action" style="display:inline">
          <input type="hidden" name="domain" value="{{.Site.Domain}}">
          <button class="btn" name="action" value="backend-apache" data-confirm="Serve {{.Site.Domain}} through the Apache backend? Apache must be installed first.">{{icon "layers"}} Switch to Apache (.htaccess)</button>
        </form>
      {{end}}
    </div>
    <p class="muted" style="font-size:12px;margin-top:8px">Install Apache on the <a href="/services">Services</a> page first. It listens privately on <span class="mono">127.0.0.1:8080</span> and never touches ports 80/443.</p>
  </div>
  <div class="card">
    <h3>Custom Nginx config block</h3>
    <p class="muted">These directives are included inside every <span class="mono">server { ... }</span> block hostQ writes for {{.Site.Domain}} (both port 80 and port 443 when SSL is on). Use this to add the rewrite rules your <span class="mono">.htaccess</span> used to handle on Apache — Nginx does not read <span class="mono">.htaccess</span>.</p>
    <form method="post" action="/site-nginx">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <input type="hidden" name="action" value="save">
      <textarea class="input mono" name="nginx" rows="14" spellcheck="false" placeholder="# Catch-all front controller (route everything missing through index.php)
location / {
    try_files $uri $uri/ /index.php?$args;
}

# Example: friendly URLs that pass the path to PHP via ?route=
# rewrite ^/shop/?$               /index.php?route=shop          last;
# rewrite ^/shop/([^/]+)/?$       /index.php?route=shop&cat=$1   last;
# rewrite ^/product/([^/]+)/?$    /index.php?route=product&slug=$1 last;

# Example: security headers
# add_header X-Content-Type-Options nosniff always;
# add_header Referrer-Policy strict-origin-when-cross-origin always;
">{{.NginxExtra}}</textarea>
      <div style="margin-top:10px;display:flex;gap:8px">
        <button class="btn primary" type="submit">{{icon "check"}} Save &amp; reload</button>
      </div>
      <p class="muted" style="font-size:12px;margin-top:8px">If <span class="mono">nginx -t</span> rejects your edit hostQ rolls back automatically — the running config keeps working and the toast tells you what nginx complained about.</p>
    </form>
  </div>
  {{if .NginxVhost}}
  <div class="card">
    <h3>Current rendered vhost (read-only)</h3>
    <p class="muted" style="margin:0 0 10px">Shows the actual <span class="mono">/etc/nginx/sites-available/{{.Site.Domain}}</span> hostQ generated, including your custom config and the SSL block.</p>
    <pre class="mono" style="background:var(--surface-2);color:var(--ink);padding:14px;border-radius:8px;font-size:12px;line-height:1.55;overflow:auto;max-height:340px;border:1px solid var(--card-line);white-space:pre">{{.NginxVhost}}</pre>
  </div>
  {{end}}
{{end}}

{{if eq .Tab "security"}}{{template "t-scan" .}}{{end}}

{{if eq .Tab "database"}}
  {{if .Created}}<div class="card credentials">{{icon "key"}}
    <div><strong>Database ready</strong> <span class="mono pill">{{.Created}}</span> · user <span class="mono pill">{{.User}}</span> · password <span class="mono pill">{{.Password}}</span><div class="muted" style="font-weight:500;margin-top:4px">Save this password — it is shown only once.</div></div>
  </div>{{end}}
  {{if .DBUser}}<div class="card credentials">{{icon "key"}}
    <div><strong>User ready</strong> <span class="mono pill">{{.DBUser}}</span> · password <span class="mono pill">{{.DBPass}}</span>{{if .DBName}} · on <span class="mono pill">{{.DBName}}</span>{{end}}<div class="muted" style="font-weight:500;margin-top:4px">Shown only once.</div></div>
  </div>{{end}}

  <div class="toolbar">
    <div class="muted">{{len .Databases}} database{{if ne (len .Databases) 1}}s{{end}} on <strong>{{.Site.Domain}}</strong></div>
    <div class="actions">
      {{if .AttachableDBs}}<button class="btn" data-click="openModal" data-arg="m-attachdb">{{icon "plus"}} Attach existing</button>{{end}}
      <button class="btn primary" data-click="openModal" data-arg="m-newdb">{{icon "plus"}} Add database</button>
    </div>
  </div>

  {{range .Databases}}
  <div class="card db-card">
    <div class="db-head">
      <div class="db-title">{{icon "database"}} <span class="mono">{{.Name}}</span></div>
      <div class="actions">
        <a class="btn mini" href="/pma-login?domain={{$.Site.Domain}}&db={{.Name}}&user={{.Name}}" target="_blank">{{icon "terminal"}} Open in phpMyAdmin</a>
        <button class="btn mini" data-click="openAddUser" data-arg="{{.Name}}">{{icon "plus"}} Add user</button>
        {{if $.DBLogins}}<button class="btn mini" data-click="openGrant" data-arg="{{.Name}}">{{icon "key"}} Give access</button>{{end}}
        {{if index $.AttachedDBs .Name}}<form method="post" action="/databases" data-confirm="Unlink {{.Name}} from {{$.Site.Domain}}? The database itself is not deleted." style="display:inline">
          <input type="hidden" name="site" value="{{$.Site.Domain}}">
          <input type="hidden" name="db" value="{{.Name}}">
          <button class="btn mini" name="action" value="detach" title="Unlink from this site (does not drop)">{{icon "x"}} Detach</button>
        </form>{{end}}
        <form method="post" action="/databases" data-confirm="Drop database {{.Name}}? This deletes all tables and the matching user." style="display:inline">
          <input type="hidden" name="site" value="{{$.Site.Domain}}">
          <input type="hidden" name="target" value="{{.Name}}">
          <button class="btn mini danger" name="action" value="delete">{{icon "trash"}} Drop</button>
        </form>
      </div>
    </div>
    {{if .Users}}<table class="flat">
      <thead><tr><th>User</th><th>Host</th><th class="right-col">Actions</th></tr></thead>
      <tbody>
        {{range .Users}}<tr>
          <td class="mono"><strong>{{.Login}}</strong></td>
          <td class="muted mono">{{.Host}}</td>
          <td class="right-col"><div class="actions" style="justify-content:flex-end">
            <a class="btn mini" href="/pma-login?domain={{$.Site.Domain}}&user={{.Login}}" target="_blank" title="Sign in to phpMyAdmin as this user">{{icon "terminal"}}</a>
            <button class="btn mini" data-click="openResetUser" data-arg="{{.Login}}">{{icon "key"}} Reset password</button>
            <form method="post" action="/databases" data-confirm="Drop user {{.Login}} and revoke access?" style="display:inline">
              <input type="hidden" name="site" value="{{$.Site.Domain}}">
              <input type="hidden" name="user" value="{{.Login}}">
              <input type="hidden" name="target" value="{{$.Site.Domain}}">
              <button class="btn mini danger" name="action" value="user-delete">{{icon "trash"}}</button>
            </form>
          </div></td>
        </tr>{{end}}
      </tbody>
    </table>
    {{else}}<p class="muted" style="margin:6px 0 0">No users yet — add one with the button above.</p>{{end}}
  </div>
  {{else}}
    <div class="card empty">
      <div class="empty-ic">{{icon "database"}}</div>
      <div><h3 style="margin:0 0 4px">No databases yet</h3><p class="muted" style="margin:0">Press <strong>Add database</strong> above. The suffix becomes part of the name, e.g. <span class="mono">{{.DBPrefix}}_main</span>.</p></div>
    </div>
  {{end}}

  <!-- modals -->
  <div class="modal-bg" id="m-newdb"><div class="modal" style="max-width:560px">
    <h3>Add database</h3>
    <p class="muted">Creates a database, a matching user, and a grant. Anything left blank is auto-generated. Prefix <span class="mono">{{.DBPrefix}}_</span> is added so panel-managed databases stand out.</p>
    <form method="post" action="/databases">
      <input type="hidden" name="site" value="{{.Site.Domain}}">
      <div class="field"><label>Database name <span class="muted" style="font-weight:500">(suffix only; full name becomes <span class="mono">{{.DBPrefix}}_&lt;suffix&gt;</span>)</span></label><input class="input mono" name="name" placeholder="main" required autofocus></div>
      <div class="row">
        <div class="field"><label>Username <span class="muted" style="font-weight:500">(optional — defaults to the DB name)</span></label><input class="input mono" name="user" placeholder="auto"></div>
        <div class="field"><label>Password <span class="muted" style="font-weight:500">(optional — auto-generates 24 chars)</span></label><input class="input mono" name="password" type="text" placeholder="auto"></div>
      </div>
      <ul class="muted" style="font-size:11.5px;margin:4px 0 12px;padding-left:18px;line-height:1.55">
        <li>Letters, digits, and underscore only — username max 32 chars.</li>
        <li>If you set the password manually, make it 12+ chars with a mix of cases / digits / specials.</li>
        <li>Full privileges on the new database are granted to the user; FLUSH PRIVILEGES runs automatically.</li>
      </ul>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-newdb">Cancel</button><button class="btn primary" name="action" value="create">{{icon "check"}} Create</button></div>
    </form>
  </div></div>

  <div class="modal-bg" id="m-attachdb"><div class="modal">
    <h3>{{icon "plus"}} Attach existing database</h3>
    <p class="muted">Link an already-existing database to <strong>{{.Site.Domain}}</strong>. Useful when the database was created out-of-band (manual mysql CLI, an installer, or before the site was added). The database is not modified — only the panel's mapping is updated.</p>
    <form method="post" action="/databases">
      <input type="hidden" name="site" value="{{.Site.Domain}}">
      <div class="field"><label>Database</label>
        <select class="input mono" name="db" required>
          {{range .AttachableDBs}}<option value="{{.Name}}">{{.Name}}</option>{{end}}
        </select>
      </div>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-attachdb">Cancel</button><button class="btn primary" name="action" value="attach">{{icon "check"}} Attach</button></div>
    </form>
  </div></div>

  {{template "grantmodal" .}}
  <div class="modal-bg" id="m-adduser"><div class="modal" style="max-width:520px">
    <h3>{{icon "plus"}} Add user</h3>
    <p class="muted">User receives full privileges on <span class="mono" id="mu-db"></span>.</p>
    <form method="post" action="/databases">
      <input type="hidden" name="site" value="{{.Site.Domain}}">
      <input type="hidden" name="target" id="mu-target">
      <div class="field"><label>Username</label><input class="input mono" name="user" placeholder="app_user" required></div>
      <div class="field"><label>Password <span class="muted" style="font-weight:500">(optional — auto-generates 20 chars)</span></label><input class="input mono" name="password" type="text" placeholder="auto"></div>
      <ul class="muted" style="font-size:11.5px;margin:0 0 12px;padding-left:18px;line-height:1.55">
        <li>Username: letters, digits, underscore only, max 32 chars.</li>
        <li>If you set a password, use 12+ characters with mixed cases / digits / specials.</li>
      </ul>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-adduser">Cancel</button><button class="btn primary" name="action" value="user-create">{{icon "check"}} Add user</button></div>
    </form>
  </div></div>

  <div class="modal-bg" id="m-resetuser"><div class="modal">
    <h3>{{icon "key"}} Reset password</h3>
    <p class="muted">Sets a new password for user <span class="mono" id="ru-user-label"></span>.</p>
    <form method="post" action="/databases">
      <input type="hidden" name="site" value="{{.Site.Domain}}">
      <input type="hidden" name="user" id="ru-user">
      <div class="field"><label>New password (8+ chars)</label><input class="input mono" name="password" type="text" minlength="8" required></div>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-resetuser">Cancel</button><button class="btn primary" name="action" value="user-password">{{icon "check"}} Reset</button></div>
    </form>
  </div></div>

  <script>
  function openAddUser(db){ document.getElementById('mu-db').textContent=db; document.getElementById('mu-target').value=db; openModal('m-adduser'); }
  function openResetUser(u){ document.getElementById('ru-user-label').textContent=u; document.getElementById('ru-user').value=u; openModal('m-resetuser'); }
  </script>
{{end}}

{{if eq .Tab "wordpress"}}{{template "t-wp" .}}{{end}}

{{if eq .Tab "ssl"}}
  {{template "sslpanel" (dict "Domain" .Site.Domain "From" .Site.Domain "Result" .SSLResult "NeedEmail" .NeedEmail "Certificates" .Certificates)}}
{{end}}

{{if eq .Tab "php"}}{{template "t-php" .}}{{end}}
{{end}}

{{define "visitors"}}
  <div class="toolbar">
    <div class="muted">{{.Analytics.Window}}</div>
    <a class="btn" href="/site?domain={{.Site.Domain}}&tab=analytics">{{icon "refresh"}} Refresh</a>
  </div>
  {{if not .Analytics.HasLog}}
    <div class="card empty">
      <div class="empty-ic">{{icon "activity"}}</div>
      <div>
        <h3 style="margin:0 0 4px;color:var(--ink)">No visits recorded yet</h3>
        <p class="muted" style="margin:0">Numbers appear here after the first visit.{{if not .Customer}} If the site has had visitors, suspend and activate it once so that Nginx starts its log.{{end}}</p>
      </div>
    </div>
  {{else}}
    <div class="card">
      <div class="an-headline">
        <div class="item"><div class="label">Requests</div><div class="val">{{.Analytics.TotalHits}}</div></div>
        <div class="item"><div class="label">Visitors</div><div class="val">{{.Analytics.UniqueHits}}</div></div>
        <div class="item"><div class="label">Bandwidth</div><div class="val">{{.Analytics.HumanBytes}}</div></div>
      </div>
      <svg class="an-chart" viewBox="0 0 700 260">
        <defs>
          <linearGradient id="anBarFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#3b82f6" stop-opacity=".85"/>
            <stop offset="100%" stop-color="#06b6d4" stop-opacity=".75"/>
          </linearGradient>
        </defs>
        <g class="grid">
          <line x1="40" x2="690" y1="40"  y2="40"/>
          <line x1="40" x2="690" y1="100" y2="100"/>
          <line x1="40" x2="690" y1="160" y2="160"/>
          <line x1="40" x2="690" y1="220" y2="220"/>
        </g>
        <g class="axis">
          {{range .Analytics.Bars}}
            <rect class="bar" x="{{.BarX}}" y="{{.Y}}" width="32" height="{{.H}}" rx="3"/>
            <text x="{{.X}}" y="240" text-anchor="middle">{{.Label}}</text>
            {{if gt .Hits 0}}<text x="{{.X}}" y="{{.LabelY}}" text-anchor="middle" style="font-weight:700;fill:var(--ink)">{{.Hits}}</text>{{end}}
          {{end}}
        </g>
      </svg>
    </div>
    <div class="card" style="padding:0">
      <table>
        <thead><tr><th>Date</th><th>Requests</th><th>Visitors</th><th>Bandwidth</th></tr></thead>
        <tbody>
          {{range .Analytics.Days}}<tr>
            <td class="mono">{{.Date}}</td>
            <td>{{.Hits}}</td>
            <td>{{.Unique}}</td>
            <td class="muted">{{if gt .Bytes 0}}{{humanBytes .Bytes}}{{else}}—{{end}}</td>
          </tr>{{end}}
        </tbody>
      </table>
    </div>
  {{end}}
{{end}}

{{define "backups"}}
{{template "sitehead" (dict "Site" .Site "Tab" "backups" "Nav" .Nav)}}
<div class="pk-toolbar">
  <form method="post"><input type="hidden" name="domain" value="{{.Site.Domain}}"><button class="btn primary" name="action" value="create">{{icon "plus"}} Back up now</button></form>
  <span class="muted">Each backup holds the website's files and its database{{with .Dest}}, and is copied to <b>{{.Name}}</b>{{end}}.</span>
</div>

{{if .Policy.LastUploadErr}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>The last off-site copy failed</b> ({{.Policy.LastUpload}}): {{.Policy.LastUploadErr}}</div><a class="btn" href="/backup-storage">Check storage</a></div>
{{else if .Policy.LastUpload}}{{with .Dest}}<div class="pk-alert ok">{{icon "check"}}<div class="grow">Last off-site copy to <b>{{.Name}}</b>: {{$.Policy.LastUpload}}</div></div>{{end}}{{end}}

<div class="pk-box">
  <div class="pk-box-h">Schedule &amp; storage</div>
  <div class="pk-box-b">
    <form method="post"><input type="hidden" name="domain" value="{{.Site.Domain}}">
      <div class="row">
        <div class="field"><label>Frequency</label>
          <select class="input" name="frequency">
            <option value="daily" {{if eq .Policy.Frequency "daily"}}selected{{end}}>Daily</option>
            <option value="weekly" {{if eq .Policy.Frequency "weekly"}}selected{{end}}>Weekly</option>
            <option value="monthly" {{if eq .Policy.Frequency "monthly"}}selected{{end}}>Monthly</option>
          </select>
        </div>
        <div class="field"><label>Hour (0–23, server time)</label><input class="input" name="hour" value="{{.Policy.Hour}}"></div>
        <div class="field"><label>Copies kept on this server</label><input class="input" name="keep" value="{{.Policy.Keep}}"></div>
        <div class="field"><label>Skip when load is above</label><input class="input" name="max_load" value="{{.Policy.MaxLoad}}"></div>
      </div>
      <div class="row">
        <div class="field" style="flex:2"><label>Off-site storage</label>
          <select class="input" name="destination">
            <option value="">Keep on this server only</option>
            {{range .Dests}}<option value="{{.ID}}" {{if eq .ID $.Policy.Destination}}selected{{end}}>{{.Name}} — {{.TypeLabel}}</option>{{end}}
          </select>
        </div>
        <div class="field"><label>Copies kept off-site</label><input class="input" name="remote_keep" value="{{if .Policy.RemoteKeep}}{{.Policy.RemoteKeep}}{{else}}30{{end}}"></div>
      </div>
      {{if not .Dests}}<p class="muted" style="margin:0 0 10px">No off-site storage yet. <a href="/backup-storage">Add Amazon S3, Cloudflare R2, Google Drive or OneDrive</a> so a lost server doesn't take its backups with it.</p>{{end}}
      <button class="btn primary" name="action" value="policy">{{icon "check"}} Save</button>
    </form>
  </div>
</div>

<div class="pk-box" id="list">
  <div class="pk-box-h">On this server <span class="muted mono" style="font-weight:400;font-size:11.5px">/var/backups/hostq/sites/{{.Site.Domain}}</span></div>
  <table>
    <thead><tr><th>Backup</th><th>Created</th><th>Size</th><th class="right-col">Actions</th></tr></thead>
    <tbody>
      {{range .Backups}}<tr>
        <td class="mono">{{.Name}}</td>
        <td>{{.Created}}</td>
        <td>{{.Size}}</td>
        <td class="right-col"><div class="actions" style="justify-content:flex-end">
          <a class="btn mini" href="/backups?site={{.Domain}}&download={{.Name}}">{{icon "download"}} Download</a>
          {{if $.Policy.Destination}}<form method="post"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini" name="action" value="upload" title="Copy to off-site storage">{{icon "upload"}} Off-site</button></form>{{end}}
          <form method="post" data-confirm="Restore the full website (files and database) from this backup?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><input type="hidden" name="mode" value="full"><button class="btn mini primary" name="action" value="restore">Restore</button></form>
          <form method="post" data-confirm="Restore only the files?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><input type="hidden" name="mode" value="files"><button class="btn mini" name="action" value="restore">Files</button></form>
          <form method="post" data-confirm="Restore only the database?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><input type="hidden" name="mode" value="database"><button class="btn mini" name="action" value="restore">DB</button></form>
          <form method="post" data-confirm="Permanently delete this backup from the server?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini danger" name="action" value="delete" title="Delete" aria-label="Delete">{{icon "trash"}}</button></form>
        </div></td>
      </tr>{{else}}<tr><td colspan="4" class="muted">No backups on this server yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>

{{with .Dest}}
<div class="pk-box">
  <div class="pk-box-h">Off-site copies — {{.Name}} <span class="muted mono" style="font-weight:400;font-size:11.5px">{{.Where}}/{{$.Site.Domain}}</span></div>
  {{if $.RemoteErr}}<div class="pk-box-b"><div class="pk-alert bad" style="margin:0">{{icon "alert"}}<div class="grow">Could not list {{.Name}}: {{$.RemoteErr}}</div></div></div>
  {{else}}
  <table>
    <thead><tr><th>Backup</th><th>Uploaded</th><th>Size</th><th class="right-col">Actions</th></tr></thead>
    <tbody>
      {{range $.Remote}}<tr>
        <td class="mono">{{.Name}}</td><td>{{.ModTime}}</td><td>{{.Size}}</td>
        <td class="right-col"><form method="post" data-confirm="Download {{.Name}} back to this server? It then appears under On this server, ready to restore."><input type="hidden" name="domain" value="{{$.Site.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini" name="action" value="fetch">{{icon "download"}} Fetch to server</button></form></td>
      </tr>{{else}}<tr><td colspan="4" class="muted">Nothing uploaded yet. The next backup is copied here automatically.</td></tr>{{end}}
    </tbody>
  </table>
  {{end}}
</div>
{{end}}
{{end}}

{{define "wordpress"}}
<div class="page-head"><div><h1>WordPress</h1></div></div>
{{if .Output}}<pre class="mono">{{.Output}}</pre>{{end}}

<div class="pk-toolbar"><button class="btn primary" type="button" data-click="openModal" data-arg="m-wp">{{icon "plus"}} Install WordPress</button></div>
<div class="modal-bg{{if .Site}} show{{end}}" id="m-wp"><div class="modal"><h3>Install WordPress</h3><p class="muted">hostQ creates the database and downloads WordPress for you.</p>
  <form method="post"><input type="hidden" name="action" value="install">
    <div class="row">
      <div class="field"><label>Domain</label><input class="input" name="domain" placeholder="example.com" value="{{.Site}}" required></div>
      <div class="field"><label>Site title</label><input class="input" name="title" required></div>
    </div>
    <div class="row">
      <div class="field"><label>Admin username</label><input class="input" name="admin_user" required></div>
      <div class="field"><label>Admin password</label><input class="input" name="admin_pass" type="text" required></div>
      <div class="field"><label>Admin email</label><input class="input" name="admin_email" type="email" required></div>
    </div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-wp">Cancel</button><button class="btn primary">Install WordPress</button></div>
  </form>
</div></div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Website</th><th>Folder</th><th>Version</th><th>Address</th><th>Status</th><th></th></tr></thead>
    <tbody>
      {{range .Installs}}<tr>
        <td><strong>{{.Domain}}</strong></td>
        <td class="mono muted">{{.Path}}</td>
        <td>{{if .Version}}<span class="badge info">{{.Version}}</span>{{else}}<span class="muted">—</span>{{end}}</td>
        <td class="mono muted">{{.SiteURL}}</td>
        <td><span class="badge ok">{{icon "check"}} {{.Status}}</span></td>
        <td class="right-col"><a class="btn mini primary" href="/site?domain={{.Domain}}&tab=wordpress">{{icon "settings"}} Manage</a></td>
      </tr>
      {{else}}<tr><td colspan="6" class="muted">No website uses WordPress yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "files"}}
<div class="page-head"><div><h1>{{if .FMSite}}Files{{else}}File Manager{{end}}</h1>{{if not .FMSite}}<p>The files of all websites. Inside a website you work with the rights of its own user.</p>{{end}}</div>
  {{with .FMSite}}<div class="actions"><a class="btn" href="/files?path=/{{.Domain}}/htdocs">{{icon "home"}} Website folder</a></div>{{end}}</div>
<div class="crumbs">
  {{range $i,$c := .Crumbs}}{{if or (gt $i 0) (not $.Customer)}}{{if gt $i 1}}<span class="sep">/</span>{{else if and $i (not $.Customer)}}<span class="sep">/</span>{{end}}<a href="/files?path={{$c.Path}}">{{if eq $c.Name "/"}}{{icon "home"}}{{else}}{{$c.Name}}{{end}}</a>{{end}}{{end}}
</div>

<div class="fm-toolbar">
  <button class="btn primary" data-click="openModal" data-arg="m-upload">{{icon "upload"}} Upload files</button>
  <button class="btn" data-click="openModal" data-arg="m-upload-dir">{{icon "upload"}} Upload folder</button>
  <button class="btn" data-click="openModal" data-arg="m-mkdir">{{icon "folder"}} New folder</button>
  <button class="btn" data-click="openModal" data-arg="m-touch">{{icon "file"}} New file</button>
  <a class="iconbtn" href="/files?path={{.Path}}" title="Refresh" aria-label="Refresh">{{icon "refresh"}}</a>
  <div class="grow"></div>
  <div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find in this folder" aria-label="Find in this folder" data-find="#fm-rows tr"></div>
</div>

<div class="fm-bulkbar" id="fmBulkBar">
  <span><strong id="fmSelCount">0</strong> selected</span>
  <button type="button" class="btn mini" data-click="fmBulkClear">Clear</button>
  <div class="grow"></div>
  <button type="button" class="btn mini" data-click="fmBulkOpen" data-arg="chmod">{{icon "shield"}} Chmod</button>
  <button type="button" class="btn mini" data-click="fmBulkWritable">{{icon "check"}} Writable</button>
  <button type="button" class="btn mini" data-click="fmBulkOpen" data-arg="copy">{{icon "copy"}} Copy</button>
  <button type="button" class="btn mini" data-click="fmBulkOpen" data-arg="move">{{icon "move"}} Move</button>
  <button type="button" class="btn mini danger" data-click="fmBulkDelete">{{icon "trash"}} Delete</button>
</div>

<div class="card" style="padding:0">
  <table class="fm-table">
    <thead><tr>
      <th style="width:34px"><input type="checkbox" class="fm-checkall" data-change="fmCheckAll" data-self></th>
      <th>Name</th><th>Size</th><th>Permissions</th><th>Changed</th><th></th>
    </tr></thead>
    <tbody id="fm-rows">
      {{range .Items}}<tr data-name="{{.Name}}" data-path="{{.Path}}" data-kind="{{.Kind}}" data-mode="{{.Mode}}">
        <td><input type="checkbox" class="fm-check" value="{{.Path}}" data-change="fmUpdateBulk"></td>
        <td>{{if eq .Kind "dir"}}<a href="/files?path={{.Path}}" class="file-name dir"><span class="ic">{{icon "folder"}}</span>{{.Name}}</a>
          {{else}}<span class="file-name"><span class="ic">{{icon "file"}}</span>{{.Name}}</span>{{end}}
        </td>
        <td class="muted mono">{{.Size}}</td>
        <td class="muted mono">{{.Mode}}</td>
        <td class="muted">{{.ModTime}}</td>
        <td class="right-col">
          {{if eq .Kind "file"}}<a class="btn mini" href="/file-edit?path={{.Path}}" title="Edit" aria-label="Edit">{{icon "code"}}</a><a class="btn mini" href="/files?path={{$.Path}}&download={{.Path}}" title="Download" aria-label="Download">{{icon "download"}}</a>{{end}}
          <button class="btn mini" data-click="fmAction" data-arg="rename" data-self title="Rename" aria-label="Rename">{{icon "edit"}}</button>
          <button class="btn mini" data-click="fmAction" data-arg="chmod" data-self title="Permissions" aria-label="Permissions">{{icon "shield"}}</button>
          <button class="btn mini danger" data-click="fmAction" data-arg="delete" data-self title="Delete" aria-label="Delete">{{icon "trash"}}</button>
        </td>
      </tr>{{else}}<tr><td colspan="6"><div class="empty"><h3>This folder is empty</h3><p>Upload files or create a folder with the buttons above.</p></div></td></tr>{{end}}
    </tbody>
  </table>
</div>

<!-- Hidden bulk-action form: JS appends one <input name="target"> per selected row before submit. -->
<form id="fmBulkForm" method="post" style="display:none">
  <input type="hidden" name="path" value="{{.Path}}">
  <input type="hidden" name="action" id="fmBulkAction">
  <input type="hidden" name="mode" id="fmBulkMode">
  <input type="hidden" name="dest" id="fmBulkDest">
  <div id="fmBulkTargets"></div>
</form>

<!-- Bulk modals -->
<div class="modal-bg" id="m-bulkchmod"><div class="modal">
  <h3>{{icon "shield"}} Bulk chmod</h3>
  <p class="muted">Apply an octal mode to <strong id="bcCount">0</strong> selected item(s).</p>
  <div class="field"><label>Octal mode</label><input class="input mono" id="bcMode" placeholder="755" pattern="[0-7]{3,4}" required autofocus></div>
  <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-bulkchmod">Cancel</button><button type="button" class="btn primary" data-click="fmBulkSubmit" data-arg="bulk-chmod">{{icon "check"}} Apply</button></div>
</div></div>

<div class="modal-bg" id="m-bulkmove"><div class="modal">
  <h3>{{icon "move"}} Bulk move</h3>
  <p class="muted">Move <strong id="bmCount">0</strong> selected item(s) into a destination directory.</p>
  <div class="field">
    <label>Destination folder</label>
    <div class="pick-row">
      <input class="input mono" id="bmDest" placeholder="/site.com/htdocs/archive" required>
      <button type="button" class="btn" data-click="openDirPicker" data-arg="bmDest">{{icon "folder"}} Browse</button>
    </div>
  </div>
  <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-bulkmove">Cancel</button><button type="button" class="btn primary" data-click="fmBulkSubmit" data-arg="bulk-move">{{icon "move"}} Move</button></div>
</div></div>

<div class="modal-bg" id="m-bulkcopy"><div class="modal">
  <h3>{{icon "copy"}} Bulk copy</h3>
  <p class="muted">Copy <strong id="bcpCount">0</strong> selected item(s) into a destination directory. Directories copy recursively; existing files in the destination are overwritten.</p>
  <div class="field">
    <label>Destination folder</label>
    <div class="pick-row">
      <input class="input mono" id="bcpDest" placeholder="/site.com/htdocs/backup" required>
      <button type="button" class="btn" data-click="openDirPicker" data-arg="bcpDest">{{icon "folder"}} Browse</button>
    </div>
  </div>
  <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-bulkcopy">Cancel</button><button type="button" class="btn primary" data-click="fmBulkSubmit" data-arg="bulk-copy">{{icon "copy"}} Copy</button></div>
</div></div>

<!-- Context Menu -->
<div class="ctxmenu" id="ctxmenu">
  <button data-click="fmAction" data-arg="open" data-files-hide>{{icon "folderOpen"}} Open</button>
  <button data-click="fmAction" data-arg="edit" data-dirs-hide>{{icon "terminal"}} Edit in browser</button>
  <button data-click="fmAction" data-arg="download" data-dirs-hide>{{icon "download"}} Download</button>
  <div class="sep"></div>
  <button data-click="fmAction" data-arg="rename">{{icon "edit"}} Rename</button>
  <button data-click="fmAction" data-arg="chmod">{{icon "shield"}} Permissions (chmod)</button>
  <button data-click="fmAction" data-arg="writable">{{icon "check"}} Make writable</button>
  <button data-click="fmAction" data-arg="copy">{{icon "copy"}} Copy to…</button>
  <button data-click="fmAction" data-arg="move">{{icon "move"}} Move to…</button>
  <div class="sep"></div>
  <button class="danger" data-click="fmAction" data-arg="delete">{{icon "trash"}} Delete</button>
</div>

<!-- Modals -->
<div class="modal-bg" id="m-mkdir"><div class="modal">
  <h3>New folder</h3><p class="muted">Create a folder in <span class="mono">{{.Path}}</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="mkdir">
    <div class="field"><label>Folder name</label><input class="input" name="name" required autofocus></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-mkdir">Cancel</button><button class="btn primary">{{icon "plus"}} Create</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-touch"><div class="modal">
  <h3>New file</h3><p class="muted">Create an empty file in <span class="mono">{{.Path}}</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="touch">
    <div class="field"><label>File name</label><input class="input" name="name" required autofocus></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-touch">Cancel</button><button class="btn primary">{{icon "plus"}} Create</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-upload"><div class="modal">
  <h3>Upload files</h3><p class="muted">Upload one or more files to <span class="mono">{{.Path}}</span> (max 512 MB per request).</p>
  <form method="post" enctype="multipart/form-data" class="js-upload" data-modal="m-upload"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="upload">
    <div class="field"><label>Choose files</label><input class="input" type="file" name="upload" multiple required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-upload">Cancel</button><button class="btn primary">{{icon "upload"}} Upload</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-upload-dir"><div class="modal">
  <h3>Upload folder</h3><p class="muted">Pick a folder — every file inside it is uploaded into <span class="mono">{{.Path}}</span>, preserving the directory tree.</p>
  <form method="post" enctype="multipart/form-data" class="js-upload" data-modal="m-upload-dir"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="upload">
    <div class="field"><label>Choose folder</label><input class="input" type="file" name="upload" webkitdirectory directory multiple required></div>
    <p class="muted" style="font-size:12px;margin:0 0 6px">Hidden files and known secrets (.env, .key, .pem) are silently skipped. Max 512 MB per request.</p>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-upload-dir">Cancel</button><button class="btn primary">{{icon "upload"}} Upload folder</button></div>
  </form>
</div></div>

<!-- Upload progress modal (driven by XHR upload event listeners) -->
<div class="modal-bg mid persistent" id="m-upload-progress"><div class="modal">
  <h3 id="upTitle">Uploading…</h3>
  <p class="muted" id="upSubtitle" style="margin:4px 0 12px">Preparing files…</p>
  <div class="upbar"><div class="upbar-fill" id="upBar"></div></div>
  <div class="up-stats">
    <span id="upStats">0 B / 0 B</span>
    <span><strong id="upPct">0%</strong> · <span id="upSpeed">0 B/s</span> · ETA <span id="upEta">—</span></span>
  </div>
  <div class="modal-foot">
    <button type="button" class="btn danger" id="upCancelBtn" data-click="cancelUpload">{{icon "x"}} Cancel</button>
  </div>
</div></div>

<div class="modal-bg" id="m-rename"><div class="modal">
  <h3>Rename</h3><p class="muted">Rename <span class="mono" id="rn-from"></span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="rename"><input type="hidden" name="target" id="rn-target">
    <div class="field"><label>New name</label><input class="input" name="dest" id="rn-dest" required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-rename">Cancel</button><button class="btn primary">{{icon "check"}} Rename</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-chmod"><div class="modal">
  <h3>Change permissions</h3><p class="muted"><span class="mono" id="cm-from"></span> — current mode <span class="mono" id="cm-cur"></span></p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="chmod"><input type="hidden" name="target" id="cm-target">
    <div class="field"><label>Octal mode</label><input class="input mono" name="mode" id="cm-mode" placeholder="755" pattern="[0-7]{3,4}" required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-chmod">Cancel</button><button class="btn primary">{{icon "check"}} Apply</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-copy"><div class="modal">
  <h3>Copy</h3><p class="muted">Copy <span class="mono" id="cp-from"></span> to this path.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="copy"><input type="hidden" name="target" id="cp-target">
    <div class="field"><label>Destination path</label><input class="input mono" name="dest" id="cp-dest" placeholder="/site.com/htdocs/new-name" required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-copy">Cancel</button><button class="btn primary">{{icon "copy"}} Copy</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-move"><div class="modal">
  <h3>Move</h3><p class="muted">Move <span class="mono" id="mv-from"></span> to this path.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="move"><input type="hidden" name="target" id="mv-target">
    <div class="field"><label>Destination path</label><input class="input mono" name="dest" id="mv-dest" placeholder="/site.com/htdocs/new-location" required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-move">Cancel</button><button class="btn primary">{{icon "move"}} Move</button></div>
  </form>
</div></div>

<form method="post" id="fm-delete-form" style="display:none"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="delete"><input type="hidden" name="target" id="del-target"></form>

<!-- Folder picker modal -->
<div class="modal-bg mid" id="m-dirpicker"><div class="modal">
  <h3>{{icon "folderOpen"}} Pick destination folder</h3>
  <div class="dp-crumbs" id="dpCrumbs"></div>
  <div class="dp-list" id="dpList"><div class="muted" style="padding:14px;text-align:center">Loading…</div></div>
  <div class="muted mono" id="dpCurrent" style="margin-top:8px;font-size:12px"></div>
  <div class="modal-foot">
    <button type="button" class="btn" data-click="closeModal" data-arg="m-dirpicker">Cancel</button>
    <button type="button" class="btn primary" id="dpUseBtn">{{icon "check"}} Use this folder</button>
  </div>
</div></div>

<script>
(function(){
  var ctx=document.getElementById('ctxmenu');
  var currentRow=null;
  function rowFrom(el){ while(el && el.tagName!=='TR'){ el=el.parentElement; } return el; }
  document.getElementById('fm-rows').addEventListener('contextmenu',function(e){
    var tr=rowFrom(e.target);
    if(!tr || !tr.dataset.path) return;
    e.preventDefault();
    currentRow=tr;
    var kind=tr.dataset.kind;
    ctx.querySelectorAll('[data-files-hide]').forEach(function(b){ b.style.display=(kind==='dir')?'flex':'none'; });
    ctx.querySelectorAll('[data-dirs-hide]').forEach(function(b){ b.style.display=(kind==='file')?'flex':'none'; });
    ctx.style.left=Math.min(e.clientX, window.innerWidth-230)+'px';
    ctx.style.top=Math.min(e.clientY, window.innerHeight-340)+'px';
    ctx.classList.add('show');
  });
  document.addEventListener('click',function(e){
    if(!ctx.contains(e.target)) ctx.classList.remove('show');
  });
  document.addEventListener('keydown',function(e){ if(e.key==='Escape') ctx.classList.remove('show'); });

  window.fmAction=function(action, btn){
    var tr=currentRow;
    if(btn){ tr=rowFrom(btn); }
    ctx.classList.remove('show');
    if(!tr) return;
    var name=tr.dataset.name, path=tr.dataset.path, kind=tr.dataset.kind, mode=tr.dataset.mode;
    var base="{{.Path}}";
    var parent=base.replace(/\/+$/,'');
    if(action==='open'){ if(kind==='dir') window.location='/files?path='+encodeURIComponent(path); else window.location='/file-edit?path='+encodeURIComponent(path); return; }
    if(action==='edit'){ if(kind==='file') window.location='/file-edit?path='+encodeURIComponent(path); return; }
    if(action==='download'){ if(kind==='file') window.location='/files?path='+encodeURIComponent(base)+'&download='+encodeURIComponent(path); return; }
    if(action==='delete'){
      hqConfirm('Delete '+name+'? This cannot be undone.','Delete',true).then(function(ok){ if(!ok) return;
        document.getElementById('del-target').value=path;
        document.getElementById('fm-delete-form').submit(); });
      return;
    }
    if(action==='writable'){
      hqConfirm('Make '+name+' writable by the web server? This also changes everything inside it.','Make writable').then(function(ok){ if(!ok) return;
      var f = document.createElement('form');
      f.method='post'; f.style.display='none';
      function h(n,v){ var i=document.createElement('input'); i.type='hidden'; i.name=n; i.value=v; f.appendChild(i); }
      h('path', base); h('action','writable'); h('target', path);
      document.body.appendChild(f); f.submit(); });
      return;
    }
    if(action==='rename'){
      document.getElementById('rn-from').textContent=name;
      document.getElementById('rn-target').value=path;
      document.getElementById('rn-dest').value=name;
      openModal('m-rename'); return;
    }
    if(action==='chmod'){
      document.getElementById('cm-from').textContent=name;
      document.getElementById('cm-cur').textContent=mode;
      document.getElementById('cm-target').value=path;
      document.getElementById('cm-mode').value=mode;
      openModal('m-chmod'); return;
    }
    if(action==='copy'){
      document.getElementById('cp-from').textContent=path;
      document.getElementById('cp-target').value=path;
      document.getElementById('cp-dest').value=(parent==='/'?'':parent)+'/'+name+'.copy';
      openModal('m-copy'); return;
    }
    if(action==='move'){
      document.getElementById('mv-from').textContent=path;
      document.getElementById('mv-target').value=path;
      document.getElementById('mv-dest').value=path;
      openModal('m-move'); return;
    }
  };

  // Bulk selection
  function selectedRows(){ return Array.prototype.slice.call(document.querySelectorAll('.fm-check:checked')); }
  window.fmCheckAll = function(box){
    document.querySelectorAll('.fm-check').forEach(function(c){ c.checked = box.checked; });
    fmUpdateBulk();
  };
  window.fmUpdateBulk = function(){
    var n = selectedRows().length;
    var bar = document.getElementById('fmBulkBar');
    document.getElementById('fmSelCount').textContent = n;
    if(n>0){ bar.classList.add('show'); } else { bar.classList.remove('show'); }
    var all = document.querySelectorAll('.fm-check');
    var allChecked = all.length>0 && Array.prototype.every.call(all, function(c){ return c.checked; });
    var head = document.querySelector('.fm-checkall');
    if(head){ head.checked = allChecked; head.indeterminate = !allChecked && n>0; }
  };
  window.fmBulkClear = function(){
    document.querySelectorAll('.fm-check').forEach(function(c){ c.checked=false; });
    fmUpdateBulk();
  };
  function fillTargets(){
    var t = document.getElementById('fmBulkTargets');
    t.innerHTML='';
    selectedRows().forEach(function(c){
      var i = document.createElement('input');
      i.type='hidden'; i.name='target'; i.value=c.value;
      t.appendChild(i);
    });
  }
  window.fmBulkDelete = function(){
    var n = selectedRows().length; if(!n) return;
    hqConfirm('Delete '+n+(n>1?' items':' item')+'? This cannot be undone.','Delete',true).then(function(ok){ if(!ok) return;
      fillTargets();
      document.getElementById('fmBulkAction').value='bulk-delete';
      document.getElementById('fmBulkForm').submit(); });
  };
  window.fmBulkWritable = function(){
    var n = selectedRows().length; if(!n) return;
    hqConfirm('Make '+n+(n>1?' items':' item')+' writable by the web server? This also changes everything inside.','Make writable').then(function(ok){ if(!ok) return;
      fillTargets();
      document.getElementById('fmBulkAction').value='bulk-writable';
      document.getElementById('fmBulkForm').submit(); });
  };
  window.fmBulkOpen = function(kind){
    var n = selectedRows().length; if(!n) return;
    if(kind==='chmod'){
      document.getElementById('bcCount').textContent = n;
      document.getElementById('bcMode').value = '755';
      openModal('m-bulkchmod');
    } else if(kind==='move'){
      document.getElementById('bmCount').textContent = n;
      openModal('m-bulkmove');
    } else if(kind==='copy'){
      document.getElementById('bcpCount').textContent = n;
      openModal('m-bulkcopy');
    }
  };
  window.fmBulkSubmit = function(action){
    fillTargets();
    document.getElementById('fmBulkAction').value = action;
    if(action==='bulk-chmod'){
      var m = document.getElementById('bcMode').value.trim();
      if(!/^[0-7]{3,4}$/.test(m)){ toast('Use 3 or 4 digits from 0 to 7, for example 755.','bad'); return; }
      document.getElementById('fmBulkMode').value = m;
    } else if(action==='bulk-move'){
      var d = document.getElementById('bmDest').value.trim();
      if(!d){ toast('Choose a destination folder first.','bad'); return; }
      document.getElementById('fmBulkDest').value = d;
    } else if(action==='bulk-copy'){
      var d2 = document.getElementById('bcpDest').value.trim();
      if(!d2){ toast('Choose a destination folder first.','bad'); return; }
      document.getElementById('fmBulkDest').value = d2;
    }
    document.getElementById('fmBulkForm').submit();
  };

  // ---- Directory picker ------------------------------------------------
  var dpTargetInput = null;
  var dpCurrentPath = '/';
  function escHtml(s){ return s.replace(/[&<>"]/g, function(c){ return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]; }); }
  window.openDirPicker = function(targetInputId){
    dpTargetInput = targetInputId;
    var startInput = document.getElementById(targetInputId);
    var start = (startInput && startInput.value.trim()) || {{.Path}};
    // If user typed a path that includes a filename, strip the trailing
    // segment so we open the parent directory.
    if(start !== '/' && !/\/$/.test(start)){
      // Treat as directory if it looks like one; otherwise use parent.
      // We don't know — try the literal path first, server falls back to /.
    }
    loadDp(start);
    openModal('m-dirpicker');
  };
  function loadDp(path){
    var list = document.getElementById('dpList');
    list.innerHTML = '<div class="muted" style="padding:14px;text-align:center">Loading…</div>';
    fetch('/api/dirs?path=' + encodeURIComponent(path), {credentials:'same-origin'})
      .then(function(r){ if(!r.ok){ throw new Error('HTTP '+r.status); } return r.json(); })
      .then(renderDp)
      .catch(function(err){
        list.innerHTML = '<div class="muted" style="padding:14px;text-align:center">Failed to list folder: '+escHtml(String(err.message||err))+'</div>';
      });
  }
  function renderDp(data){
    dpCurrentPath = data.path || '/';
    document.getElementById('dpCurrent').textContent = 'Selected: ' + dpCurrentPath;

    var crumbs = document.getElementById('dpCrumbs');
    crumbs.innerHTML = '';
    function addCrumb(label, path){
      var a = document.createElement('a');
      a.textContent = label;
      a.addEventListener('click', function(){ loadDp(path); });
      crumbs.appendChild(a);
    }
    {{if not .Customer}}addCrumb('All websites', '/');{{end}}
    var parts = dpCurrentPath.split('/').filter(Boolean);
    var acc = '';
    parts.forEach(function(p){
      acc += '/' + p;
      if(crumbs.childNodes.length){ var sep = document.createElement('span'); sep.className='sep'; sep.textContent='/';
      crumbs.appendChild(sep); }
      addCrumb(p, acc);
    });

    var list = document.getElementById('dpList');
    list.innerHTML = '';
    if(data.up !== undefined){
      var up = document.createElement('div');
      up.className = 'dp-row up';
      up.innerHTML = '<span class="ic">↑</span><span>.. (up one level)</span>';
      up.addEventListener('click', function(){ loadDp(data.up || '/'); });
      list.appendChild(up);
    }
    (data.items || []).forEach(function(it){
      var row = document.createElement('div');
      row.className = 'dp-row';
      row.innerHTML = '<span class="ic">📁</span><span>'+escHtml(it.name)+'</span>';
      row.addEventListener('click', function(){ loadDp(it.path); });
      list.appendChild(row);
    });
    if((!data.items || !data.items.length) && data.up === undefined){
      list.innerHTML = '<div class="muted" style="padding:14px;text-align:center">No sub-folders here. Use this folder or go up.</div>';
    } else if(!data.items || !data.items.length){
      var none = document.createElement('div');
      none.className = 'muted';
      none.style.cssText = 'padding:10px 12px;text-align:center;font-size:12px';
      none.textContent = 'No sub-folders inside this folder.';
      list.appendChild(none);
    }
    document.getElementById('dpUseBtn').onclick = function(){
      if(dpTargetInput){
        var inp = document.getElementById(dpTargetInput);
        if(inp){ inp.value = dpCurrentPath; inp.focus(); }
      }
      closeModal('m-dirpicker');
    };
  }

  // ---- XHR upload with live progress -----------------------------------
  var currentXHR = null;
  var uploadStart = 0;
  function humanBytes(n){
    if(!isFinite(n) || n<0) return '0 B';
    var u=['B','KB','MB','GB','TB']; var i=0;
    while(n>=1024 && i<u.length-1){ n/=1024; i++; }
    return (i===0?n.toFixed(0):n.toFixed(1)) + ' ' + u[i];
  }
  function humanSeconds(s){
    if(!isFinite(s) || s<0) return '—';
    if(s<60) return Math.ceil(s)+'s';
    if(s<3600){ var m=Math.floor(s/60); return m+'m '+Math.ceil(s-m*60)+'s'; }
    var h=Math.floor(s/3600); return h+'h '+Math.floor((s-h*3600)/60)+'m';
  }
  function setUpProgress(loaded, total){
    var pct = total>0 ? Math.min(100, Math.round(loaded/total*100)) : 0;
    document.getElementById('upBar').style.width = pct+'%';
    document.getElementById('upPct').textContent = pct+'%';
    document.getElementById('upStats').textContent = humanBytes(loaded)+' / '+humanBytes(total);
    var elapsed = (Date.now()-uploadStart)/1000;
    var rate = elapsed>0 ? loaded/elapsed : 0;
    var eta = rate>0 ? (total-loaded)/rate : 0;
    document.getElementById('upSpeed').textContent = humanBytes(rate)+'/s';
    document.getElementById('upEta').textContent = (loaded>=total && total>0) ? 'done' : humanSeconds(eta);
  }
  window.cancelUpload = function(){
    if(currentXHR){ try{ currentXHR.abort(); }catch(_e){} }
    currentXHR = null;
    closeModal('m-upload-progress');
    toast('Upload cancelled','bad');
  };
  function startXHRUpload(form){
    var files = form.querySelector('input[type=file]');
    if(!files || !files.files || !files.files.length){ return false; }
    var fd = new FormData(form);
    var nFiles = files.files.length;
    document.getElementById('upTitle').textContent = nFiles>1 ? 'Uploading '+nFiles+' files…' : 'Uploading file…';
    document.getElementById('upSubtitle').textContent = nFiles>1 ? files.files[0].webkitRelativePath || files.files[0].name : files.files[0].name;
    document.getElementById('upBar').style.width = '0%';
    document.getElementById('upPct').textContent = '0%';
    document.getElementById('upStats').textContent = '0 B / 0 B';
    document.getElementById('upSpeed').textContent = '0 B/s';
    document.getElementById('upEta').textContent = '—';
    closeModal(form.dataset.modal||'m-upload');
    openModal('m-upload-progress');

    var xhr = new XMLHttpRequest();
    currentXHR = xhr;
    uploadStart = Date.now();
    function fail(reason){
      currentXHR = null;
      closeModal('m-upload-progress');
      toast(reason, 'bad');
    }
    xhr.upload.addEventListener('progress', function(e){
      if(e.lengthComputable){ setUpProgress(e.loaded, e.total); }
    });
    xhr.upload.addEventListener('load', function(){
      setUpProgress(1,1);
      document.getElementById('upSubtitle').textContent = 'Server is finalising the upload…';
    });
    xhr.upload.addEventListener('error', function(){ fail('Upload failed (connection dropped mid-transfer)'); });
    xhr.addEventListener('load', function(){
      if(xhr.status >= 400){
        fail('Upload rejected by server (HTTP ' + xhr.status + ')');
        return;
      }
      currentXHR = null;
      closeModal('m-upload-progress');
      if(xhr.responseURL){ window.location = xhr.responseURL; }
      else { window.location.reload(); }
    });
    xhr.addEventListener('error', function(){
      var msg = 'Upload failed';
      if(xhr.status){ msg += ' (HTTP ' + xhr.status + ')'; }
      else { msg += ' — server unreachable or connection blocked. If a reverse proxy sits in front, check client_max_body_size + proxy_request_buffering.'; }
      fail(msg);
    });
    xhr.addEventListener('timeout', function(){ fail('Upload timed out'); });
    xhr.addEventListener('abort', function(){ currentXHR = null; });
    // Same-origin relative URL — avoids accidental scheme/origin drift if the
    // form's resolved action picks up a different host.
    var url = window.location.pathname + (window.location.search || '');
    xhr.timeout = 0;
    xhr.open('POST', url);
    xhr.send(fd);
    return true;
  }
  document.addEventListener('submit', function(e){
    var f = e.target;
    if(!f || !f.classList || !f.classList.contains('js-upload')) return;
    if(startXHRUpload(f)){ e.preventDefault(); }
  }, true);
})();
</script>
{{end}}

{{define "databases"}}
<div class="page-head"><div><h1>Databases</h1></div><div class="actions"><a class="btn" href="/phpmyadmin/" target="_blank" rel="noopener">{{icon "external"}} phpMyAdmin</a></div></div>

{{if .Created}}<div class="card credentials">{{icon "key"}}
  <div><strong>Database ready</strong> <span class="mono pill">{{.Created}}</span> · user <span class="mono pill">{{.User}}</span> · password <span class="mono pill">{{.Password}}</span><div class="muted" style="font-weight:500;margin-top:4px">Save this password — it is shown only once.</div></div>
</div>{{end}}
{{if .DBUser}}<div class="card credentials">{{icon "key"}}
  <div><strong>User ready</strong> <span class="mono pill">{{.DBUser}}</span> · password <span class="mono pill">{{.DBPass}}</span>{{if .DBName}} · on <span class="mono pill">{{.DBName}}</span>{{end}}<div class="muted" style="font-weight:500;margin-top:4px">Shown only once.</div></div>
</div>{{end}}

<div class="pk-toolbar">
  <button class="btn primary" data-click="openModal" data-arg="m-dbs-newdb">{{icon "plus"}} Add database</button>
  {{if gt (len .Databases) 1}}<div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find a database" aria-label="Find a database" data-find=".db-card"></div>{{end}}
</div>

{{range .Databases}}
<div class="card db-card">
  <div class="db-head">
    <div class="db-title">{{icon "database"}} <span class="mono">{{.Name}}</span></div>
    <div class="actions">
      <a class="btn mini" href="/pma-login?user={{.Name}}&db={{.Name}}" target="_blank">{{icon "terminal"}} Open in phpMyAdmin</a>
      <button class="btn mini" data-click="dbsOpenAddUser" data-arg="{{.Name}}">{{icon "plus"}} Add user</button>
      {{if $.DBLogins}}<button class="btn mini" data-click="openGrant" data-arg="{{.Name}}">{{icon "key"}} Give access</button>{{end}}
      <form method="post" action="/databases" data-confirm="Drop database {{.Name}}? This deletes all tables and the matching user." style="display:inline">
        <input type="hidden" name="target" value="{{.Name}}">
        <button class="btn mini danger" name="action" value="delete">{{icon "trash"}} Drop</button>
      </form>
    </div>
  </div>
  {{if .Users}}<table class="flat">
    <thead><tr><th>User</th><th>Host</th><th class="right-col">Actions</th></tr></thead>
    <tbody>
      {{range .Users}}<tr>
        <td class="mono"><strong>{{.Login}}</strong></td>
        <td class="muted mono">{{.Host}}</td>
        <td class="right-col"><div class="actions" style="justify-content:flex-end">
          <a class="btn mini" href="/pma-login?user={{.Login}}" target="_blank" title="Sign in to phpMyAdmin as this user">{{icon "terminal"}}</a>
          <button class="btn mini" data-click="dbsOpenResetUser" data-arg="{{.Login}}">{{icon "key"}} Reset password</button>
          <form method="post" action="/databases" data-confirm="Drop user {{.Login}} and revoke access?" style="display:inline">
            <input type="hidden" name="user" value="{{.Login}}">
            <button class="btn mini danger" name="action" value="user-delete">{{icon "trash"}}</button>
          </form>
        </div></td>
      </tr>{{end}}
    </tbody>
  </table>
  {{else}}<p class="muted" style="margin:6px 0 0">No users yet — add one with the button above.</p>{{end}}
</div>
{{else}}
  <div class="card empty">
    <div class="empty-ic">{{icon "database"}}</div>
    <h3>No databases yet</h3><p>Add one here, or let hostQ create it when you install WordPress or Laravel.</p>
  </div>
{{end}}

<!-- New database modal -->
<div class="modal-bg" id="m-dbs-newdb"><div class="modal" style="max-width:560px">
  <h3>Add database</h3>
  <p class="muted">Creates a database, a matching user, and a grant. Anything left blank is auto-generated. Prefix <span class="mono">hostq_</span> is added so panel-managed databases stand out.</p>
  <form method="post" action="/databases">
    <div class="field"><label>Database name <span class="muted" style="font-weight:500">(becomes <span class="mono">hostq_&lt;name&gt;</span>)</span></label><input class="input mono" name="name" placeholder="project_name" required autofocus></div>
    <div class="row">
      <div class="field"><label>Username <span class="muted" style="font-weight:500">(optional)</span></label><input class="input mono" name="user" placeholder="auto"></div>
      <div class="field"><label>Password <span class="muted" style="font-weight:500">(optional)</span></label><input class="input mono" name="password" type="text" placeholder="auto"></div>
    </div>
    <ul class="muted" style="font-size:11.5px;margin:4px 0 12px;padding-left:18px;line-height:1.55">
      <li>Letters, digits, and underscore only — username max 32 chars.</li>
      <li>If you set the password manually, make it 12+ chars with a mix of cases / digits / specials.</li>
      <li>Full privileges on the new database are granted to the user.</li>
    </ul>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-dbs-newdb">Cancel</button><button class="btn primary" name="action" value="create">{{icon "check"}} Create</button></div>
  </form>
</div></div>

{{template "grantmodal" .}}
<!-- Add user modal (populated by JS) -->
<div class="modal-bg" id="m-dbs-adduser"><div class="modal" style="max-width:520px">
  <h3>{{icon "plus"}} Add user</h3>
  <p class="muted">User receives full privileges on <span class="mono" id="dbs-mu-db"></span>.</p>
  <form method="post" action="/databases">
    <input type="hidden" name="target" id="dbs-mu-target">
    <div class="field"><label>Username</label><input class="input mono" name="user" placeholder="app_user" required></div>
    <div class="field"><label>Password <span class="muted" style="font-weight:500">(optional — auto-generates 20 chars)</span></label><input class="input mono" name="password" type="text" placeholder="auto"></div>
    <ul class="muted" style="font-size:11.5px;margin:0 0 12px;padding-left:18px;line-height:1.55">
      <li>Username: letters, digits, underscore only, max 32 chars.</li>
      <li>If you set a password, use 12+ characters with mixed cases / digits / specials.</li>
    </ul>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-dbs-adduser">Cancel</button><button class="btn primary" name="action" value="user-create">{{icon "check"}} Add user</button></div>
  </form>
</div></div>

<!-- Reset password modal -->
<div class="modal-bg" id="m-dbs-resetuser"><div class="modal">
  <h3>{{icon "key"}} Reset password</h3>
  <p class="muted">Sets a new password for user <span class="mono" id="dbs-ru-user-label"></span>.</p>
  <form method="post" action="/databases">
    <input type="hidden" name="user" id="dbs-ru-user">
    <div class="field"><label>New password (8+ chars)</label><input class="input mono" name="password" type="text" minlength="8" required></div>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-dbs-resetuser">Cancel</button><button class="btn primary" name="action" value="user-password">{{icon "check"}} Reset</button></div>
  </form>
</div></div>

<script>
function dbsOpenAddUser(db){ document.getElementById('dbs-mu-db').textContent=db; document.getElementById('dbs-mu-target').value=db; openModal('m-dbs-adduser'); }
function dbsOpenResetUser(u){ document.getElementById('dbs-ru-user-label').textContent=u; document.getElementById('dbs-ru-user').value=u; openModal('m-dbs-resetuser'); }
</script>
{{end}}

{{define "php"}}
<div class="page-head"><div><h1>PHP</h1><p>What customers may choose, and what new websites start with.</p></div><div class="actions"><a class="btn" href="/services">{{icon "download"}} Install or remove versions</a></div></div>
{{if .Installed}}<form method="post" action="/php" class="pk-box" data-busy="Saving…">
  <div class="pk-box-h">Versions</div>
  <table><thead><tr><th>Version</th><th>Status</th><th>Websites</th><th>Customers may choose it</th><th>For new websites</th></tr></thead><tbody>
    <tr><td colspan="4">Let hostQ choose <span class="muted">(now PHP {{.Auto}})</span></td><td><input type="radio" name="default" value="" aria-label="Let hostQ choose the version for new websites"{{if not .Default}} checked{{end}}></td></tr>
    {{range $v := .Installed}}<tr><td><b>PHP {{$v}}</b></td><td>{{range $.PHP}}{{if eq .Version $v}}{{if eq .Status "active"}}<span class="state on">Running</span>{{else}}<span class="state">Starts when it is used</span>{{end}}{{end}}{{end}}</td><td>{{index $.Uses $v}}</td>
      <td><label class="actions"><input type="checkbox" name="offer" value="{{$v}}"{{if not (index $.Hidden $v)}} checked{{end}}> Offer PHP {{$v}}</label></td>
      <td><input type="radio" name="default" value="{{$v}}" aria-label="PHP {{$v}} for new websites"{{if eq $.Default $v}} checked{{end}}></td></tr>{{end}}</tbody></table>
  <div class="pk-box-b"><button class="btn primary" name="action" value="versions">Save versions</button> <span class="muted" style="margin-left:8px">Websites that already use a version keep it. You can choose every version yourself.</span></div></form>

<form method="post" action="/php" class="pk-box" id="ext" data-busy="Saving…" data-hint="New extensions are downloaded first." data-confirm="Save the extensions of PHP {{.ExtFor}}? An extension that you turn off stops working on every website that uses PHP {{.ExtFor}}.">
  <input type="hidden" name="version" value="{{.ExtFor}}">
  <div class="pk-box-h"><span>Extensions</span><div class="find" style="font-weight:400;font-size:14px">{{icon "search"}}<input class="input" type="search" placeholder="Find an extension" aria-label="Find an extension" data-find="#exts tr"></div></div>
  <div class="pk-box-b" style="padding-bottom:0"><nav class="subtabs" style="padding-top:0" aria-label="PHP version">{{range .Installed}}<a href="/php?v={{.}}#ext"{{if eq . $.ExtFor}} class="active" aria-current="page"{{end}}>PHP {{.}}</a>{{end}}</nav>
    <p class="muted" style="margin:0 0 12px">"Websites may choose" keeps an extension off until a website turns it on for itself. That needs a website with its own user.</p></div>
  <table class="exts"><thead><tr><th>Extension</th><th>Every website</th><th>Websites may choose</th><th>Off</th></tr></thead><tbody id="exts">
    {{range .Exts}}<tr><td><b class="mono">{{.Name}}</b>{{if not .Installed}} <span class="badge">not downloaded</span>{{end}}</td>
      <td><input type="radio" name="ext_{{.Name}}" value="all" aria-label="{{.Name}} for every website"{{if eq .State "all"}} checked{{end}}></td>
      <td>{{if .Zend}}<span class="muted" title="This one can only be on or off for all websites">not possible</span>{{else}}<input type="radio" name="ext_{{.Name}}" value="choose" aria-label="Websites may choose {{.Name}}"{{if eq .State "choose"}} checked{{end}}>{{end}}</td>
      <td><input type="radio" name="ext_{{.Name}}" value="off" aria-label="{{.Name}} off"{{if eq .State "off"}} checked{{end}}></td></tr>{{end}}</tbody></table>
  <div class="pk-box-b"><button class="btn primary" name="action" value="extensions">Save extensions of PHP {{.ExtFor}}</button></div></form>
{{else}}<div class="card empty"><span class="eic">{{icon "php"}}</span><h3>No PHP version is installed</h3><p>Install one on the Services page.</p><a class="btn primary" href="/services">Open Services</a></div>{{end}}

<div class="pk-box">
  <div class="pk-box-h">Websites</div>
  <table><thead><tr><th>Website</th><th>PHP version</th><th></th></tr></thead><tbody>
    {{range .Sites}}{{$v := .PHPVersion}}<tr><td><a href="/site?domain={{.Domain}}&tab=php">{{.Domain}}</a></td>
      <td colspan="2"><form method="post" action="/php" class="actions" data-busy="Switching…"><input type="hidden" name="domain" value="{{.Domain}}">
        <select class="input" name="version" aria-label="PHP version for {{.Domain}}" style="width:auto">{{range $.PHP}}{{if or (ne .Status "missing") (eq .Version $v)}}<option {{if eq .Version $v}}selected{{end}}>{{.Version}}</option>{{end}}{{end}}</select>
        <button class="btn">Switch version</button></form></td></tr>
    {{else}}<tr><td class="muted" colspan="3">No websites yet.</td></tr>{{end}}</tbody></table>
</div>
{{end}}

{{define "services"}}
<div class="page-head"><div><h1>Services</h1><p>Install, start and stop the software on this server.</p></div></div>
<div class="pk-toolbar">
  <div class="find">{{icon "search"}}<input class="input" type="search" placeholder="Find a service" aria-label="Find a service" data-find="#svc tr"></div>
</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Service</th><th>Status</th><th>Version</th><th></th></tr></thead>
    <tbody id="svc">
      {{range .Services}}<tr>
        <td><div class="svc"><span class="svc-ic">{{icon (svcicon .ID)}}</span><div>
          <strong>{{.Name}}</strong>
          <div class="muted" style="font-size:13px;max-width:62ch">{{.Description}}</div></div></div>
        </td>
        <td>{{if not .Installed}}<span class="state">Not installed</span>{{else if not .Service}}<span class="state on">Installed</span>{{else if .Active}}<span class="state on">Running</span>{{else}}<span class="state off">Stopped</span>{{end}}</td>
        <td class="mono muted">{{if .Version}}{{.Version}}{{else}}—{{end}}</td>
        <td class="right-col"><div class="actions" style="justify-content:flex-end">
          {{if .Installed}}
            {{if .Service}}
              {{if .Active}}
                <form method="post" style="display:inline"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini" name="action" value="restart">{{icon "refresh"}} Restart</button></form>
                <form method="post" style="display:inline"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini" name="action" value="stop">{{icon "stop"}} Stop</button></form>
              {{else}}
                <form method="post" style="display:inline"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini primary" name="action" value="start">{{icon "play"}} Start</button></form>
              {{end}}
            {{end}}
            {{if .Apt}}<form method="post" style="display:inline" data-confirm="Uninstall {{.Name}}? Configuration files will be purged."><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="uninstall">{{icon "trash"}} Uninstall</button></form>{{end}}
          {{else}}
            {{if .Apt}}<form method="post" style="display:inline"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini" name="action" value="install">{{icon "download"}} Install</button></form>{{else}}<span class="muted">built-in</span>{{end}}
          {{end}}
        </div></td>
      </tr>{{else}}<tr><td colspan="4" class="muted">No managed components declared.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "cron"}}
<div class="page-head"><div><h1>Scheduled Tasks</h1><p>Commands the server runs by itself at set times.</p></div></div>
<div class="pk-toolbar"><button class="btn primary" type="button" data-click="openModal" data-arg="m-cron">{{icon "plus"}} Add task</button></div>
<div class="modal-bg" id="m-cron"><div class="modal"><h3>Add task</h3><p class="muted">It starts at the next matching time.</p>
  <form method="post">
    <div class="row">
      <div class="field"><label>Job name</label><input class="input" name="name" placeholder="daily clean cache"></div>
      <div class="field"><label>User</label><select class="input" name="user"><option>root</option><option>www-data</option></select></div>
    </div>
    <div class="row">
      <div class="field" style="min-width:74px"><label>Minute</label><input class="input mono" name="minute" placeholder="*"></div>
      <div class="field" style="min-width:74px"><label>Hour</label><input class="input mono" name="hour" placeholder="*"></div>
      <div class="field" style="min-width:74px"><label>Day</label><input class="input mono" name="day" placeholder="*"></div>
      <div class="field" style="min-width:74px"><label>Month</label><input class="input mono" name="month" placeholder="*"></div>
      <div class="field" style="min-width:74px"><label>Weekday</label><input class="input mono" name="weekday" placeholder="*"></div>
    </div>
    <div class="field"><label>Command</label><input class="input mono" name="command" placeholder="/usr/bin/php /var/www/site/htdocs/cron.php"></div>
    <p class="muted" style="margin:0">Use <span class="mono">*</span> for every, a number, or <span class="mono">*/15</span> for every 15. For example, minute <span class="mono">0</span> and hour <span class="mono">3</span> runs daily at 03:00.</p>
    <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-cron">Cancel</button><button class="btn primary" name="action" value="create">Add task</button></div>
  </form>
</div></div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Name</th><th>Schedule</th><th>User</th><th>Command</th><th>Source</th><th class="right-col"></th></tr></thead>
    <tbody>
      {{range .Jobs}}<tr>
        <td>{{.Name}}</td>
        <td class="mono">{{.Schedule}}</td>
        <td>{{.User}}</td>
        <td class="mono muted">{{.Command}}</td>
        <td>{{if eq .Source "managed"}}<span class="badge info">managed</span>{{else}}<span class="badge">{{.Source}}</span>{{end}}</td>
        <td class="right-col">{{if eq .Source "managed"}}<form method="post" data-confirm="Delete this task? It will not run again."><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="delete">{{icon "trash"}}</button></form>{{end}}</td>
      </tr>{{else}}<tr><td colspan="6" class="muted">No scheduled tasks yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "account"}}
<div class="page-head">
  <div><h1>Account &amp; Access</h1><p>Your password, the panel's own address, and who may reach it.</p></div>
</div>
<div class="card"><div class="toolbar" style="margin:0"><div><h2>Password</h2><p class="muted" style="margin:0">You are signed in as <b>{{if .Account}}{{.Account.Username}}{{else}}admin{{end}}</b>.</p></div>
  <button type="button" class="btn" data-click="openModal" data-arg="m-pass">{{icon "key"}} Change password</button></div></div>
<div class="modal-bg" id="m-pass"><div class="modal">
    <h3>Change password</h3><p class="muted">Use at least 10 characters.</p>
    <form method="post">
      <div class="field"><label>Current password</label><input class="input" type="password" name="current" required></div>
      <div class="field"><label>New password</label><input class="input" type="password" name="next" minlength="10" required></div>
      <div class="field"><label>Confirm new password</label><input class="input" type="password" name="confirm" minlength="10" required></div>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-pass">Cancel</button><button class="btn primary">Change password</button></div>
    </form>
</div></div>

<div class="card" id="two-step">
  <h2>Two-step login</h2>
  {{if .StepKey}}
    <p class="muted" style="margin-top:4px">Add this key to an authenticator app such as Aegis, Google Authenticator or 1Password. On your phone you can also <a href="{{.StepLink}}">open it in the app</a>.</p>
    <p class="mono" style="font-size:16px;overflow-wrap:anywhere"><b>{{.StepKey}}</b></p>
    <form method="post" action="/account"><div class="row">
      <div class="field"><label for="ts-code">Code that the app shows</label><input class="input mono" id="ts-code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required></div>
      <button class="btn primary" name="action" value="2fa-confirm" style="align-self:flex-end">Turn on</button></div></form>
  {{else}}{{$on := and .Account .Account.TOTPSecret}}
    <p class="muted" style="margin-top:4px">{{if $on}}On. Signing in needs your password and a code from your phone. If you lose the phone, run <span class="mono">sudo hostq 2fa-off</span> on the server.{{else}}Off. With it, a stolen password alone is not enough to get in.{{end}}</p>
    <form method="post" action="/account"><div class="row">
      <div class="field"><label for="ts-pass">Your password</label><input class="input" id="ts-pass" type="password" name="current" autocomplete="current-password" required></div>
      {{if $on}}<button class="btn danger" name="action" value="2fa-off" style="align-self:flex-end" data-confirm="Turn off two-step login?">Turn off</button>{{else}}<button class="btn primary" name="action" value="2fa-start" style="align-self:flex-end">Set up</button>{{end}}</div></form>
  {{end}}
</div>

<div class="card" id="panel-address">
  <h2>Panel address</h2>
  <p class="muted" style="margin-top:4px">The setup port uses a certificate that hostQ made itself, so the connection is encrypted but browsers warn. Give the panel a hostname with a free certificate, sign in there, then close the setup port with <span class="mono">sudo ufw delete allow {{.Port}}/tcp</span>.</p>

  {{if .PanelHost.Hostname}}
    <div class="card credentials" style="margin:12px 0 0">{{icon "check"}}
      <div>
        <strong>Current:</strong> <a class="mono pill" href="{{if .PanelHost.SSL}}https{{else}}http{{end}}://{{.PanelHost.Hostname}}/" target="_blank" >{{if .PanelHost.SSL}}https://{{else}}http://{{end}}{{.PanelHost.Hostname}}/</a>
        {{if .PanelHost.SSL}}<span class="badge ok" style="margin-left:6px">{{icon "shield"}} SSL on</span>{{else}}<span class="badge" style="margin-left:6px">HTTP only</span>{{end}}
        <div class="muted" style="font-weight:500;margin-top:4px">Configured {{.PanelHost.Updated}}{{if .PanelHost.Email}} · cert email {{.PanelHost.Email}}{{end}}.</div>
      </div>
    </div>
    <hr class="sep">
    <div class="actions">
      <form method="post" action="/account" style="display:inline">
        <input type="hidden" name="hostname" value="{{.PanelHost.Hostname}}">
        <input type="hidden" name="email" value="{{.PanelHost.Email}}">
        <input type="hidden" name="ssl" value="1">
        <button class="btn" name="action" value="panel-host-set">{{icon "refresh"}} Re-issue SSL</button>
      </form>
      <form method="post" action="/account" data-confirm="Remove {{.PanelHost.Hostname}}? You then sign in at https://your-server-ip:{{.Port}}. If you closed that port, open it in the firewall first, or you lose access." style="display:inline">
        <button class="btn danger" name="action" value="panel-host-remove">{{icon "trash"}} Remove panel hostname</button>
      </form>
    </div>
  {{else}}
    <form method="post" action="/account" style="margin-top:10px">
      <div class="row">
        <div class="field"><label>Hostname</label><input class="input mono" name="hostname" placeholder="panel.example.com" required pattern="[a-zA-Z0-9.-]+\.[a-zA-Z0-9-]{2,}"></div>
        <div class="field"><label>Admin email <span class="muted" style="font-weight:500">(required for SSL)</span></label><input class="input" name="email" type="email" placeholder="admin@example.com"></div>
      </div>
      <div class="field" style="margin-bottom:6px"><label style="display:inline-flex;align-items:center;gap:6px;font-weight:600"><input type="checkbox" name="ssl" value="1" checked> Enable HTTPS via Let's Encrypt</label></div>
      <button class="btn primary" name="action" value="panel-host-set">{{icon "shield"}} Set up panel hostname</button>
      <ul class="muted" style="font-size:12px;margin:10px 0 0;padding-left:18px;line-height:1.6">
        <li>DNS A record for the hostname must already point at this server — certbot validates ownership over port 80.</li>
        <li>If certbot fails (DNS not propagated, port 80 blocked, Cloudflare proxy on) the vhost is still set up on HTTP — re-issue once DNS is right.</li>
        <li>If you're behind Cloudflare, set the DNS record to <strong>grey-cloud (DNS only)</strong> for the cert issue, then flip back to <strong>orange (proxied)</strong> with SSL/TLS mode set to <strong>Full (strict)</strong>.</li>
      </ul>
    </form>
  {{end}}
</div>

<div class="card" id="allowlist">
  <h2>{{icon "shield"}} Admin IP allowlist</h2>
  <p class="muted" style="margin-top:4px">When this is on, only these addresses can open the administrator pages, all of them. Customers can still sign in from anywhere. The server itself (<span class="mono">127.0.0.1</span>) always can, for example through an SSH tunnel.</p>

  <div class="row" style="align-items:center;gap:14px;margin:10px 0 0">
    <div>
      <strong>Status:</strong>
      {{if .Allowlist.Enabled}}<span class="badge ok">{{icon "check"}} Enabled</span>{{else}}<span class="badge">Disabled</span>{{end}}
      <span class="muted" style="margin-left:10px">Your current IP: <span class="mono pill">{{.ClientIP}}</span></span>
    </div>
    <form method="post" action="/account" style="margin-left:auto">
      <input type="hidden" name="enabled" value="{{if .Allowlist.Enabled}}0{{else}}1{{end}}">
      <button class="btn {{if .Allowlist.Enabled}}danger{{else}}primary{{end}}" name="action" value="allow-toggle">
        {{if .Allowlist.Enabled}}{{icon "x"}} Disable allowlist{{else}}{{icon "shield"}} Enable allowlist{{end}}
      </button>
    </form>
  </div>

  <hr class="sep">

  <form method="post" action="/account">
    <div class="row">
      <div class="field"><label>IP or CIDR</label><input class="input mono" name="cidr" placeholder="203.0.113.5  or  203.0.113.0/24" value="{{.ClientIP}}" required></div>
      <div class="field"><label>Note <span class="muted" style="font-weight:500">(optional)</span></label><input class="input" name="note" placeholder="Home office"></div>
    </div>
    <button class="btn primary" name="action" value="allow-add">{{icon "plus"}} Add entry</button>
  </form>

  {{if .Allowlist.Entries}}
  <table style="margin-top:12px">
    <thead><tr><th>CIDR / IP</th><th>Note</th><th>Added</th><th></th></tr></thead>
    <tbody>
      {{range .Allowlist.Entries}}<tr>
        <td class="mono">{{.CIDR}}</td>
        <td>{{if .Note}}{{.Note}}{{else}}<span class="muted">—</span>{{end}}</td>
        <td class="mono muted">{{.Added}}</td>
        <td style="text-align:right">
          <form method="post" action="/account" data-confirm="Remove {{.CIDR}} from the allowlist?" style="display:inline">
            <input type="hidden" name="cidr" value="{{.CIDR}}">
            <button class="btn danger" name="action" value="allow-remove">{{icon "trash"}} Remove</button>
          </form>
        </td>
      </tr>{{end}}
    </tbody>
  </table>
  {{else}}
  <p class="muted" style="margin-top:12px">No allowlist entries yet. Add at least one before enabling the allowlist, or only <span class="mono">127.0.0.1</span> will reach the admin area.</p>
  {{end}}
</div>
{{end}}

{{define "firewall"}}
<div class="page-head">
  <div><h1>Firewall</h1><p>Choose which ports are open, and see who fail2ban has blocked for repeated attacks.</p></div>
  <div class="actions">
    {{if .State.Installed}}
      {{if .State.Running}}
        <form method="post" action="/firewall" style="display:inline"><button class="btn" name="action" value="reload">{{icon "refresh"}} Reload config</button></form>
        <form method="post" action="/firewall" style="display:inline" data-confirm="Stop fail2ban? Banned IPs will be released until it restarts."><button class="btn danger" name="action" value="stop">{{icon "x"}} Stop</button></form>
      {{else}}
        <form method="post" action="/firewall" style="display:inline"><button class="btn primary" name="action" value="start">{{icon "check"}} Start fail2ban</button></form>
      {{end}}
    {{else}}
      <form method="post" action="/firewall" style="display:inline"><button class="btn primary" name="action" value="install">{{icon "download"}} Install fail2ban</button></form>
    {{end}}
  </div>
</div>

{{template "ufwcard" .UFW}}

<div class="card">
  <h2>{{icon "shield"}} Fail2ban</h2>
  <div class="row" style="gap:12px;margin-top:4px">
    <div>Fail2ban: {{if .State.Installed}}<span class="badge ok">{{icon "check"}} installed</span>{{else}}<span class="badge bad">not installed</span>{{end}}</div>
    <div>Service: {{if .State.Running}}<span class="badge ok">{{icon "check"}} active</span>{{else}}<span class="badge">inactive</span>{{end}}</div>
    <div>Jails: <span class="badge">{{len .State.Jails}}</span></div>
  </div>
  {{if not .State.Installed}}<p class="muted" style="margin-top:8px">Fail2ban blocks an address after repeated failed logins. Install it to protect SSH straight away.</p>{{end}}
</div>

{{if .State.Jails}}
{{range .State.Jails}}
<div class="card">
  <h2>{{icon "shield"}} {{.Name}}</h2>
  <div class="row" style="gap:14px;margin-top:4px">
    <div>Currently banned: <span class="badge {{if gt .Currently 0}}bad{{else}}ok{{end}}">{{.Currently}}</span></div>
    <div>Total banned: <span class="badge">{{.Total}}</span></div>
  </div>
  {{if .Error}}<p class="muted" style="margin-top:8px">Error: {{.Error}}</p>{{end}}
  {{if .BannedIPs}}
  <table style="margin-top:12px">
    <thead><tr><th>IP</th><th></th></tr></thead>
    <tbody>
      {{$jail := .Name}}
      {{range .BannedIPs}}<tr>
        <td class="mono">{{.}}</td>
        <td style="text-align:right">
          <form method="post" action="/firewall" style="display:inline" data-confirm="Unban {{.}} from {{$jail}}?">
            <input type="hidden" name="jail" value="{{$jail}}">
            <input type="hidden" name="ip" value="{{.}}">
            <button class="btn" name="action" value="unban">{{icon "check"}} Unban</button>
          </form>
        </td>
      </tr>{{end}}
    </tbody>
  </table>
  {{else}}
  <p class="muted" style="margin-top:8px">No active bans on this jail.</p>
  {{end}}
</div>
{{end}}
{{else if .State.Installed}}
<div class="card"><p class="muted">fail2ban is installed but no jails are reporting yet — start the daemon or check <span class="mono">/etc/fail2ban/jail.local</span>.</p></div>
{{end}}
{{end}}

{{define "audit"}}
<div class="page-head">
  <div><h1>Activity Log</h1><p>The last 200 things done in this panel, newest first.</p></div>
</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Timestamp</th><th>Action</th><th>Status</th><th>Target</th></tr></thead>
    <tbody>
      {{range .Entries}}<tr>
        <td class="mono">{{.Timestamp}}</td>
        <td><span class="badge">{{.Action}}</span></td>
        <td>{{if eq .Status "success"}}<span class="badge ok">{{icon "check"}} {{.Status}}</span>{{else}}<span class="badge bad">{{icon "alert"}} {{.Status}}</span>{{end}}</td>
        <td class="mono muted">{{.Target}}</td>
      </tr>{{else}}<tr><td colspan="4" class="muted">No audit entries yet.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "siteadd"}}
<div class="page-head">
  <div><h1>Add website</h1></div>
</div>
{{if .Error}}<div class="alert bad">{{icon "alert"}} {{.Error}}</div>{{end}}
{{if .Output}}<pre class="mono" style="background:var(--surface-2);color:var(--ink);padding:14px;border-radius:8px;font-size:12px;line-height:1.55;overflow:auto;max-height:340px;border:1px solid var(--card-line);white-space:pre-wrap">{{.Output}}</pre>{{end}}
<form method="post" action="/sites/add">
  <div class="card">
    <h3>How do you want to start?</h3>
    {{template "starters" .}}

    <div class="row">
      <div class="field"><label>Domain</label><input class="input mono" name="domain" placeholder="example.com" value="{{.Domain}}" required autofocus></div>
      <div class="field"><label>Document root <span class="muted" style="font-weight:500">(under /var/www/&lt;domain&gt;/)</span></label><input class="input mono" name="docroot" placeholder="htdocs" value="htdocs"></div>
    </div>
  </div>

  <div class="card" id="wpFields" style="display:none">
    <h3>WordPress admin account</h3>
    <p class="muted">You'll use these credentials to sign in to <span class="mono">/wp-admin</span>.</p>
    <div class="row">
      <div class="field"><label>Site title</label><input class="input" name="wp_title" placeholder="My WordPress site"></div>
      <div class="field"><label>Admin email</label><input class="input" name="wp_email" type="email" placeholder="admin@example.com"></div>
    </div>
    <div class="row">
      <div class="field"><label>Admin username</label><input class="input mono" name="wp_user" placeholder="admin"></div>
      <div class="field"><label>Admin password <span class="muted" style="font-weight:500">(10+ chars)</span></label><input class="input mono" name="wp_pass" type="text" minlength="10" placeholder="strong password"></div>
    </div>
    <ul class="muted" style="font-size:12px;margin:6px 0 0;padding-left:18px">
      <li>At least one lowercase character</li>
      <li>At least one uppercase character</li>
      <li>At least one number</li>
      <li>At least one special character</li>
      <li>10 characters minimum</li>
    </ul>
  </div>

  <div class="actions" style="margin-top:12px">
    <a class="btn" href="/sites">Cancel</a>
    <button class="btn primary" type="submit">{{icon "plus"}} Add website</button>
  </div>
</form>
<script>
(function(){
  var cards = document.querySelectorAll('.mode-card');
  var wpFields = document.getElementById('wpFields');
  function refresh(){
    cards.forEach(function(c){
      var r = c.querySelector('input[type=radio]');
      c.classList.toggle('checked', r.checked);
    });
    var picked = document.querySelector('.mode-card input[type=radio]:checked');
    if(picked && picked.value === 'wordpress'){
      wpFields.style.display = '';
      ['wp_title','wp_user','wp_pass','wp_email'].forEach(function(n){
        var i = document.querySelector('[name="'+n+'"]');
        if(i) i.required = true;
      });
    } else {
      wpFields.style.display = 'none';
      ['wp_title','wp_user','wp_pass','wp_email'].forEach(function(n){
        var i = document.querySelector('[name="'+n+'"]');
        if(i) i.required = false;
      });
    }
  }
  window.pickMode = refresh;
  refresh();
})();
</script>
{{end}}

{{define "fileedit"}}
<div class="page-head">
  <div>
    <h1>{{.Name}}</h1>
    <p class="muted mono">{{.Path}}</p>
  </div>
  <a class="btn" href="/files?path={{.Parent}}">{{icon "chevronUp"}} Back to files</a>
</div>
<form method="post" action="/file-edit" id="editForm">
  <input type="hidden" name="path" value="{{.Path}}">
  <div class="edit-toolbar">
    <button class="btn primary" type="submit">{{icon "check"}} Save</button>
    <a class="btn" href="/files?path={{.Parent}}" id="editDiscardBtn">{{icon "x"}} Discard</a>
    <span class="grow"></span>
    <span class="meta">size <strong>{{.Size}}</strong> · mode <strong class="mono">{{.Mode}}</strong> · modified <strong>{{.ModTime}}</strong></span>
    <label class="meta" style="display:inline-flex;align-items:center;gap:6px;cursor:pointer">
      <input type="checkbox" id="editWrap" checked> wrap
    </label>
  </div>
  <div class="edit-wrapper">
    <pre class="edit-gutter" id="editGutter">1</pre>
    <textarea class="edit-area" name="content" id="editArea" spellcheck="false" autocomplete="off" autocapitalize="off">{{.Content}}</textarea>
  </div>
</form>
<script>
(function(){
  var area = document.getElementById('editArea');
  var gutter = document.getElementById('editGutter');
  var wrap = document.getElementById('editWrap');
  var form = document.getElementById('editForm');
  var discard = document.getElementById('editDiscardBtn');
  var orig = area.value;
  var dirty = false;

  function renderGutter(){
    var lines = area.value.split('\n').length;
    var out = '';
    for(var i=1; i<=lines; i++){ out += i + '\n'; }
    gutter.textContent = out;
  }
  function syncScroll(){ gutter.scrollTop = area.scrollTop; }
  function applyWrap(){
    if(wrap.checked){ area.classList.remove('nowrap'); area.setAttribute('wrap','soft'); }
    else { area.classList.add('nowrap'); area.setAttribute('wrap','off'); }
  }

  area.addEventListener('input', function(){ dirty = (area.value !== orig); renderGutter(); });
  area.addEventListener('scroll', syncScroll);
  area.addEventListener('keydown', function(e){
    if(e.key === 'Tab'){
      e.preventDefault();
      var s = area.selectionStart, en = area.selectionEnd;
      var before = area.value.substring(0, s);
      var after = area.value.substring(en);
      if(e.shiftKey){
        // Outdent: if the cursor's line starts with 2 spaces or a tab, remove them.
        var lineStart = before.lastIndexOf('\n') + 1;
        var head = area.value.substring(lineStart, lineStart+2);
        if(head === '  '){
          area.value = area.value.substring(0, lineStart) + area.value.substring(lineStart+2);
          area.selectionStart = area.selectionEnd = Math.max(lineStart, s-2);
        } else if(head.charAt(0) === '\t'){
          area.value = area.value.substring(0, lineStart) + area.value.substring(lineStart+1);
          area.selectionStart = area.selectionEnd = Math.max(lineStart, s-1);
        }
      } else {
        area.value = before + '  ' + after;
        area.selectionStart = area.selectionEnd = s + 2;
      }
      dirty = (area.value !== orig);
      renderGutter();
    } else if((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')){
      e.preventDefault();
      form.submit();
    }
  });

  wrap.addEventListener('change', applyWrap);
  form.addEventListener('submit', function(){ dirty = false; });
  discard.addEventListener('click', function(e){
    if(!dirty) return;
    e.preventDefault();
    hqConfirm('Leave without saving? Your changes to this file will be lost.','Discard changes',true).then(function(ok){ if(ok){ dirty=false; location.href=discard.href; } });
  });
  window.addEventListener('beforeunload', function(e){
    if(dirty){ e.preventDefault(); e.returnValue = ''; }
  });

  renderGutter();
  applyWrap();
  area.focus();
})();
</script>
{{end}}

{{define "secupdates"}}
<div class="page-head">
  <div><h1>Security Updates</h1><p>Nginx, PHP and OpenSSL on this server, checked against security advisories published through {{.Report.Advisory}}. hostQ upgrades nothing by itself. <a href="/updates">What is updated where</a></p></div>
  <div class="actions">
    <form method="post"><button class="btn" name="action" value="recheck">{{icon "refresh"}} Re-check</button></form>
    {{if .Report.Supported}}
    <form method="post" data-confirm="Apply hardening only? Writes server_tokens off and a PHP-FPM hardening ini, keeps each only if the config test passes, then reloads Nginx and restarts PHP-FPM."><button class="btn" name="action" value="harden" {{if .Running}}disabled{{end}}>{{icon "shield"}} Harden only</button></form>
    <form method="post" data-confirm="Upgrade the installed Nginx, PHP and OpenSSL packages from apt now? Your config files are kept. Nginx reloads and PHP-FPM restarts, so open connections may reconnect."><button class="btn primary" name="action" value="apply" {{if .Running}}disabled{{end}}>{{icon "download"}} Apply security updates</button></form>
    {{end}}
  </div>
</div>

{{if .Running}}<div class="pk-alert info">{{icon "refresh"}}<div class="grow"><b>Updating…</b> started {{.Started.Format "15:04:05"}}. This page refreshes every 5 seconds until it finishes.</div></div>
<script>setTimeout(function(){ location.reload(); }, 5000);</script>{{end}}
{{if .JobErr}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>The last update failed:</b> {{.JobErr}}</div></div>{{end}}

{{if not .Report.Supported}}
<div class="pk-box"><div class="empty">
  <span class="eic">{{icon "shield"}}</span>
  <h3>Not available on this host</h3>
  <p>The security check reads installed packages with dpkg/apt, so it runs on Ubuntu or Debian servers. This machine has neither.</p>
</div></div>
{{else}}
{{if gt .Report.Bad 0}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Report.Bad}} critical issue{{if ne .Report.Bad 1}}s{{end}}.</b> Apply security updates to install the fixed Nginx / PHP packages.</div></div>
{{else if gt .Report.Warn 0}}<div class="pk-alert warn">{{icon "info"}}<div class="grow"><b>No critical issues.</b> {{.Report.Warn}} recommendation{{if ne .Report.Warn 1}}s{{end}} below.</div></div>
{{else}}<div class="pk-alert ok">{{icon "check"}}<div class="grow"><b>Up to date.</b> Every component has the fixes published through {{.Report.Advisory}}.</div></div>{{end}}

<div class="pk-box">
  <div class="pk-box-h">Installed software <span class="muted" style="font-size:12px;font-weight:400">checked {{.Report.Checked.Format "Jan 02 15:04"}}</span></div>
  <table>
    <thead><tr><th>Component</th><th>Running</th><th>Package</th><th>First fixed release</th><th>Status</th><th>Details</th></tr></thead>
    <tbody>{{range .Report.Items}}<tr>
      <td><b>{{.Name}}</b>{{if .Sites}}<div class="muted" style="font-size:11.5px">{{.Sites}} website{{if ne .Sites 1}}s{{end}}</div>{{end}}</td>
      <td class="mono">{{.Installed}}</td>
      <td class="mono muted">{{.Package}}{{if .Candidate}}<div style="color:var(--ok)">→ {{.Candidate}}</div>{{end}}</td>
      <td class="mono">{{.MinSafe}}</td>
      <td><span class="badge {{.Level}}">{{.Status}}</span></td>
      <td class="muted" style="font-size:12px;max-width:440px">{{.Note}}</td>
    </tr>{{end}}</tbody>
  </table>
</div>

<div class="pk-box">
  <div class="pk-box-h">Hardening</div>
  <table>
    <tbody>{{range .Report.Hardening}}<tr><td><b>{{.Name}}</b></td><td><span class="badge {{.Level}}">{{.Status}}</span></td><td class="muted" style="font-size:12px">{{.Note}}</td></tr>{{else}}<tr><td class="muted">Nothing to harden on this host.</td></tr>{{end}}</tbody>
  </table>
</div>

<div class="pk-box">
  <div class="pk-box-h">Risky Nginx directives</div>
  {{if .Report.Findings}}
  <table>
    <thead><tr><th>Where</th><th>Risk</th><th>Advisories</th><th>What to do</th></tr></thead>
    <tbody>{{range .Report.Findings}}<tr>
      <td class="mono" style="font-size:11.5px">{{.File}}:{{.Line}}<div class="muted">{{.Text}}</div></td>
      <td><span class="badge {{.Level}}">{{if eq .Level "bad"}}high{{else}}medium{{end}}</span> {{.Risk}}</td>
      <td class="mono" style="font-size:11.5px">{{.CVEs}}</td>
      <td class="muted" style="font-size:12px">{{.Advice}}</td>
    </tr>{{end}}</tbody>
  </table>
  {{else}}<div class="pk-box-b muted">None found. hostQ-generated vhosts don't enable HTTP/3, mp4, SSI, WebDAV, early data or underscore headers.</div>{{end}}
</div>
{{end}}

{{if .Log}}
<details class="wz-card"{{if .Running}} open{{end}}>
  <summary class="wz-head"><h2>Last update log</h2>{{if not .Finished.IsZero}}<span class="muted" style="font-size:12px">finished {{.Finished.Format "Jan 02 15:04"}}</span>{{end}}<span class="sp"></span><span class="chev">{{icon "chevronUp"}}</span></summary>
  <pre class="pk-log">{{.Log}}</pre>
</details>
{{end}}
<p class="muted" style="font-size:12px">From a shell: <span class="mono">hostq security</span> (check) · <span class="mono">sudo hostq security-update</span> (upgrade + harden) · <span class="mono">sudo hostq harden</span> (hardening only).</p>
{{end}}

{{define "backupstorage"}}
<div class="page-head">
  <div><h1>Backup Storage</h1><p>Off-site destinations for website backups. Every backup stays on this server and is also copied here, so losing the server doesn't lose its backups.</p></div>
</div>
{{if not .Rclone}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>rclone is not installed.</b> hostQ uses it to talk to S3, Cloudflare R2, Google Drive and OneDrive.</div><a class="btn primary" href="/services">Install in Services &amp; Packages</a></div>{{end}}
{{if .TooOld}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>{{.Version}} is too old for Cloudflare R2.</b> Backups to R2 can fail with "401 Unauthorized". The button installs the official version 1.76.1 from rclone.org and checks the download first.</div><form method="post" action="/backup-storage" data-busy="Updating rclone…" data-hint="This downloads about 30 MB."><button class="btn primary" name="action" value="rclone-update">Update rclone</button></form></div>{{end}}

<div class="pk-toolbar"><button type="button" class="btn primary" data-click="openModal" data-arg="m-dest">{{icon "plus"}} Add storage</button></div>

<div class="pk-box">
  <div class="pk-box-h">Destinations {{with .Version}}<span class="muted" style="font-weight:400;font-size:12px">{{.}}</span>{{end}}</div>
  {{if .Dests}}
  <table>
    <thead><tr><th>Name</th><th>Location</th><th>Used by</th><th>Last test</th><th class="right-col">Actions</th></tr></thead>
    <tbody>{{range .Dests}}<tr>
      <td><b>{{.Name}}</b><div class="muted" style="font-size:11.5px">{{.TypeLabel}}</div></td>
      <td class="mono" style="font-size:12px">{{.Where}}{{with .Endpoint}}<div class="muted">{{.}}</div>{{end}}</td>
      <td style="font-size:12.5px">{{with index $.Usage .ID}}{{range $i, $d := .}}{{if $i}}, {{end}}{{$d}}{{end}}{{else}}<span class="muted">no sites yet</span>{{end}}</td>
      <td>{{if .LastTest}}{{if .LastTestOK}}<span class="badge ok">OK</span>{{else}}<span class="badge bad" title="{{.LastTestMsg}}">Failed</span>{{end}} <span class="muted" style="font-size:11.5px">{{.LastTest}}</span>{{if not .LastTestOK}}<div class="muted" style="font-size:11.5px;max-width:320px">{{.LastTestMsg}}</div>{{end}}{{else}}<span class="muted">never</span>{{end}}</td>
      <td class="right-col"><div class="actions" style="justify-content:flex-end">
        <form method="post"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini" name="action" value="test">{{icon "refresh"}} Test</button></form>
        <form method="post" data-confirm="Remove {{.Name}}? Sites using it go back to local-only backups. Files already uploaded there are not deleted."><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="delete">{{icon "trash"}} Remove</button></form>
      </div></td>
    </tr>{{end}}</tbody>
  </table>
  {{else}}<div class="pk-box-b muted">No storage added yet. Without it, backups exist only on this server.</div>{{end}}
</div>

<div class="modal-bg" id="m-dest"><div class="modal wide"><h3>Add storage</h3><p class="muted">hostQ tests the connection before saving it.</p>
    <form method="post" autocomplete="off">
      <input type="hidden" name="action" value="add">
      <div class="mode-row dest-types">
        <label class="mode-card checked"><input type="radio" name="type" value="s3" checked><span class="mode-ic">{{icon "box"}}</span><span class="mode-title">Amazon S3</span><span class="mode-desc">AWS S3, or any S3-compatible service (Wasabi, Backblaze B2, MinIO)</span></label>
        <label class="mode-card"><input type="radio" name="type" value="r2"><span class="mode-ic">{{icon "layers"}}</span><span class="mode-title">Cloudflare R2</span><span class="mode-desc">S3-compatible object storage with no egress fees</span></label>
        <label class="mode-card"><input type="radio" name="type" value="gdrive"><span class="mode-ic">{{icon "hardDrive"}}</span><span class="mode-title">Google Drive</span><span class="mode-desc">Store backups in a folder of your Google Drive</span></label>
        <label class="mode-card"><input type="radio" name="type" value="onedrive"><span class="mode-ic">{{icon "archive"}}</span><span class="mode-title">OneDrive</span><span class="mode-desc">Personal or Microsoft 365 business OneDrive</span></label>
      </div>
      <div class="row">
        <div class="field"><label>Name</label><input class="input" name="name" placeholder="e.g. Offsite R2" maxlength="60"></div>
        <div class="field"><label>Folder</label><input class="input mono" name="folder" placeholder="hostq-backups"></div>
      </div>

      <div class="dest-fields" data-for="s3 r2">
        <div class="row">
          <div class="field"><label>Access key ID</label><input class="input mono" name="access_key" spellcheck="false"></div>
          <div class="field"><label>Secret access key</label><input class="input mono" type="password" name="secret_key" autocomplete="new-password" spellcheck="false"></div>
          <div class="field"><label>Bucket</label><input class="input mono" name="bucket" placeholder="my-backups" spellcheck="false"></div>
        </div>
      </div>
      <div class="dest-fields" data-for="s3">
        <div class="row">
          <div class="field"><label>Region</label><input class="input mono" name="region" placeholder="us-east-1"></div>
          <div class="field" style="flex:2"><label>Endpoint <span class="muted">(only for S3-compatible services)</span></label><input class="input mono" name="endpoint" placeholder="https://s3.eu-central-1.wasabisys.com"></div>
        </div>
        <p class="muted" style="margin:0 0 10px;font-size:12px">Use an IAM user limited to this bucket (s3:PutObject, GetObject, ListBucket, DeleteObject).</p>
      </div>
      <div class="dest-fields" data-for="r2" hidden>
        <div class="row"><div class="field"><label>Cloudflare account ID</label><input class="input mono" name="account_id" placeholder="32-character ID from the R2 overview page" spellcheck="false"></div></div>
        <p class="muted" style="margin:0 0 10px;font-size:12px">In Cloudflare: R2 → Manage API tokens → Create API token with <b>Object Read &amp; Write</b> on this bucket. Paste its Access Key ID and Secret Access Key above.</p>
      </div>
      <div class="dest-fields" data-for="gdrive onedrive" hidden>
        <ol class="muted" style="margin:0 0 10px 18px;padding:0;font-size:12.5px;line-height:1.7">
          <li>On your own computer, install rclone from rclone.org/downloads.</li>
          <li>Run <span class="mono" id="authCmd">rclone authorize "drive"</span> — a browser opens; sign in and allow access.</li>
          <li>Copy the token it prints (the <span class="mono">{…}</span> block) and paste it here.</li>
        </ol>
        <div class="field"><label>Token</label><textarea class="input mono" name="token" rows="4" spellcheck="false" placeholder='{"access_token":"…","token_type":"Bearer","refresh_token":"…","expiry":"…"}'></textarea></div>
      </div>
      <div class="modal-foot"><button type="button" class="btn" data-click="closeModal" data-arg="m-dest">Cancel</button><button class="btn primary" type="submit">Test and add</button></div>
    </form>
</div></div>
<script>
(function(){
  var form = document.querySelector('.dest-types');
  if(!form) return;
  function sync(){
    var t = document.querySelector('.dest-types input[name=type]:checked').value;
    document.querySelectorAll('.dest-types .mode-card').forEach(function(c){ c.classList.toggle('checked', c.querySelector('input').checked); });
    document.querySelectorAll('.dest-fields').forEach(function(f){ f.hidden = f.dataset.for.split(' ').indexOf(t) < 0; });
    var cmd = document.getElementById('authCmd');
    if(cmd) cmd.textContent = 'rclone authorize "' + (t === 'onedrive' ? 'onedrive' : 'drive') + '"';
  }
  form.addEventListener('change', sync);
  sync();
})();
</script>
{{end}}

{{define "redis"}}
<div class="page-head">
  <div><h1>Redis Cache</h1><p>Keeps database results in memory, so WordPress and other apps answer faster.</p></div>
  {{if .Stats.Active}}<span class="state on">Running</span>{{else}}<span class="state off">Stopped</span>{{end}}
</div>
{{if .Stats.Active}}
  <div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>All websites share it.</b> The code of every website can read and change what the others keep in Redis. Stop it if your websites belong to people who should not trust each other.</div></div>
  <div class="grid">
    <div class="stat"><div class="label">{{icon "cpu"}} Used memory</div><div class="val">{{.Stats.UsedMemory}}</div><div class="sub">Peak {{.Stats.PeakMemory}}</div></div>
    <div class="stat"><div class="label">{{icon "box"}} Keys</div><div class="val">{{.Stats.TotalKeys}}</div><div class="sub">db0</div></div>
    <div class="stat"><div class="label">{{icon "users"}} Clients</div><div class="val">{{.Stats.Clients}}</div><div class="sub">connected</div></div>
    <div class="stat"><div class="label">{{icon "activity"}} Ops / sec</div><div class="val">{{.Stats.OpsPerSec}}</div><div class="sub">instantaneous</div></div>
    <div class="stat"><div class="label">{{icon "check"}} Hit rate</div><div class="val">{{.Stats.HitRate}}</div><div class="sub">since boot</div></div>
    <div class="stat"><div class="label">{{icon "clock"}} Uptime</div><div class="val">{{.Stats.UptimeDays}}d</div><div class="sub">v{{.Stats.Version}}</div></div>
  </div>
  <div class="card">
    <h3>Actions</h3>
    <div class="actions">
      <form method="post" action="/redis" data-confirm="Flush ALL Redis keys? This empties every cached object.">
        <button class="btn danger" name="action" value="flush">{{icon "trash"}} Flush all keys</button>
      </form>
      <form method="post" action="/redis">
        <button class="btn" name="action" value="restart">{{icon "refresh"}} Restart Redis</button>
      </form>
      <form method="post" action="/redis">
        <button class="btn" name="action" value="stop">{{icon "stop"}} Stop</button>
      </form>
    </div>
    <p class="muted" style="margin-top:10px">To plug Redis into a WordPress site, install the <span class="mono">redis-cache</span> plugin (or <span class="mono">wp-redis</span>) and enable object cache from its settings. The Redis socket is at <span class="mono">127.0.0.1:6379</span>.</p>
  </div>
{{else}}
  <div class="card empty">
    <div class="empty-ic">{{icon "activity"}}</div>
    <div>
      <h3 style="margin:0 0 4px;color:var(--ink)">Redis is not running</h3>
      <p class="muted" style="margin:0 0 10px">{{if .Stats.Installed}}It is installed, but stopped.{{else}}It is not installed yet. The button installs it.{{end}} Start it whenever you need a fast in-memory cache.</p>
      <form method="post" action="/redis"><button class="btn primary" name="action" value="start">{{icon "play"}} {{if .Stats.Installed}}Start{{else}}Install and start{{end}} Redis</button></form>
    </div>
  </div>
{{end}}
{{end}}
`

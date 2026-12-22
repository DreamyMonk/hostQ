package main

import "html/template"

// icon returns a small inline SVG for the given Lucide icon name.
// We embed a curated subset to avoid an external CDN call and stay within CSP.
func icon(name string) template.HTML {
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
	"wordpress":  svg(`<circle cx="12" cy="12" r="10"/><path d="M4 9h6l3 8 3-8h3M7 9l4 11"/>`),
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
	"box":        svg(`<path d="M21 16V8l-9-5-9 5v8l9 5z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>`),
	"hardDrive":  svg(`<line x1="22" y1="12" x2="2" y2="12"/><path d="M5.45 5.11L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><line x1="6" y1="16" x2="6.01" y2="16"/>`),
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
	"logo":       svg(`<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M9 9h6v6H9z"/><path d="M12 15v3"/>`),
}

func svg(inner string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
}

const layoutTemplate = `
{{define "layout"}}<!doctype html>
<html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>hostQ — {{.Title}}</title>
<style>
:root{
  /* Plesk-style palette: slate sidebar, white work area, one blue accent. */
  --bg:#22303f;--panel:#1a2633;--panel-2:#2e3f52;--text:#d3dce6;--muted:#8a9db1;--line:#2f4052;
  --nav-active:#ffffff;--nav-bar:#28aade;
  --card:#ffffff;--card-line:#dde2e8;--card-line-2:#c4ccd5;--ink:#1f2933;--ink-muted:#66768a;
  --page:#f1f3f5;--surface:#fff;--surface-2:#f6f8fa;--surface-hover:#eef4f9;
  --brand:#28aade;--brand-2:#1a8bc4;--accent:#28aade;--link:#1677b0;
  --ok:#2e9b4f;--bad:#d8453b;--warn:#d9950f;
  /* Tool/stat icon accents */
  --c-purple:#7b61c9;--c-cyan:#1ba6c9;--c-green:#2e9b4f;--c-salmon:#e2584f;
  --c-amber:#df950f;--c-blue:#1a8bc4;--c-teal:#159e8f;--c-indigo:#4f5fc9;
  --radius:4px;--shadow:none;
  --shadow-lg:0 6px 20px rgba(20,35,55,.10);
}
[data-theme="dark"]{
  color-scheme:dark;
  --card:#0f1729;--card-line:#1c2640;--card-line-2:#243153;--ink:#e6eaf2;--ink-muted:#8e9bb5;
  --page:#070b15;--surface:#0f1729;--surface-2:#121b31;--surface-hover:#172033;--link:#5fbde8;
  --shadow:0 1px 2px rgba(0,0,0,.35),0 0 0 1px rgba(255,255,255,.02);
  --shadow-lg:0 12px 40px rgba(0,0,0,.45);
}
*{box-sizing:border-box}
/* Open Sans first when the viewer has it, then the system UI stack. The panel
   never makes an external font request (the CSP is default-src 'self', and a
   server panel must render fine on an air-gapped box). */
html,body{margin:0;padding:0;background:var(--page);color:var(--ink);font-family:"Open Sans","Segoe UI",system-ui,-apple-system,Roboto,"Helvetica Neue",sans-serif;font-size:13px;line-height:1.55;-webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale}
a{color:inherit;text-decoration:none}
button{font-family:inherit;font-size:inherit}
svg{flex:none;vertical-align:middle}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12px}
.muted{color:var(--ink-muted)}
.ok{color:var(--ok)}.bad{color:var(--bad)}.warn{color:var(--warn)}

/* shell */
.shell{display:grid;grid-template-columns:232px 1fr;min-height:100vh}
aside.side{background:var(--bg);color:var(--text);padding:0 0 14px;position:sticky;top:0;height:100vh;overflow-y:auto;display:flex;flex-direction:column}
.brand{display:flex;align-items:center;gap:11px;padding:16px 18px;font-weight:700;font-size:19px;color:#fff;letter-spacing:-.02em}
.brand .mark{width:32px;height:32px;border-radius:9px;background:linear-gradient(135deg,#22c98d,#17c2d7);display:grid;place-items:center;color:#fff;box-shadow:0 4px 14px rgba(34,201,141,.35)}
.brand .mark svg{color:#fff;width:17px;height:17px}
.brand small{display:block;font-size:9.5px;font-weight:600;color:var(--muted);letter-spacing:.12em;text-transform:uppercase;margin-top:-1px}
.navgroup{margin:16px 0 5px;padding:0 18px;font-size:9.5px;font-weight:700;letter-spacing:.13em;text-transform:uppercase;color:#6b7799}
/* Full-bleed rows with a left accent bar on the active item — Webuzo's nav. */
.nav a{display:flex;align-items:center;gap:12px;padding:9px 18px;color:#c3cbe0;font-weight:400;font-size:13.5px;border-left:3px solid transparent;transition:background .12s,color .12s,border-color .12s}
.nav a:hover{background:rgba(255,255,255,.05);color:#fff}
.nav a.active{background:rgba(34,201,141,.10);color:var(--nav-active);border-left-color:var(--nav-active);font-weight:500}
.nav a svg{opacity:.9;width:17px;height:17px}
.nav a.active svg{opacity:1}
.side-foot{margin-top:auto;padding:12px 18px 0;border-top:1px solid rgba(255,255,255,.06);font-size:11px;color:#7d8aa3}
.side-foot .row{display:flex;align-items:center;justify-content:space-between;gap:8px}

/* topbar */
main.main{min-width:0}
.topbar{position:sticky;top:0;z-index:10;background:var(--card);border-bottom:1px solid var(--card-line);height:56px;display:flex;align-items:center;justify-content:space-between;padding:0 20px;gap:12px}
/* server facts inline in the bar, Webuzo-style */
.topfacts{display:flex;align-items:center;gap:16px;font-size:12px;color:var(--ink-muted);flex-wrap:wrap;min-width:0}
.topfacts b{color:var(--ink);font-weight:600}
.userpill{display:inline-flex;align-items:center;gap:7px;padding:6px 13px;border-radius:999px;background:var(--brand-2);color:#fff;font-weight:500;font-size:12.5px;border:none;cursor:pointer}
.userpill svg{width:13px;height:13px}
@media (max-width:1100px){.topfacts{display:none}}
[data-theme="dark"] .topbar{background:rgba(15,23,41,.85)}
.topbar h1{margin:0;font-size:13.5px;font-weight:600;display:flex;align-items:center;gap:8px;letter-spacing:-.01em;color:var(--ink)}
.topbar h1 svg{opacity:.5;width:14px;height:14px}
.topbar .right{display:flex;align-items:center;gap:8px;color:var(--ink-muted);font-size:12.5px}
.topbar .right .chip{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:var(--surface-hover);color:var(--ink-muted);font-weight:600;font-size:12px}
.topbar .right .chip svg{width:12px;height:12px}
.iconbtn{width:28px;height:28px;border-radius:7px;border:1px solid var(--card-line);background:var(--surface);color:var(--ink-muted);display:grid;place-items:center;cursor:pointer;transition:background .12s,color .12s,border-color .12s}
.iconbtn:hover{background:var(--surface-hover);color:var(--ink);border-color:var(--card-line-2)}
.iconbtn svg{width:14px;height:14px}
.kbd{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:10.5px;padding:1px 5px;border-radius:4px;border:1px solid var(--card-line);background:var(--surface-2);color:var(--ink-muted)}
.searchbtn{display:flex;align-items:center;gap:6px;padding:5px 9px;border-radius:7px;border:1px solid var(--card-line);background:var(--surface);color:var(--ink-muted);font-size:12px;cursor:pointer;transition:background .12s,border-color .12s}
.searchbtn:hover{background:var(--surface-hover);border-color:var(--card-line-2)}
.searchbtn .kbd{margin-left:4px}
.content{padding:18px 20px}

/* cards */
.card{background:var(--card);border:1px solid var(--card-line);border-radius:10px;padding:14px 16px;margin-bottom:10px;box-shadow:var(--shadow);color:var(--ink)}
.card h2{margin:0 0 2px;font-size:13.5px;font-weight:600;letter-spacing:-.01em;color:var(--ink)}
.card h3{margin:0 0 8px;font-size:10.5px;font-weight:700;color:var(--ink-muted);text-transform:uppercase;letter-spacing:.08em}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:10px}
.grid-2{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(340px,100%),1fr));gap:10px}

/* stat cards */
.stat{display:flex;flex-direction:column;gap:4px;background:var(--card);border:1px solid var(--card-line);border-radius:10px;padding:12px 14px;box-shadow:var(--shadow);transition:border-color .12s;color:var(--ink)}
.stat:hover{border-color:var(--card-line-2)}
.stat .label{display:flex;align-items:center;gap:6px;color:var(--ink-muted);font-size:10.5px;font-weight:600;text-transform:uppercase;letter-spacing:.08em}
.stat .label svg{opacity:.6;width:12px;height:12px}
.stat .val{font-size:19px;font-weight:700;color:var(--ink);letter-spacing:-.02em;line-height:1.1}
.stat .sub{font-size:11.5px;color:var(--ink-muted)}
.bar{height:5px;border-radius:99px;background:#eef2f7;overflow:hidden;margin-top:4px}
.bar > div{height:100%;background:linear-gradient(90deg,#3b82f6,#06b6d4);transition:width .5s ease}

/* buttons — compact, single height, refined */
.btn{display:inline-flex;align-items:center;gap:6px;border:1px solid var(--card-line);background:var(--surface);color:var(--ink);border-radius:7px;padding:5px 10px;font-weight:500;font-size:12.5px;cursor:pointer;transition:background .12s,border-color .12s,color .12s;line-height:1.4;white-space:nowrap}
.btn:hover{background:var(--surface-hover);border-color:var(--card-line-2)}
.btn:active{background:var(--surface-2)}
.btn svg{width:13px;height:13px;opacity:.75}
.btn.primary{background:var(--ink);border-color:var(--ink);color:#fff}
.btn.primary:hover{background:#000;border-color:#000}
.btn.primary svg{opacity:1}
.btn.brand{background:var(--brand-2);border-color:var(--brand-2);color:#fff}
.btn.brand:hover{background:#1d4ed8;border-color:#1d4ed8}
.btn.brand svg{opacity:1}
.btn.ghost{background:transparent;border-color:transparent;color:var(--ink-muted)}
.btn.ghost:hover{background:var(--surface-hover);color:var(--ink)}
.btn.danger{color:#b91c1c;border-color:#f5d0d0;background:transparent}
.btn.danger:hover{background:#fef2f2;border-color:#e5b1b1}
.btn.danger svg{opacity:.85}
.btn.mini{padding:3px 8px;font-size:11.5px;border-radius:6px}
.btn.icon{padding:5px;border-radius:7px;width:26px;height:26px;justify-content:center}
.btn.icon svg{width:13px;height:13px}
[data-theme="dark"] .btn.primary{background:#fff;border-color:#fff;color:#0b1220}
[data-theme="dark"] .btn.primary:hover{background:#e6eaf2;border-color:#e6eaf2}
[data-theme="dark"] .btn.danger{color:#fca5a5;border-color:#502020;background:transparent}
[data-theme="dark"] .btn.danger:hover{background:#3a1010;border-color:#7f2424}
/* tooltip for icon-only buttons */
.btn[title]:hover::after,.iconbtn[title]:hover::after{content:attr(title);position:absolute;bottom:-28px;left:50%;transform:translateX(-50%);background:var(--ink);color:#fff;padding:3px 8px;border-radius:5px;font-size:11px;font-weight:500;white-space:nowrap;pointer-events:none;z-index:50;box-shadow:var(--shadow-lg)}
.btn[title],.iconbtn[title]{position:relative}
.actions{display:flex;gap:5px;flex-wrap:wrap;align-items:center}

/* inputs — clean, compact */
.input,select.input,textarea.input{width:100%;border:1px solid var(--card-line);background:var(--surface);border-radius:7px;padding:6px 10px;font-size:12.5px;color:var(--ink);outline:none;transition:border-color .12s,box-shadow .12s;line-height:1.5}
.input:hover{border-color:var(--card-line-2)}
.input:focus{border-color:#93c5fd;box-shadow:0 0 0 3px rgba(59,130,246,.10)}
.input::placeholder{color:var(--ink-muted);opacity:.55}
.field{display:flex;flex-direction:column;gap:4px;margin-bottom:8px}
.field label{font-size:11px;font-weight:600;color:var(--ink-muted);letter-spacing:.005em}
.row{display:flex;gap:8px;flex-wrap:wrap}
.row > *{flex:1;min-width:160px}

/* table — denser, lighter */
table{width:100%;border-collapse:separate;border-spacing:0;background:var(--card);border:1px solid var(--card-line);border-radius:10px;overflow:hidden;color:var(--ink)}
th,td{padding:8px 12px;text-align:left;font-size:12.5px;border-bottom:1px solid var(--card-line);vertical-align:middle}
th{font-size:10.5px;font-weight:600;color:var(--ink-muted);text-transform:uppercase;letter-spacing:.07em;background:var(--surface-2)}
tbody tr:last-child td{border-bottom:none}
tbody tr:hover{background:var(--surface-2)}

/* badges — flatter, smaller */
.badge{display:inline-flex;align-items:center;gap:4px;border:1px solid var(--card-line);border-radius:5px;padding:1px 7px;font-size:10.5px;font-weight:600;background:var(--surface-2);color:var(--ink-muted);letter-spacing:.005em}
.badge svg{width:10px;height:10px}
.badge.ok{color:#166534;border-color:#bbf7d0;background:#f0fdf4}
.badge.bad{color:#991b1b;border-color:#fde2e2;background:#fef2f2}
.badge.warn{color:#92400e;border-color:#fde68a;background:#fffbeb}
.badge.info{color:#1e40af;border-color:#cfdcfb;background:#eff5ff}

/* page heading — tighter */
.page-head{display:flex;justify-content:space-between;align-items:flex-end;margin:0 0 14px;gap:10px;flex-wrap:wrap}
.page-head h1{margin:0;font-size:17px;font-weight:600;letter-spacing:-.015em;color:var(--ink);display:flex;align-items:center;gap:8px}
.page-head h1 svg{width:16px;height:16px;opacity:.55}
.page-head p{margin:3px 0 0;color:var(--ink-muted);font-size:12px;max-width:60ch}

/* file manager */
.crumbs{display:flex;align-items:center;gap:4px;flex-wrap:wrap;background:#fff;border:1px solid var(--card-line);border-radius:8px;padding:8px 12px;margin-bottom:12px;font-size:13px}
.crumbs a{padding:3px 6px;border-radius:5px;color:#0f172a;font-weight:600}
.crumbs a:hover{background:#f1f5f9;color:#1d4ed8}
.crumbs .sep{color:#94a3b8;margin:0 2px}
.fm-toolbar{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:10px}
.fm-toolbar form{display:inline-flex}
.fm-toolbar .grow{flex:1}
.fm-bulkbar{display:none;align-items:center;gap:10px;padding:9px 12px;margin-bottom:10px;border-radius:10px;background:linear-gradient(180deg,#0b1220,#172033);color:#e6eaf2;font-size:13px;font-weight:600;box-shadow:var(--shadow-lg)}
.fm-bulkbar.show{display:flex}
.fm-bulkbar .grow{flex:1}
.fm-bulkbar .btn{background:rgba(255,255,255,.08);border-color:rgba(255,255,255,.10);color:#e6eaf2}
.fm-bulkbar .btn:hover{background:rgba(255,255,255,.14);border-color:rgba(255,255,255,.18)}
.fm-bulkbar .btn.danger{background:#7f1d1d;border-color:#991b1b;color:#fff}
.fm-bulkbar .btn.danger:hover{background:#991b1b}
.fm-check,.fm-checkall{width:16px;height:16px;cursor:pointer;accent-color:var(--brand-2)}

/* mode picker (Add site, Add domain) */
.mode-row{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:12px;margin-bottom:16px}
.mode-card{position:relative;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:10px;padding:24px 18px;background:var(--card);border:2px solid var(--card-line);border-radius:12px;color:var(--ink);font-weight:700;font-size:14px;text-align:center;cursor:pointer;transition:border-color .12s,background .12s,transform .05s}
.mode-card:hover{border-color:#9bb3d6}
.mode-card input[type="radio"]{position:absolute;opacity:0;pointer-events:none}
.mode-card input[type="radio"]:checked + .mode-body{color:var(--brand-2)}
.mode-card.checked{border-color:var(--brand-2);background:linear-gradient(180deg,rgba(37,99,235,.06),transparent)}
[data-theme="dark"] .mode-card.checked{background:linear-gradient(180deg,rgba(59,130,246,.18),transparent)}
.mode-card .mode-ic{width:48px;height:48px;border-radius:10px;background:var(--surface-2);color:var(--ink-muted);display:grid;place-items:center}
.mode-card.checked .mode-ic{background:linear-gradient(135deg,#3b82f6,#06b6d4);color:#fff}
.mode-card .mode-title{font-size:15px;font-weight:800;letter-spacing:-.01em}
.mode-card .mode-desc{color:var(--ink-muted);font-size:12px;font-weight:500;line-height:1.45}

/* alias list */
.alias-row{display:flex;align-items:center;justify-content:space-between;padding:10px 0;border-bottom:1px solid var(--card-line);font-size:13px}
.alias-row:last-child{border-bottom:none}
.alias-row .mono{color:var(--ink)}

/* site overview: hero card + tile row + glance panel */
.hero-card{display:flex;gap:14px;padding:14px;align-items:stretch}
.hero-thumb{flex:none;width:160px;height:110px;border-radius:10px;display:grid;place-items:center;color:#fff;font-size:46px;font-weight:700;letter-spacing:-.02em;box-shadow:inset 0 0 0 1px rgba(255,255,255,.08)}
.hero-info{flex:1;min-width:0;display:flex;flex-direction:column;justify-content:space-between;gap:8px}
.hero-domain{display:flex;align-items:center;gap:8px;font-size:17px;font-weight:600;letter-spacing:-.015em;color:var(--ink)}
.hero-domain svg{width:14px;height:14px}
.hero-domain .lock-ok{color:#16a34a}
.hero-domain .lock-bad{color:#dc2626}
.hero-meta{display:flex;gap:6px;flex-wrap:wrap}
.hero-path{font-size:12px;color:var(--ink-muted)}
.hero-actions{display:flex;gap:8px;flex-wrap:wrap}
@media (max-width:760px){.hero-card{flex-direction:column}.hero-thumb{width:100%}}

.tiles-row{display:grid;grid-template-columns:repeat(auto-fit,minmax(120px,1fr));gap:8px;margin-bottom:12px}
.tile{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:6px;padding:14px 10px;background:var(--card);border:1px solid var(--card-line);border-radius:10px;color:var(--ink);font-weight:500;font-size:12px;text-decoration:none;transition:border-color .12s ease,background .12s ease}
.tile:hover{border-color:var(--card-line-2);background:var(--surface-2)}
.tile-ic{width:32px;height:32px;border-radius:8px;background:var(--surface-2);color:var(--ink);display:grid;place-items:center}
.tile-ic svg{width:16px;height:16px}
[data-theme="dark"] .tile-ic{background:linear-gradient(135deg,#1b2540,#0e1730);color:#7da9ff}

.app-row{display:flex;align-items:center;gap:14px;padding:10px 4px}
.app-icon{width:40px;height:40px;border-radius:10px;display:grid;place-items:center;color:#fff;font-weight:900;font-size:18px;flex:none}
.app-meta{flex:1;min-width:0}

.glance-card table.flat td{padding:9px 4px;font-size:13px}
.glance-card table.flat td:first-child{color:var(--ink-muted)}

/* analytics tab */
.an-headline{display:flex;gap:30px;flex-wrap:wrap;padding:14px 0 6px}
.an-headline .item{display:flex;flex-direction:column;gap:4px}
.an-headline .label{color:var(--ink-muted);font-size:11px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}
.an-headline .val{font-size:28px;font-weight:800;letter-spacing:-.02em;color:var(--ink);line-height:1}
.an-chart{width:100%;height:260px;display:block}
.an-chart .grid line{stroke:var(--card-line);stroke-dasharray:2 4}
.an-chart .axis text{font-size:10px;fill:var(--ink-muted);font-family:ui-monospace,SFMono-Regular,Consolas,monospace}
.an-chart .bar{fill:url(#anBarFill)}
.an-chart .line{fill:none;stroke:#3b82f6;stroke-width:2}
.an-chart .dot{fill:#3b82f6}

/* in-browser code editor */
.edit-toolbar{display:flex;align-items:center;gap:8px;padding:8px 12px;background:var(--card);border:1px solid var(--card-line);border-radius:10px 10px 0 0;border-bottom:none}
.edit-toolbar .grow{flex:1}
.edit-toolbar .meta{color:var(--ink-muted);font-size:12px}
.edit-toolbar .meta strong{color:var(--ink);font-weight:700}
.edit-wrapper{display:flex}
.edit-gutter{flex:none;width:54px;padding:14px 8px 14px 0;background:var(--surface-2);color:var(--ink-muted);border:1px solid var(--card-line);border-right:none;border-radius:0 0 0 10px;font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:13px;line-height:1.5;text-align:right;user-select:none;overflow:hidden;white-space:pre;font-variant-numeric:tabular-nums}
.edit-area{
  flex:1;min-width:0;min-height:65vh;resize:vertical;
  border:1px solid var(--card-line);border-radius:0 0 10px 0;
  padding:14px 16px;
  font-family:ui-monospace,SFMono-Regular,Consolas,monospace;
  font-size:13px;line-height:1.5;
  background:var(--card);color:var(--ink);
  outline:none;tab-size:2;
  white-space:pre-wrap;
}
.edit-area:focus{border-color:#93c5fd;box-shadow:0 0 0 3px rgba(59,130,246,.12)}
.edit-area.nowrap{white-space:pre}

/* destination input + Browse button row */
.pick-row{display:flex;gap:6px}
.pick-row .input{flex:1;min-width:0}

/* directory picker */
.dp-crumbs{display:flex;flex-wrap:wrap;gap:2px;align-items:center;padding:6px 10px;background:var(--surface-2);border:1px solid var(--card-line);border-radius:8px;margin-bottom:8px;font-size:12.5px;min-height:32px}
.dp-crumbs a{padding:2px 7px;border-radius:5px;color:var(--ink);font-weight:600;cursor:pointer}
.dp-crumbs a:hover{background:var(--surface-hover);color:var(--brand-2)}
.dp-crumbs .sep{color:var(--ink-muted);margin:0 1px}
.dp-list{max-height:300px;overflow:auto;border:1px solid var(--card-line);border-radius:8px;background:var(--card)}
.dp-row{display:flex;align-items:center;gap:10px;padding:8px 12px;cursor:pointer;border-bottom:1px solid var(--card-line);font-size:13px;color:var(--ink)}
.dp-row:last-child{border-bottom:none}
.dp-row:hover{background:var(--surface-hover)}
.dp-row.up{font-weight:600;color:var(--ink-muted)}
.dp-row .ic{width:24px;height:24px;border-radius:5px;background:#fef3c7;color:#b45309;display:grid;place-items:center;flex:none}
[data-theme="dark"] .dp-row .ic{background:rgba(180,83,9,.22);color:#fbbf24}

/* upload progress */
.upbar{height:10px;border-radius:99px;background:var(--surface-2);overflow:hidden;border:1px solid var(--card-line)}
.upbar-fill{height:100%;width:0%;background:linear-gradient(90deg,#3b82f6,#06b6d4);transition:width .15s ease}
.up-stats{display:flex;justify-content:space-between;font-size:12px;color:var(--ink-muted);margin-top:8px;font-variant-numeric:tabular-nums}
.up-stats strong{color:var(--ink);font-weight:700}
.file-name{display:flex;align-items:center;gap:8px;font-weight:600}
.file-name .ic{width:28px;height:28px;border-radius:6px;background:#eff6ff;color:#2563eb;display:grid;place-items:center}
.file-name.dir .ic{background:#fef3c7;color:#b45309}
.fm-table tbody tr{cursor:default}
.fm-table .right-col{text-align:right;white-space:nowrap}

/* context menu */
.ctxmenu{position:fixed;z-index:1000;min-width:210px;background:var(--card);color:var(--ink);border:1px solid var(--card-line);border-radius:10px;box-shadow:var(--shadow-lg);padding:6px;display:none}
.ctxmenu.show{display:block}
.ctxmenu button{width:100%;border:none;background:none;text-align:left;padding:8px 10px;border-radius:6px;display:flex;align-items:center;gap:10px;cursor:pointer;color:var(--ink);font-weight:600;font-size:13px}
.ctxmenu button:hover{background:var(--surface-hover)}
.ctxmenu .sep{height:1px;background:var(--card-line);margin:4px 2px}
.ctxmenu .danger{color:#b91c1c}

/* modal — polished step container */
.modal-bg{position:fixed;inset:0;background:rgba(7,11,21,.45);backdrop-filter:blur(6px);z-index:900;display:none;align-items:center;justify-content:center;padding:20px;animation:fadeIn .15s ease}
.modal-bg.show{display:flex}
@keyframes fadeIn{from{opacity:0}to{opacity:1}}
.modal{background:var(--card);color:var(--ink);border:1px solid var(--card-line);border-radius:12px;padding:18px 20px;width:100%;max-width:460px;box-shadow:0 20px 60px rgba(0,0,0,.18),0 4px 12px rgba(0,0,0,.06);animation:slideIn .18s ease}
@keyframes slideIn{from{opacity:0;transform:translateY(6px)}to{opacity:1;transform:translateY(0)}}
.modal h3{margin:0 0 2px;font-size:14px;font-weight:600;color:var(--ink);letter-spacing:-.01em}
.modal p.muted{margin:0 0 12px;font-size:12px}
.modal .modal-foot{display:flex;gap:6px;justify-content:flex-end;margin-top:8px}
/* steps inside modal — for step-by-step flows */
.steps{display:flex;align-items:center;gap:6px;margin:0 0 14px}
.step-dot{width:18px;height:18px;border-radius:99px;background:var(--surface-2);color:var(--ink-muted);font-size:10px;font-weight:600;display:grid;place-items:center;border:1px solid var(--card-line)}
.step-dot.on{background:var(--ink);color:#fff;border-color:var(--ink)}
.step-line{flex:1;height:1px;background:var(--card-line)}

/* command palette */
.modal.palette{max-width:560px;padding:0;overflow:hidden}
.palette-input{border:none;border-radius:0;border-bottom:1px solid var(--card-line);padding:14px 18px;font-size:15px;background:transparent}
.palette-input:focus{box-shadow:none;border-color:var(--card-line-2)}
.palette-list{max-height:50vh;overflow-y:auto;padding:6px}
.palette-cat{padding:8px 10px 4px;font-size:10.5px;font-weight:700;color:var(--ink-muted);text-transform:uppercase;letter-spacing:.10em}
.palette-row{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:9px 12px;border-radius:7px;color:var(--ink);font-weight:600;font-size:13.5px;cursor:pointer;text-decoration:none}
.palette-row:hover,.palette-row.on{background:var(--surface-hover)}
.palette-row.on{outline:1px solid var(--brand);outline-offset:-1px}
.palette-label{flex:1;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.palette-hint{font-size:11px;color:var(--ink-muted);font-weight:600}
.palette-empty{padding:18px;text-align:center;color:var(--ink-muted);font-size:13px}
.palette-foot{display:flex;gap:14px;justify-content:flex-end;padding:8px 14px;border-top:1px solid var(--card-line);background:var(--surface-2);font-size:11px;color:var(--ink-muted)}

/* login: the sidebar's slate on the left, the form on the page colour */
.lg-page{min-height:100vh;display:grid;grid-template-columns:minmax(300px,42%) 1fr}
.lg-side{background:var(--bg);color:var(--text);display:flex;flex-direction:column;justify-content:space-between;gap:32px}
.lg-side .brand{margin:0}
.lg-rack{width:min(320px,70%);margin:0 auto;display:block}
.lg-rack .unit{fill:none;stroke:#3a4e63;stroke-width:1.5;stroke-linecap:round}
.lg-rack .unit rect{fill:var(--panel)}
.lg-rack .unit.on rect{fill:var(--panel-2)}
.lg-rack .unit .bar{stroke:var(--nav-bar);stroke-width:3}
.lg-rack .led{stroke:none;fill:#35b56a;animation:lgLed 3.2s steps(1) infinite}
.lg-rack .led.b{fill:var(--nav-bar);animation-duration:1.9s;animation-delay:.4s}
.lg-rack .led.c{animation-duration:4.7s;animation-delay:1.1s}
@keyframes lgLed{0%,62%,74%{opacity:1}56%,68%{opacity:.25}}
.lg-host{margin:0;padding:18px 20px;border-top:1px solid var(--line);font-size:12px;color:var(--muted)}
.lg-host b{display:block;margin-top:2px;font-size:13px;font-weight:400;color:#fff;overflow-wrap:anywhere}
.lg-main{display:grid;place-items:center;padding:32px 24px}
.lg-form{width:100%;max-width:340px}
.lg-form h1{margin:0 0 20px;font-size:24px;font-weight:400;letter-spacing:-.01em}
.lg-form .field{margin-bottom:14px}
.lg-form .field label{font-size:13px;color:var(--ink)}
.lg-form .input{height:40px;font-size:14px}
.lg-form .btn.primary{width:100%;height:40px;justify-content:center;font-size:14px;margin-top:4px}
.lg-pass{position:relative}
.lg-pass .input{width:100%;padding-right:62px}
.lg-pass button{position:absolute;right:4px;top:4px;height:32px;padding:0 10px;border:0;border-radius:3px;background:none;color:var(--link);font-size:12.5px;font-weight:600;cursor:pointer}
.lg-pass button:hover{background:var(--surface-hover)}
.lg-caps{font-size:12px;color:var(--warn)}
.lg-form details{margin-top:18px;font-size:13px;color:var(--ink-muted)}
.lg-form summary{cursor:pointer;color:var(--link)}
.lg-form details p{margin:8px 0}
.lg-form code{display:block;padding:9px 12px;border:1px solid var(--card-line);border-radius:3px;background:var(--card);color:var(--ink);user-select:all}
@media (max-width:800px){.lg-page{grid-template-columns:1fr;grid-template-rows:auto 1fr}.lg-side{gap:0}.lg-rack{display:none}.lg-host{padding:12px 20px}.lg-main{place-items:start center;padding-top:36px}}

/* loading buttons and running jobs */
.btn.busy,.btn.busy[disabled]{opacity:1;cursor:progress}
.btn.busy::before,.jobcard .ring{content:"";flex:none;width:13px;height:13px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:spin .8s linear infinite}
@keyframes spin{to{transform:rotate(360deg)}}
.jobdock{position:fixed;right:18px;bottom:18px;z-index:9998;display:flex;flex-direction:column;gap:8px;width:360px;max-width:calc(100vw - 36px)}
.jobcard{display:flex;align-items:flex-start;gap:12px;padding:12px 14px;background:var(--card);color:var(--ink);border:1px solid var(--card-line-2);border-left:4px solid var(--brand-2);border-radius:4px;box-shadow:var(--shadow-lg);font-size:13px}
.jobcard .grow{flex:1;min-width:0;overflow-wrap:anywhere}
.jobcard .hint{color:var(--ink-muted);font-size:12px;margin-top:2px}
.jobcard .ring{margin-top:3px;color:var(--brand-2)}
.jobcard .time{font-variant-numeric:tabular-nums;color:var(--ink-muted);font-size:12px}
.jobcard.ok{border-left-color:var(--ok)}.jobcard.bad{border-left-color:var(--bad)}
.jobcard.ok .ring,.jobcard.bad .ring{animation:none;width:9px;height:9px;border:0;margin-top:5px;background:var(--ok)}
.jobcard.bad .ring{background:var(--bad)}
.jobcard .x{border:0;background:none;color:var(--ink-muted);font-size:16px;line-height:1;cursor:pointer;padding:2px}
.pk-alert.ssl-result{align-items:flex-start}
.ssl-result .when{opacity:.7;font-size:12px;margin-left:6px}
.ssl-result ol{margin:8px 0 0;padding-left:20px}
.ssl-result details{margin-top:8px}.ssl-result summary{cursor:pointer}
.ssl-result .pk-log{margin-top:8px;border-radius:4px;max-height:260px}
/* Updates page and the screen shown while an update runs */
.up-now{display:flex;align-items:center;gap:18px 28px;flex-wrap:wrap;padding:18px 20px}
.up-now .grow{flex:1 1 240px}
.up-now p{margin:3px 0 0;color:var(--ink-muted);font-size:13px}
.up-ver span{display:block;font-size:12px;color:var(--ink-muted)}
.up-ver b{font-size:22px;font-weight:400;letter-spacing:-.01em}
.up-ver.new b{color:var(--link)}
.up-rel+.up-rel{border-top:1px solid var(--card-line)}
.up-rel summary{display:flex;align-items:center;gap:12px;padding:12px 16px;cursor:pointer;font-size:13.5px}
.up-rel summary:hover{background:var(--surface-hover)}
.up-notes{padding:0 16px 16px;max-width:76ch;font-size:13px;line-height:1.55}
.up-notes h4{margin:14px 0 4px;font-size:13px}
.up-notes p{margin:4px 0}
.up-notes .li{position:relative;padding-left:16px;margin:3px 0}
.up-notes .li::before{content:"";position:absolute;left:3px;top:.65em;width:5px;height:5px;border-radius:50%;background:var(--card-line-2)}
.up-notes code{display:block;padding:7px 12px;background:var(--surface-2);border:1px solid var(--card-line);border-radius:3px;overflow-x:auto}
.srv{align-items:start}
.srv .kv td{overflow-wrap:anywhere}
.nav .cnt.up{background:var(--brand-2)}
.up-lock{min-height:100vh;display:grid;place-items:center;padding:24px 16px;background:var(--bg)}
.up-card{width:100%;max-width:440px;padding:24px 26px;background:var(--panel);border:1px solid var(--line);border-left:4px solid var(--nav-bar);border-radius:4px;color:var(--text)}
.up-card .brand{margin:0 0 20px;padding:0;border:0;background:none}
.up-card h1{margin:0 0 6px;font-size:22px;font-weight:400;color:#fff}
.up-card p{margin:0;font-size:13.5px;color:var(--muted)}
.up-card ol{list-style:none;margin:22px 0;padding:0;display:grid;gap:12px;font-size:14px}
.up-card li{display:flex;align-items:center;gap:12px;color:var(--muted)}
.up-card .dot{flex:none;width:14px;height:14px;border:2px solid #4a6078;border-radius:50%}
.up-card li.done{color:var(--text)}
.up-card li.done .dot{background:#35b56a;border-color:#35b56a}
.up-card li.now{color:#fff;font-weight:600}
.up-card li.now .dot{border-color:var(--nav-bar);border-right-color:transparent;animation:spin .8s linear infinite}
.up-foot{display:flex;justify-content:space-between;gap:16px;padding-top:14px;border-top:1px solid var(--line);font-size:12.5px;color:var(--muted)}
.up-card details{margin-top:12px;font-size:12.5px}
.up-card summary{cursor:pointer;color:var(--nav-bar)}
.up-card .pk-log{margin-top:8px;max-height:220px;border-radius:3px}
@media (prefers-reduced-motion:reduce){.lg-rack .led{animation:none}.up-card li.now .dot,.btn.busy::before,.jobcard .ring{animation-duration:2.4s}}

/* alerts — softer, less shouty */
.alert{padding:8px 12px;border-radius:8px;border:1px solid;display:flex;align-items:center;gap:8px;font-weight:500;font-size:12.5px;margin-bottom:10px}
.alert.ok{color:#166534;border-color:#d3edd6;background:#f4faf5}
.alert.bad{color:#991b1b;border-color:#f1c8c8;background:#fbf3f3}
.alert.info{color:#1e40af;border-color:#cfdcf4;background:#f3f6fc}

pre.mono{background:#0b1220;color:#e2e8f0;padding:14px;border-radius:8px;overflow:auto;font-size:12px;white-space:pre-wrap}
hr.sep{border:none;border-top:1px solid var(--card-line);margin:14px 0}

/* site-head — sticky-ish header for /site */
.site-head{display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;margin:0 0 14px}
.site-head-main{display:flex;align-items:center;gap:10px;min-width:0}
.site-head-main h1{margin:0;font-size:18px;font-weight:600;letter-spacing:-.015em}
.site-head-main p{margin:2px 0 0;font-size:11.5px}
.site-back{width:28px;height:28px;border-radius:7px;border:1px solid var(--card-line);background:var(--surface);display:grid;place-items:center;color:var(--ink-muted);flex:none;transition:background .12s,color .12s}
.site-back:hover{background:var(--surface-hover);color:var(--ink)}
.site-back svg{transform:rotate(-90deg);width:12px;height:12px}
.site-head-meta{display:flex;align-items:center;gap:8px;flex-wrap:wrap}

/* per-card toolbar (between tab + cards) */
.toolbar{display:flex;align-items:center;justify-content:space-between;gap:10px;margin:0 0 12px;padding:0 2px;flex-wrap:wrap}
.toolbar .muted{font-size:12.5px}

/* credentials banner — replaces alert.ok for created-once secrets */
.card.credentials{display:flex;align-items:flex-start;gap:12px;border:1px solid #cfeacb;background:linear-gradient(180deg,#f5fbf4,#fff);color:#14532d}
.card.credentials svg{color:#16a34a;margin-top:3px}
.mono.pill{background:#0b1220;color:#fff;padding:2px 8px;border-radius:6px;font-size:12px}

/* per-database card */
.db-card{padding:14px 16px}
.db-head{display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;margin-bottom:10px}
.db-title{font-size:14px;font-weight:700;display:flex;align-items:center;gap:8px;color:#0b1220}
.db-title svg{color:#2563eb;width:16px;height:16px}
table.flat{border:none;border-radius:0;background:transparent;margin-top:4px}
table.flat th{background:transparent;padding:8px 0;border-bottom:1px solid var(--card-line);font-size:10.5px}
table.flat td{padding:10px 0;background:transparent}
table.flat tbody tr:hover{background:transparent}

/* empty state */
.card.empty{display:flex;align-items:center;gap:14px;padding:22px}
.empty-ic{width:42px;height:42px;border-radius:10px;background:#eff5ff;color:#2563eb;display:grid;place-items:center;flex:none}
.empty-ic svg{width:20px;height:20px}

/* tabbed site manager — flatter, underline style */
.tabs{display:flex;gap:0;background:transparent;border:none;border-bottom:1px solid var(--card-line);border-radius:0;padding:0;margin-bottom:14px;overflow-x:auto;box-shadow:none}
.tabs a{display:inline-flex;align-items:center;gap:6px;padding:8px 12px;border-radius:0;color:var(--ink-muted);font-weight:500;font-size:12.5px;white-space:nowrap;transition:color .12s,border-color .12s;border-bottom:2px solid transparent;margin-bottom:-1px}
.tabs a:hover{color:var(--ink)}
.tabs a.active{background:transparent;color:var(--ink);border-bottom-color:var(--ink)}
.tabs a.active svg{color:var(--ink);opacity:1}
.tabs a svg{width:13px;height:13px;opacity:.6}

/* toast notifications */
.toasts{position:fixed;top:18px;right:18px;display:flex;flex-direction:column;gap:8px;z-index:9999;pointer-events:none;max-width:calc(100% - 36px)}
.toast{pointer-events:auto;background:#0b1220;color:#fff;padding:11px 14px 11px 14px;border-radius:10px;box-shadow:0 12px 32px rgba(15,23,42,.22);font-weight:600;font-size:13px;max-width:380px;display:flex;align-items:flex-start;gap:10px;transform:translateX(120%);opacity:0;transition:transform .25s cubic-bezier(.2,.7,.2,1.2),opacity .2s ease;border-left:3px solid #3b82f6}
.toast.show{transform:translateX(0);opacity:1}
.toast.ok{border-left-color:#22c55e}
.toast.bad{background:#3a0a0a;border-left-color:#ef4444}
.toast.info{border-left-color:#3b82f6}
.toast .dot{width:8px;height:8px;border-radius:99px;background:#3b82f6;margin-top:5px;flex:none}
.toast.ok .dot{background:#22c55e}
.toast.bad .dot{background:#ef4444}
.toast .msg{flex:1;line-height:1.4;word-break:break-word;white-space:pre-wrap}
.toast .x{background:none;border:none;color:#94a3b8;cursor:pointer;padding:0;margin-left:6px;font-size:14px;line-height:1}
.toast .x:hover{color:#fff}

/* ---- Webuzo-style surfaces --------------------------------------------
   The Webuzo look is built from four repeating pieces: a row of stat pills
   with circular colour-coded icons, collapsible cards whose header carries a
   blue accent bar, a grid of large icon "tools" inside those cards, and ring
   gauges for server vitals. */

/* stat pills */
.wz-stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(215px,1fr));gap:12px;margin-bottom:14px}
.wz-stat{display:flex;align-items:center;gap:13px;background:var(--card);border:1px solid var(--card-line);border-radius:10px;padding:13px 15px;box-shadow:var(--shadow);transition:box-shadow .14s,transform .08s}
.wz-stat:hover{box-shadow:var(--shadow-lg)}
.wz-stat .s-ic{flex:none;width:46px;height:46px;border-radius:50%;display:grid;place-items:center;color:#fff}
.wz-stat .s-ic svg{width:21px;height:21px}
.wz-stat .s-txt{min-width:0;display:flex;flex-direction:column}
.wz-stat .s-label{display:block;font-size:12px;color:var(--ink-muted);line-height:1.3}
.wz-stat .s-val{display:block;font-size:16px;font-weight:600;color:var(--ink);letter-spacing:-.01em;line-height:1.35;word-break:break-word}
.ic-purple{background:var(--c-purple)}.ic-cyan{background:var(--c-cyan)}.ic-green{background:var(--c-green)}
.ic-salmon{background:var(--c-salmon)}.ic-amber{background:var(--c-amber)}.ic-blue{background:var(--c-blue)}
.ic-teal{background:var(--c-teal)}.ic-indigo{background:var(--c-indigo)}

/* collapsible card with accent-bar header */
details.wz-card{background:var(--card);border:1px solid var(--card-line);border-radius:10px;box-shadow:var(--shadow);margin-bottom:14px;overflow:hidden}
.wz-head{display:flex;align-items:center;gap:11px;padding:13px 16px;cursor:pointer;list-style:none;user-select:none}
.wz-head::-webkit-details-marker{display:none}
details.wz-card[open] .wz-head{border-bottom:1px solid var(--card-line)}
.wz-head .accent{flex:none;width:3px;height:19px;border-radius:2px;background:var(--brand-2)}
.wz-head h2{margin:0;font-size:15px;font-weight:600;letter-spacing:-.01em;color:var(--ink);display:flex;align-items:center;gap:9px}
.wz-head h2 svg{width:16px;height:16px;opacity:.6}
.wz-head .sp{flex:1}
.wz-head .chev{color:var(--brand-2);display:grid;place-items:center;transition:transform .18s}
.wz-head .chev svg{width:16px;height:16px}
details.wz-card:not([open]) .wz-head .chev{transform:rotate(180deg)}
.wz-body{padding:14px 16px}

/* icon tool grid — the signature Webuzo launcher */
.tool-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(108px,1fr));gap:4px;padding:12px}
.tool{display:flex;flex-direction:column;align-items:center;gap:9px;padding:14px 7px;border-radius:10px;color:var(--ink);font-size:11.5px;font-weight:450;text-align:center;line-height:1.35;transition:background .12s}
.tool:hover{background:var(--surface-hover)}
.tool .t-ic{width:44px;height:44px;border-radius:13px;display:grid;place-items:center;color:#fff;transition:transform .12s}
.tool:hover .t-ic{transform:translateY(-2px)}
.tool .t-ic svg{width:21px;height:21px}

/* ring gauges (pure CSS conic-gradient; --p is the percentage) */
.rings{display:flex;flex-wrap:wrap;gap:10px;justify-content:space-around;padding:6px 0}
.ring-item{display:flex;flex-direction:column;align-items:center;gap:7px;flex:1;min-width:104px}
.ring{width:94px;height:94px;border-radius:50%;display:grid;place-items:center;position:relative;
  background:conic-gradient(var(--rc,var(--brand-2)) calc(var(--p,0)*1%), var(--surface-hover) 0)}
.ring::before{content:"";position:absolute;inset:11px;border-radius:50%;background:var(--card)}
.ring .rv{position:relative;font-size:17px;font-weight:700;color:var(--ink);letter-spacing:-.02em;line-height:1.1;text-align:center}
.ring .rv small{display:block;font-size:9.5px;font-weight:500;color:var(--ink-muted);letter-spacing:0}
.ring-item .rlabel{font-size:12.5px;font-weight:500;color:var(--ink)}
.ring-item .rsub{font-size:11px;color:var(--ink-muted)}

/* key/value list used in server-info cards */
.kv{width:100%;border-collapse:collapse}
.kv td{padding:9px 2px;font-size:12.5px;border-bottom:1px solid var(--card-line);vertical-align:top}
.kv tr:last-child td{border-bottom:none}
.kv td:first-child{color:var(--ink-muted);width:44%}
.kv td:last-child{color:var(--ink);font-weight:500}

/* dashboard: main column + sticky right rail of server vitals */
.dash-cols{display:grid;grid-template-columns:minmax(0,1fr) 330px;gap:14px;align-items:start}
.dash-main{min-width:0}
.dash-side{min-width:0;position:sticky;top:70px}
@media (max-width:1080px){.dash-cols{grid-template-columns:1fr}.dash-side{position:static}}

/* ---- Plesk-style domain cards + tool grid ------------------------------
   Each website is a self-contained card: an identity header (domain, path,
   status chips, primary actions) above a grid of icon tools that jump
   straight into that site's tabs — the Plesk "Websites & Domains" pattern. */
.dom-card{background:var(--card);border:1px solid var(--card-line);border-radius:12px;margin-bottom:12px;box-shadow:var(--shadow);overflow:hidden;transition:border-color .12s,box-shadow .12s}
.dom-card:hover{border-color:var(--card-line-2);box-shadow:var(--shadow-lg)}
.dom-head{display:flex;align-items:flex-start;gap:12px;padding:14px 16px;flex-wrap:wrap}
.dom-fav{flex:none;width:38px;height:38px;border-radius:9px;display:grid;place-items:center;color:#fff;font-weight:700;font-size:17px;letter-spacing:-.02em;box-shadow:inset 0 0 0 1px rgba(255,255,255,.10)}
.dom-id{flex:1;min-width:180px;display:flex;flex-direction:column;gap:3px}
.dom-name{display:flex;align-items:center;gap:7px;font-size:15px;font-weight:650;letter-spacing:-.015em;color:var(--ink)}
.dom-name a:hover{color:var(--brand-2)}
.dom-name svg{width:13px;height:13px}
.dom-name .lock-ok{color:var(--ok)}
.dom-name .lock-bad{color:var(--ink-muted)}
.dom-path{font-size:11.5px;color:var(--ink-muted);font-family:ui-monospace,SFMono-Regular,Consolas,monospace}
.dom-chips{display:flex;gap:5px;flex-wrap:wrap;margin-top:5px}
.dom-act{display:flex;gap:6px;align-items:center;flex-wrap:wrap}
.dom-tools{display:grid;grid-template-columns:repeat(auto-fit,minmax(96px,1fr));gap:1px;background:var(--card-line);border-top:1px solid var(--card-line)}
.dom-tool{display:flex;flex-direction:column;align-items:center;justify-content:flex-start;gap:6px;padding:12px 6px;background:var(--card);color:var(--ink);font-size:11.5px;font-weight:500;text-align:center;transition:background .12s,color .12s}
.dom-tool:hover{background:var(--surface-hover);color:var(--brand-2)}
.dom-tool svg{width:17px;height:17px;opacity:.7}
.dom-tool:hover svg{opacity:1}
@media (max-width:620px){.dom-tools{grid-template-columns:repeat(3,1fr)}}

/* section band — Plesk groups related cards under a labelled rule */
.band{display:flex;align-items:center;gap:10px;margin:18px 0 10px}
.band:first-child{margin-top:0}
.band h2{margin:0;font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:.09em;color:var(--ink-muted);white-space:nowrap}
.band .rule{flex:1;height:1px;background:var(--card-line)}

/* quick-action launcher row */
.qa-row{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:8px}
.qa{display:flex;align-items:center;gap:10px;padding:11px 12px;background:var(--card);border:1px solid var(--card-line);border-radius:10px;color:var(--ink);font-size:12.5px;font-weight:550;box-shadow:var(--shadow);transition:border-color .12s,background .12s}
.qa:hover{border-color:var(--card-line-2);background:var(--surface-2)}
.qa .qa-ic{flex:none;width:30px;height:30px;border-radius:8px;background:var(--surface-2);color:var(--ink-muted);display:grid;place-items:center}
.qa:hover .qa-ic{background:linear-gradient(135deg,var(--brand),var(--accent));color:#fff}
.qa .qa-ic svg{width:15px;height:15px}
.qa small{display:block;font-weight:400;color:var(--ink-muted);font-size:11px;margin-top:1px}

/* health strip — server vitals as a compact meter list */
.health{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px}
.meter{display:flex;flex-direction:column;gap:5px}
.meter .mtop{display:flex;justify-content:space-between;align-items:baseline;gap:8px}
.meter .mlabel{display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;text-transform:uppercase;letter-spacing:.07em;color:var(--ink-muted)}
.meter .mlabel svg{width:12px;height:12px;opacity:.6}
.meter .mval{font-size:15px;font-weight:700;letter-spacing:-.015em;color:var(--ink)}
.meter .msub{font-size:11px;color:var(--ink-muted)}
.meter .bar{margin-top:0}
.bar > div.warnfill{background:linear-gradient(90deg,#f59e0b,#f97316)}
.bar > div.badfill{background:linear-gradient(90deg,#ef4444,#dc2626)}
[data-theme="dark"] .bar{background:#1c2640}

/* empty state */
.empty{display:flex;flex-direction:column;align-items:center;gap:10px;padding:44px 20px;text-align:center;color:var(--ink-muted)}
.empty .eic{width:46px;height:46px;border-radius:12px;background:var(--surface-2);display:grid;place-items:center;color:var(--ink-muted)}
.empty .eic svg{width:22px;height:22px}
.empty h3{margin:0;font-size:14px;font-weight:600;color:var(--ink);text-transform:none;letter-spacing:-.01em}
.empty p{margin:0;font-size:12.5px;max-width:44ch}


/* ===== Plesk-style layer ====================================================
   Slate sidebar with a cyan active bar, a white breadcrumb header with search,
   light 24px page titles, flat 4px cards, blue links, and tinted icon tiles. */
.shell{grid-template-columns:240px 1fr}
.brand{background:var(--panel);height:52px;padding:0 20px;font-size:17px;gap:10px}
.brand .mark{width:28px;height:28px;border-radius:6px;background:var(--nav-bar);box-shadow:none}
.brand small{display:none}
.navgroup{margin:18px 0 5px;padding:0 20px;font-size:10.5px;color:var(--muted);letter-spacing:.09em}
.nav a{padding:8px 20px;color:var(--text);font-size:13px;gap:11px}
.nav a:hover{background:rgba(255,255,255,.06);color:#fff}
.nav a.active{background:var(--panel-2);color:#fff;border-left-color:var(--nav-bar);font-weight:600}
.nav a svg{width:16px;height:16px;opacity:.7}
.nav .cnt{margin-left:auto;background:var(--bad);color:#fff;border-radius:9px;font-size:10.5px;font-weight:700;padding:0 6px;line-height:17px}

.topbar{height:52px;padding:0 26px;border-bottom:1px solid var(--card-line)}
.pk-crumb{display:flex;align-items:center;gap:7px;font-size:13px;color:var(--ink-muted);min-width:0;white-space:nowrap;overflow:hidden}
.pk-crumb a{color:var(--link)}
.pk-crumb a:hover{text-decoration:underline}
.pk-crumb .sep{opacity:.55}
.pk-crumb b{color:var(--ink);font-weight:600;overflow:hidden;text-overflow:ellipsis}
.pk-search{display:flex;align-items:center;gap:8px;width:300px;max-width:30vw;height:32px;padding:0 10px;border:1px solid var(--card-line);border-radius:3px;background:var(--surface-2);color:var(--ink-muted);font-size:12.5px;cursor:text}
.pk-search:hover{border-color:var(--card-line-2);background:var(--surface)}
.pk-search svg{width:14px;height:14px}
.pk-search .kbd{margin-left:auto}
.pk-user{display:flex;align-items:center;gap:8px;color:var(--ink);font-size:13px;font-weight:600;padding:3px 8px 3px 3px;border-radius:3px}
.pk-user:hover{background:var(--surface-hover)}
.pk-user .av{width:28px;height:28px;border-radius:50%;background:var(--brand-2);color:#fff;display:grid;place-items:center;font-size:12px;font-weight:700}
@media (max-width:760px){.pk-search span,.pk-user span:last-child{display:none}.pk-search{width:auto}}
.content{padding:22px 26px 44px;max-width:1520px}

.page-head{align-items:flex-start;margin-bottom:16px}
.page-head h1,.pk-title{margin:0;font-size:24px;font-weight:400;letter-spacing:-.01em;color:var(--ink)}
.page-head h1 svg{display:none}
.page-head p,.pk-sub{margin:6px 0 0;font-size:13px;color:var(--ink-muted);max-width:80ch}
.pk-sub{margin:4px 0 18px}
.pk-toolbar{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin:0 0 16px}
.pk-toolbar .grow{flex:1}
.pk-section-h{display:flex;align-items:center;gap:10px;margin:4px 0 12px;flex-wrap:wrap}
.pk-section-h h2{margin:0;font-size:18px;font-weight:400;color:var(--ink)}
.pk-section-h .grow{flex:1}

.card,details.wz-card,.dom-card,.wz-stat,.stat,table,.crumbs{border-radius:var(--radius);box-shadow:none}
.card h2{font-size:15px}
.crumbs{background:var(--card)}
.crumbs a{color:var(--link);font-weight:600}
.crumbs a:hover{background:var(--surface-hover);color:var(--link)}

.btn{border-radius:3px;font-size:13px;padding:6px 12px;border-color:var(--card-line-2)}
.btn.mini{padding:3px 9px;font-size:12px;border-radius:3px}
.btn.primary,.btn.brand,[data-theme="dark"] .btn.primary{background:var(--brand-2);border-color:var(--brand-2);color:#fff}
.btn.primary:hover,.btn.brand:hover,[data-theme="dark"] .btn.primary:hover{background:#1477a8;border-color:#1477a8;color:#fff}
.btn[disabled]{opacity:.55;cursor:not-allowed}
.input,select.input,textarea.input{border-radius:3px}
.input:focus{border-color:var(--brand);box-shadow:0 0 0 2px rgba(40,170,222,.18)}

.tabs a{font-size:13px;padding:10px 14px;border-bottom-width:3px}
.tabs a svg{display:none}
.tabs a.active{color:var(--ink);border-bottom-color:var(--brand-2);font-weight:600}

/* tinted icon chips instead of solid colour blobs */
.ic-purple{--c:var(--c-purple)}.ic-cyan{--c:var(--c-cyan)}.ic-green{--c:var(--c-green)}
.ic-salmon{--c:var(--c-salmon)}.ic-amber{--c:var(--c-amber)}.ic-blue{--c:var(--c-blue)}
.ic-teal{--c:var(--c-teal)}.ic-indigo{--c:var(--c-indigo)}
.t-ic[class*="ic-"],.s-ic[class*="ic-"]{background:var(--surface-2);background:color-mix(in srgb,var(--c) 13%,transparent);color:var(--c)}

.wz-stats{grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px;margin-bottom:18px}
.wz-stat{padding:14px 16px;gap:12px}
.wz-stat:hover{box-shadow:none;border-color:var(--card-line-2)}
.wz-stat .s-ic{width:40px;height:40px;border-radius:6px}
.wz-stat .s-ic svg{width:19px;height:19px}
.wz-stat .s-val{font-size:18px}
.wz-stat .s-sub{display:block;font-size:11.5px;color:var(--ink-muted)}
.wz-head .accent{display:none}
.wz-head h2{font-size:14.5px}
.wz-head .chev{color:var(--ink-muted)}

/* tool tiles: icon left, blue name + grey hint right */
.tool-grid{grid-template-columns:repeat(auto-fill,minmax(225px,1fr));gap:10px;padding:14px 16px}
.tool{flex-direction:row;align-items:center;text-align:left;gap:12px;padding:10px 12px;border:1px solid var(--card-line);border-radius:4px;background:var(--card);font-size:13px;font-weight:600;color:var(--link);line-height:1.3}
.tool:hover{border-color:var(--brand);background:var(--surface-hover)}
.tool .t-ic{width:38px;height:38px;border-radius:6px;flex:none}
.tool .t-ic svg{width:19px;height:19px}
.tool:hover .t-ic{transform:none}
.tool .t-txt{display:flex;flex-direction:column;min-width:0}
.tool small{display:block;margin-top:2px;color:var(--ink-muted);font-weight:400;font-size:11.5px}

/* website block (Websites & Domains) */
.pk-dom{background:var(--card);border:1px solid var(--card-line);border-radius:4px;margin-bottom:16px}
.pk-dom-head{display:flex;align-items:flex-start;gap:14px;padding:16px 18px 12px;flex-wrap:wrap}
.dom-fav{border-radius:6px}
.pk-dom-head .dom-fav{width:42px;height:42px;font-size:18px}
.pk-dom-id{flex:1;min-width:240px}
.pk-dom-name{display:flex;align-items:center;gap:9px;flex-wrap:wrap;font-size:18px;font-weight:600;color:var(--ink);letter-spacing:-.01em}
.pk-dom-name a{color:var(--link)}
.pk-dom-name a:hover{text-decoration:underline}
.pk-dom-meta{margin-top:5px;display:flex;flex-wrap:wrap;gap:4px 18px;font-size:12.5px;color:var(--ink-muted)}
.pk-dom-meta b{color:var(--ink);font-weight:600}
.pk-dom-meta a{color:var(--link)}
.pk-dom-meta svg{width:13px;height:13px;margin-right:3px;vertical-align:-2px}
.pk-dom-meta .sec-ok{color:var(--ok)}
.pk-dom-meta .sec-bad{color:var(--bad)}
.pk-dom-tabs{display:flex;gap:2px;padding:0 18px;border-bottom:1px solid var(--card-line);overflow-x:auto}
.pk-dom-tabs button{background:none;border:none;border-bottom:3px solid transparent;padding:9px 12px;font-size:13px;color:var(--ink-muted);cursor:pointer;white-space:nowrap;margin-bottom:-1px}
.pk-dom-tabs button:hover{color:var(--ink)}
.pk-dom-tabs button.active{color:var(--ink);border-bottom-color:var(--brand-2);font-weight:600}
.pk-dom-pane{padding:14px 18px 16px}
.pk-dom-pane .tool-grid{padding:0}

/* home */
.pk-home{display:grid;grid-template-columns:minmax(0,1fr) 340px;gap:20px;align-items:start}
@media (max-width:1180px){.pk-home{grid-template-columns:1fr}}
.pk-box{background:var(--card);border:1px solid var(--card-line);border-radius:4px;margin-bottom:16px}
.pk-box-h{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:12px 16px;border-bottom:1px solid var(--card-line);font-size:14.5px;font-weight:600;color:var(--ink)}
.pk-box-h a{font-size:12.5px;font-weight:400;color:var(--link)}
.pk-box-b{padding:14px 16px}
.pk-box .kv td{padding:8px 0}
.pk-links{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:4px 28px}
.pk-links h4{margin:4px 0 6px;font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:.07em;color:var(--ink-muted)}
.pk-links a{display:flex;align-items:center;gap:9px;padding:5px 0;color:var(--link);font-size:13px}
.pk-links a svg{width:15px;height:15px;color:var(--ink-muted)}
.pk-links a:hover span{text-decoration:underline}
.pk-stack-row{display:flex;align-items:center;gap:10px;padding:8px 0;border-bottom:1px solid var(--card-line);font-size:13px}
.pk-stack-row:last-child{border-bottom:none}
.pk-stack-row .nm{flex:1;min-width:0}
.pk-stack-row .v{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12px;color:var(--ink-muted)}

.pk-alert{display:flex;align-items:center;gap:12px;padding:12px 16px;border:1px solid;border-left-width:4px;border-radius:4px;margin-bottom:16px;font-size:13px;line-height:1.45}
.pk-alert svg{width:18px;height:18px;flex:none}
.pk-alert .grow{flex:1}
.pk-alert.bad{background:#fdf1f0;border-color:#f1c3bf;border-left-color:var(--bad);color:#7a1f18}
.pk-alert.warn{background:#fff8e8;border-color:#f3dca4;border-left-color:var(--warn);color:#6b4a05}
.pk-alert.ok{background:#eff8f1;border-color:#bfe3c8;border-left-color:var(--ok);color:#1d5a30}
.pk-alert.info{background:#eef7fc;border-color:#c3e2f2;border-left-color:var(--brand-2);color:#11506f}
[data-theme="dark"] .pk-alert{background:var(--surface-2);color:var(--ink);border-color:var(--card-line)}
[data-theme="dark"] .pk-alert.bad{border-left-color:var(--bad)}
[data-theme="dark"] .pk-alert.warn{border-left-color:var(--warn)}
[data-theme="dark"] .pk-alert.ok{border-left-color:var(--ok)}
[data-theme="dark"] .pk-alert.info{border-left-color:var(--brand-2)}
.pk-log{margin:0;padding:14px 16px;max-height:420px;overflow:auto;background:#0f1722;color:#cfe3f1;font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12px;line-height:1.5;white-space:pre-wrap;word-break:break-word}

/* site header */
.pk-site-head{display:flex;align-items:flex-start;gap:14px;flex-wrap:wrap;margin:0 0 14px}
.pk-site-head .dom-fav{width:46px;height:46px;font-size:20px}

/* site-aware file manager */
.fm-layout{display:grid;grid-template-columns:230px minmax(0,1fr);gap:16px;align-items:start}
@media (max-width:980px){.fm-layout{grid-template-columns:1fr}}
.fm-main{min-width:0}
.fm-sites{background:var(--card);border:1px solid var(--card-line);border-radius:4px;position:sticky;top:68px;max-height:calc(100vh - 90px);overflow:auto}
.fm-sites h4{margin:0;padding:11px 14px;font-size:11px;text-transform:uppercase;letter-spacing:.07em;color:var(--ink-muted);border-bottom:1px solid var(--card-line)}
.fm-sites a{display:flex;align-items:center;gap:9px;padding:8px 14px;font-size:13px;color:var(--ink);border-left:3px solid transparent}
.fm-sites a:hover{background:var(--surface-hover)}
.fm-sites a.active{background:var(--surface-hover);border-left-color:var(--brand-2);font-weight:600;color:var(--link)}
.fm-sites a svg{width:15px;height:15px;color:var(--ink-muted);flex:none}
.fm-sites a span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}

@media (max-width:880px){
  .shell{grid-template-columns:1fr}
  aside.side{position:relative;height:auto}
}
.tabs{overflow-y:hidden}
</style>
</head><body>
{{if eq .View "login"}}
  {{template "login" .}}
{{else if eq .View "updating"}}
  {{template "updating" .}}
{{else}}
<div class="shell">
  <aside class="side">
    <a class="brand" href="/"><span class="mark">{{icon "logo"}}</span><span>hostQ</span></a>
    <div class="navgroup">Hosting</div>
    <nav class="nav">
      <a href="/" class="{{if eq .View "dashboard"}}active{{end}}">{{icon "home"}}<span>Home</span></a>
      <a href="/sites" class="{{if or (eq .View "sites") (eq .View "site") (eq .View "siteadd")}}active{{end}}">{{icon "globe"}}<span>Websites &amp; Domains</span></a>
      <a href="/files?path=/" class="{{if or (eq .View "files") (eq .View "fileedit")}}active{{end}}">{{icon "folder"}}<span>File Manager</span></a>
      <a href="/databases" class="{{if eq .View "databases"}}active{{end}}">{{icon "database"}}<span>Databases</span></a>
      <a href="/wordpress" class="{{if eq .View "wordpress"}}active{{end}}">{{icon "wordpress"}}<span>WordPress</span></a>
    </nav>
    <div class="navgroup">Server</div>
    <nav class="nav">
      <a href="/services" class="{{if eq .View "services"}}active{{end}}">{{icon "server"}}<span>Services &amp; Packages</span></a>
      <a href="/monitoring" class="{{if eq .View "monitoring"}}active{{end}}">{{icon "bar"}}<span>Monitoring</span></a>
      <a href="/php" class="{{if eq .View "php"}}active{{end}}">{{icon "cpu"}}<span>PHP Versions</span></a>
      <a href="/ssl" class="{{if eq .View "ssl"}}active{{end}}">{{icon "lock"}}<span>SSL/TLS Certificates</span></a>
      <a href="/redis" class="{{if eq .View "redis"}}active{{end}}">{{icon "activity"}}<span>Redis Cache</span></a>
      <a href="/cron" class="{{if eq .View "cron"}}active{{end}}">{{icon "clock"}}<span>Scheduled Tasks</span></a>
      <a href="/backup-storage" class="{{if eq .View "backupstorage"}}active{{end}}">{{icon "archive"}}<span>Backup Storage</span></a>
      <a href="/updates" class="{{if eq .View "updates"}}active{{end}}">{{icon "download"}}<span>Updates</span>{{if .Updates}}<span class="cnt up" title="Updates available">{{.Updates}}</span>{{end}}</a>
    </nav>
    <div class="navgroup">Security</div>
    <nav class="nav">
      <a href="/security-updates" class="{{if eq .View "secupdates"}}active{{end}}">{{icon "shield"}}<span>Security Updates</span>{{if .SecBad}}<span class="cnt" title="Critical issues">{{.SecBad}}</span>{{end}}</a>
      <a href="/firewall" class="{{if eq .View "firewall"}}active{{end}}">{{icon "alert"}}<span>Firewall</span></a>
      <a href="/audit" class="{{if eq .View "audit"}}active{{end}}">{{icon "activity"}}<span>Audit Log</span></a>
    </nav>
    <div class="navgroup">Account</div>
    <nav class="nav">
      <a href="/account" class="{{if eq .View "account"}}active{{end}}">{{icon "users"}}<span>Account &amp; Access</span></a>
      <a href="/logout">{{icon "logout"}}<span>Sign out</span></a>
    </nav>
    <div class="side-foot">
      <div class="row"><span>{{now.Format "Mon Jan 02"}}</span><span>{{now.Format "15:04"}}</span></div>
      <div class="row"><span>hostQ {{.Version}}</span></div>
    </div>
  </aside>
  <main class="main">
    <header class="topbar">
      <nav class="pk-crumb" aria-label="Breadcrumb">
        <a href="/">Home</a>
        {{if eq .View "site"}}<span class="sep">›</span><a href="/sites">Websites &amp; Domains</a><span class="sep">›</span><b>{{.Site.Domain}}</b>
        {{else if eq .View "backups"}}<span class="sep">›</span><a href="/sites">Websites &amp; Domains</a><span class="sep">›</span><a href="/site?domain={{.Site.Domain}}">{{.Site.Domain}}</a><span class="sep">›</span><b>Backup &amp; Restore</b>
        {{else if eq .View "siteadd"}}<span class="sep">›</span><a href="/sites">Websites &amp; Domains</a><span class="sep">›</span><b>{{.Title}}</b>
        {{else if eq .View "files"}}<span class="sep">›</span>{{if .FMSite}}<a href="/files?path=/">File Manager</a><span class="sep">›</span><b>{{.FMSite.Domain}}</b>{{else}}<b>File Manager</b>{{end}}
        {{else if ne .View "dashboard"}}<span class="sep">›</span><b>{{.Title}}</b>{{end}}
      </nav>
      <div class="right">
        <button type="button" class="pk-search" onclick="openPalette()" title="Search (Ctrl/Cmd+K)">{{icon "search"}}<span>Search websites, tools…</span><span class="kbd">Ctrl K</span></button>
        <button type="button" class="iconbtn" id="themeBtn" onclick="toggleTheme()" title="Light / dark theme">{{icon "moon"}}</button>
        <a class="pk-user" href="/account" title="Account &amp; Access"><span class="av">A</span><span>Administrator</span></a>
      </div>
    </header>
    <div class="content">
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
      {{else if eq .View "fileedit"}}{{template "fileedit" .}}
      {{else if eq .View "siteadd"}}{{template "siteadd" .}}
      {{else if eq .View "updates"}}{{template "updates" .}}
      {{else if eq .View "secupdates"}}{{template "secupdates" .}}
      {{else if eq .View "backupstorage"}}{{template "backupstorage" .}}
      {{end}}
    </div>
  </main>
</div>
<div id="toasts" class="toasts" aria-live="polite"></div>

<!-- Cmd+K command palette -->
<div class="modal-bg" id="palette" style="align-items:flex-start;padding-top:12vh">
  <div class="modal palette" role="dialog" aria-label="Quick search">
    <input class="input palette-input" id="paletteInput" placeholder="Search sites, pages, actions…" autocomplete="off">
    <div class="palette-list" id="paletteList"></div>
    <div class="palette-foot"><span><span class="kbd">↑↓</span> navigate</span><span><span class="kbd">↵</span> open</span><span><span class="kbd">esc</span> close</span></div>
  </div>
</div>
<div id="palette-data" hidden>
  <a data-cat="Pages" data-icon="layout" href="/">Dashboard</a>
  <a data-cat="Pages" data-icon="globe" href="/sites">All sites</a>
  <a data-cat="Pages" data-icon="folder" href="/files?path=/">File manager</a>
  <a data-cat="Pages" data-icon="server" href="/services">Services</a>
  <a data-cat="Pages" data-icon="clock" href="/cron">Cron jobs</a>
  <a data-cat="Pages" data-icon="cpu" href="/php">PHP versions</a>
  <a data-cat="Pages" data-icon="activity" href="/redis">Redis cache</a>
  <a data-cat="Pages" data-icon="database" href="/databases">All databases</a>
  <a data-cat="Pages" data-icon="wordpress" href="/wordpress">All WordPress</a>
  <a data-cat="Pages" data-icon="shield" href="/ssl">All certificates</a>
  <a data-cat="Admin" data-icon="archive" href="/backup-storage">Backup storage (S3, R2, Google Drive, OneDrive)</a>
  <a data-cat="Admin" data-icon="shield" href="/security-updates">Security updates (Nginx / PHP CVEs)</a>
  <a data-cat="Admin" data-icon="download" href="/updates">Updates (hostQ version)</a>
  <a data-cat="Admin" data-icon="shield" href="/firewall">Firewall (fail2ban)</a>
  <a data-cat="Admin" data-icon="users" href="/account">Account &amp; allowlist</a>
  <a data-cat="Admin" data-icon="activity" href="/audit">Audit log</a>
  <a data-cat="Admin" data-icon="logout" href="/logout">Sign out</a>
  {{range .PaletteSites}}<a data-cat="Sites" data-icon="globe" href="/site?domain={{.Domain}}">{{.Domain}}</a>{{end}}
</div>

<script>
// Theme: dark/light toggle saved per-browser, picks up prefers-color-scheme.
(function(){
  var saved = localStorage.getItem('hostq-theme');
  var sys = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  document.documentElement.dataset.theme = saved || sys;
})();
function toggleTheme(){
  var cur = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
  document.documentElement.dataset.theme = cur;
  localStorage.setItem('hostq-theme', cur);
}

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
  setTimeout(function(){ inp.focus(); }, 30);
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
// Website cards: switch tool tabs in place (Dashboard / Hosting / Files …).
document.addEventListener('click',function(e){
  var b=e.target.closest && e.target.closest('.pk-dom-tabs button');
  if(!b) return;
  var card=b.closest('.pk-dom');
  card.querySelectorAll('.pk-dom-tabs button').forEach(function(x){ x.classList.toggle('active', x===b); x.setAttribute('aria-selected', x===b ? 'true' : 'false'); });
  card.querySelectorAll('.pk-dom-pane').forEach(function(p){ p.hidden = p.dataset.pane !== b.dataset.pane; });
});
function pkFilterSites(q){
  q=(q||'').trim().toLowerCase();
  document.querySelectorAll('.pk-dom[data-domain]').forEach(function(c){ c.hidden = q && c.dataset.domain.indexOf(q) < 0; });
}
</script>

<script>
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
// Confirm on data-confirm forms
document.addEventListener('submit',function(e){
  var m=(e.submitter&&e.submitter.getAttribute('data-confirm'))||e.target.getAttribute('data-confirm');
  if(m && !confirm(m)){ e.preventDefault(); }
});
// Generic modal helpers. Modals marked with the "persistent" class survive
// backdrop clicks and Escape — used for the upload progress modal so an
// accidental side-click doesn't hide an in-flight transfer.
function openModal(id){ var el=document.getElementById(id); if(el){ el.classList.add('show'); } }
function closeModal(id){ var el=document.getElementById(id); if(el){ el.classList.remove('show'); } }
document.addEventListener('click',function(e){
  if(e.target.classList && e.target.classList.contains('modal-bg') && !e.target.classList.contains('persistent')){
    e.target.classList.remove('show');
  }
});
document.addEventListener('keydown',function(e){
  if(e.key==='Escape'){
    document.querySelectorAll('.modal-bg.show').forEach(function(m){
      if(!m.classList.contains('persistent')){ m.classList.remove('show'); }
    });
  }
});
</script>
{{template "feedbackscript"}}
{{end}}
</body></html>
{{end}}

{{define "domcard"}}
<div class="pk-dom" data-domain="{{.Domain}}">
  <div class="pk-dom-head">
    <span class="dom-fav" style="background:linear-gradient(135deg,hsl({{.HeroHue}} 60% 50%),hsl({{.HeroHue}} 60% 38%))">{{.HeroLetter}}</span>
    <div class="pk-dom-id">
      <div class="pk-dom-name">
        <a href="/site?domain={{.Domain}}">{{.Domain}}</a>
        {{if .Enabled}}<span class="badge ok">Active</span>{{else}}<span class="badge bad">Suspended</span>{{end}}
      </div>
      <div class="pk-dom-meta">
        <span>Website at <a class="mono" href="/files?path=/{{.Domain}}/htdocs">{{.Root}}</a></span>
        <span>PHP <b>{{.PHPVersion}}</b></span>
        <span>Web server <b>{{if eq .Backend "apache"}}Nginx + Apache{{else}}Nginx{{end}}</b></span>
        {{if .SSL}}<span class="sec-ok">{{icon "lock"}}Secured with SSL/TLS</span>{{else}}<span class="sec-bad">{{icon "alert"}}Not secured</span>{{end}}
        {{if .Cache}}<span>Cache <b>on</b></span>{{end}}
        {{if .SizeHuman}}<span>Disk <b>{{.SizeHuman}}</b></span>{{end}}
      </div>
    </div>
    <div class="dom-act">
      <a class="btn" href="http{{if .SSL}}s{{end}}://{{.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open</a>
      <a class="btn primary" href="/site?domain={{.Domain}}">Manage</a>
    </div>
  </div>
  <div class="pk-dom-tabs" role="tablist">
    <button type="button" class="active" data-pane="dash" aria-selected="true">Dashboard</button>
    <button type="button" data-pane="hosting">Hosting &amp; DNS</button>
    <button type="button" data-pane="files">Files &amp; Databases</button>
    <button type="button" data-pane="security">Security</button>
    <button type="button" data-pane="stats">Statistics</button>
  </div>
  <div class="pk-dom-pane" data-pane="dash"><div class="tool-grid">
      <a class="tool" href="/files?path=/{{.Domain}}/htdocs"><span class="t-ic ic-amber">{{icon "folderOpen"}}</span><span class="t-txt">File Manager<small>Upload &amp; edit site files</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=database"><span class="t-ic ic-blue">{{icon "database"}}</span><span class="t-txt">Databases<small>MySQL databases &amp; users</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=wordpress"><span class="t-ic ic-cyan">{{icon "wordpress"}}</span><span class="t-txt">WordPress<small>Install &amp; manage WordPress</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=ssl"><span class="t-ic ic-green">{{icon "lock"}}</span><span class="t-txt">SSL/TLS Certificates<small>Let&#39;s Encrypt for this site</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=php"><span class="t-ic ic-indigo">{{icon "cpu"}}</span><span class="t-txt">PHP Settings<small>Version, limits &amp; extensions</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=backups"><span class="t-ic ic-teal">{{icon "archive"}}</span><span class="t-txt">Backup &amp; Restore<small>Site &amp; database backups</small></span></a>
  </div></div>
  <div class="pk-dom-pane" data-pane="hosting" hidden><div class="tool-grid">
      <a class="tool" href="/site?domain={{.Domain}}&tab=overview"><span class="t-ic ic-blue">{{icon "sliders"}}</span><span class="t-txt">Hosting Settings<small>Document root &amp; status</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=domains"><span class="t-ic ic-teal">{{icon "globe"}}</span><span class="t-txt">Domains &amp; Aliases<small>Extra hostnames for this site</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=php"><span class="t-ic ic-indigo">{{icon "cpu"}}</span><span class="t-txt">PHP Settings<small>Version, limits &amp; extensions</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=nginx"><span class="t-ic ic-purple">{{icon "server"}}</span><span class="t-txt">Nginx Settings<small>Custom directives, validated</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=cache"><span class="t-ic ic-green">{{icon "activity"}}</span><span class="t-txt">Caching<small>FastCGI page cache</small></span></a>
  </div></div>
  <div class="pk-dom-pane" data-pane="files" hidden><div class="tool-grid">
      <a class="tool" href="/files?path=/{{.Domain}}/htdocs"><span class="t-ic ic-amber">{{icon "folderOpen"}}</span><span class="t-txt">File Manager<small>Upload &amp; edit site files</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=database"><span class="t-ic ic-blue">{{icon "database"}}</span><span class="t-txt">Databases<small>MySQL databases &amp; users</small></span></a>
      <a class="tool" href="/phpmyadmin/"><span class="t-ic ic-salmon">{{icon "layers"}}</span><span class="t-txt">phpMyAdmin<small>Browse &amp; query databases</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=backups"><span class="t-ic ic-teal">{{icon "archive"}}</span><span class="t-txt">Backup &amp; Restore<small>Site &amp; database backups</small></span></a>
  </div></div>
  <div class="pk-dom-pane" data-pane="security" hidden><div class="tool-grid">
      <a class="tool" href="/site?domain={{.Domain}}&tab=ssl"><span class="t-ic ic-green">{{icon "lock"}}</span><span class="t-txt">SSL/TLS Certificates<small>Let&#39;s Encrypt for this site</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=security"><span class="t-ic ic-salmon">{{icon "alert"}}</span><span class="t-txt">Malware Scan<small>Scan &amp; quarantine files</small></span></a>
      <a class="tool" href="/firewall"><span class="t-ic ic-purple">{{icon "shield"}}</span><span class="t-txt">Firewall<small>Open ports &amp; blocked IPs</small></span></a>
      <a class="tool" href="/security-updates"><span class="t-ic ic-blue">{{icon "refresh"}}</span><span class="t-txt">Security Updates<small>Nginx &amp; PHP patches</small></span></a>
  </div></div>
  <div class="pk-dom-pane" data-pane="stats" hidden><div class="tool-grid">
      <a class="tool" href="/site?domain={{.Domain}}&tab=usage"><span class="t-ic ic-teal">{{icon "activity"}}</span><span class="t-txt">Usage Graphs<small>Requests, traffic, errors, disk</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=logs"><span class="t-ic ic-indigo">{{icon "file"}}</span><span class="t-txt">Live Logs<small>Access &amp; error log</small></span></a>
      <a class="tool" href="/site?domain={{.Domain}}&tab=analytics"><span class="t-ic ic-blue">{{icon "bar"}}</span><span class="t-txt">Analytics<small>Visits, traffic &amp; status codes</small></span></a>
      <a class="tool" href="/files?path=/{{.Domain}}"><span class="t-ic ic-amber">{{icon "hardDrive"}}</span><span class="t-txt">Disk Usage<small>Browse the site&#39;s storage</small></span></a>
  </div></div>
</div>
{{end}}

{{define "dashboard"}}
<h1 class="pk-title">Home</h1>
<p class="pk-sub">{{.Stats.Hostname}} · up {{.Stats.Uptime}} · load {{.Stats.LoadAvg}}</p>

{{with .Stack}}{{if gt .Bad 0}}
<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Bad}} critical security issue{{if ne .Bad 1}}s{{end}} in the web stack.</b> Nginx or PHP on this server is missing fixes for security advisories published through {{.Advisory}}.</div><a class="btn primary" href="/security-updates">Review &amp; update</a></div>
{{else if gt .Warn 0}}
<div class="pk-alert warn">{{icon "info"}}<div class="grow"><b>{{.Warn}} security recommendation{{if ne .Warn 1}}s{{end}}</b> for Nginx / PHP.</div><a class="btn" href="/security-updates">Review</a></div>
{{end}}{{end}}

<div class="wz-stats">
  <div class="wz-stat"><span class="s-ic ic-blue">{{icon "globe"}}</span><span class="s-txt"><span class="s-label">Websites</span><span class="s-val">{{len .Sites}}</span></span></div>
  <div class="wz-stat"><span class="s-ic ic-amber">{{icon "activity"}}</span><span class="s-txt"><span class="s-label">Memory</span><span class="s-val">{{.Stats.MemPercent}}%</span><span class="s-sub">{{.Stats.MemUsed}} of {{.Stats.MemTotal}}</span></span></div>
  <div class="wz-stat"><span class="s-ic ic-teal">{{icon "hardDrive"}}</span><span class="s-txt"><span class="s-label">Web disk</span><span class="s-val">{{.Stats.DiskPercent}}%</span><span class="s-sub">{{.Stats.DiskUsed}} of {{.Stats.DiskTotal}}</span></span></div>
  <div class="wz-stat"><span class="s-ic ic-purple">{{icon "cpu"}}</span><span class="s-txt"><span class="s-label">CPU</span><span class="s-val">{{.Stats.CPUCount}} cores</span><span class="s-sub">load {{.Stats.LoadAvg}}</span></span></div>
</div>

<div class="pk-home">
<div style="min-width:0">
  <div class="pk-section-h">
    <h2>Websites &amp; Domains</h2><span class="badge">{{len .Sites}}</span><span class="grow"></span>
    <a class="btn primary" href="/sites/add">{{icon "plus"}} Add Website</a>
    <a class="btn" href="/files?path=/">{{icon "folderOpen"}} File Manager</a>
  </div>
  {{range .Sites}}{{template "domcard" .}}{{else}}
  <div class="pk-box"><div class="empty">
    <span class="eic">{{icon "globe"}}</span>
    <h3>No websites yet</h3>
    <p>Add your first website — hostQ creates the document root, the Nginx vhost and the PHP pool for you.</p>
    <a class="btn primary" href="/sites/add">{{icon "plus"}} Add Website</a>
  </div></div>
  {{end}}

  <div class="pk-box">
    <div class="pk-box-h">Tools &amp; Settings</div>
    <div class="pk-box-b pk-links">
      <div>
        <h4>Hosting</h4>
        <a href="/sites">{{icon "globe"}}<span>Websites &amp; Domains</span></a>
        <a href="/files?path=/">{{icon "folderOpen"}}<span>File Manager</span></a>
        <a href="/databases">{{icon "database"}}<span>Databases</span></a>
        <a href="/phpmyadmin/">{{icon "layers"}}<span>phpMyAdmin</span></a>
        <a href="/wordpress">{{icon "wordpress"}}<span>WordPress</span></a>
      </div>
      <div>
        <h4>Server</h4>
        <a href="/services">{{icon "server"}}<span>Services &amp; Packages</span></a>
        <a href="/php">{{icon "cpu"}}<span>PHP Versions</span></a>
        <a href="/ssl">{{icon "lock"}}<span>SSL/TLS Certificates</span></a>
        <a href="/redis">{{icon "activity"}}<span>Redis Cache</span></a>
        <a href="/cron">{{icon "clock"}}<span>Scheduled Tasks</span></a>
        <a href="/backup-storage">{{icon "archive"}}<span>Backup Storage</span></a>
      </div>
      <div>
        <h4>Security</h4>
        <a href="/security-updates">{{icon "shield"}}<span>Security Updates</span></a>
        <a href="/firewall">{{icon "alert"}}<span>Firewall</span></a>
        <a href="/audit">{{icon "activity"}}<span>Audit Log</span></a>
        <a href="/account">{{icon "users"}}<span>Account &amp; Access</span></a>
      </div>
    </div>
  </div>
</div>

<aside style="min-width:0">
  <div class="pk-box">
    <div class="pk-box-h">Server</div>
    <div class="pk-box-b">
      <div class="rings">
        <div class="ring-item">
          <div class="ring" style="--p:{{.Stats.MemPercent}};--rc:#1a8bc4"><span class="rv">{{.Stats.MemPercent}}%<small>used</small></span></div>
          <span class="rlabel">Memory</span>
          <span class="rsub">{{.Stats.MemUsed}} / {{.Stats.MemTotal}}</span>
        </div>
        <div class="ring-item">
          <div class="ring" style="--p:{{.Stats.DiskPercent}};--rc:#159e8f"><span class="rv">{{.Stats.DiskPercent}}%<small>used</small></span></div>
          <span class="rlabel">Web disk</span>
          <span class="rsub">{{.Stats.DiskUsed}} / {{.Stats.DiskTotal}}</span>
        </div>
      </div>
      <table class="kv" style="margin-top:10px">
        <tr><td>Hostname</td><td>{{.Stats.Hostname}}</td></tr>
        <tr><td>CPU cores</td><td>{{.Stats.CPUCount}}</td></tr>
        <tr><td>Load average</td><td>{{.Stats.LoadAvg}}</td></tr>
        <tr><td>Uptime</td><td>{{.Stats.Uptime}}</td></tr>
      </table>
    </div>
  </div>

  <div class="pk-box">
    <div class="pk-box-h">Web stack security <a href="/security-updates">Details</a></div>
    <div class="pk-box-b">
      {{with .Stack}}
        {{range .Items}}<div class="pk-stack-row"><span class="nm">{{.Name}}</span><span class="v">{{.Installed}}</span><span class="badge {{.Level}}">{{.Status}}</span></div>{{end}}
      {{else}}<p class="muted" style="margin:0">Checking installed Nginx and PHP versions…</p>{{end}}
    </div>
  </div>

  <div class="pk-box">
    <div class="pk-box-h">Services <a href="/services">Manage</a></div>
    <div class="pk-box-b" style="padding-top:4px;padding-bottom:4px">
      <table class="kv">
        {{range .Services}}<tr>
          <td>{{.Name}}</td>
          <td style="text-align:right">
            {{if not .Installed}}<span class="badge">not installed</span>
            {{else if .Service}}{{if .Active}}<span class="badge ok">running</span>{{else}}<span class="badge bad">stopped</span>{{end}}
            {{else}}<span class="badge ok">installed</span>{{end}}
          </td>
        </tr>{{end}}
      </table>
    </div>
  </div>
</aside>
</div>
{{end}}

{{define "sites"}}
<div class="page-head">
  <div><h1>Websites &amp; Domains</h1><p>{{len .Sites}} website{{if ne (len .Sites) 1}}s{{end}} on this server. Each card holds every tool for that site.</p></div>
</div>
<div class="pk-toolbar">
  <a class="btn primary" href="/sites/add">{{icon "plus"}} Add Website</a>
  <a class="btn" href="/files?path=/">{{icon "folderOpen"}} File Manager</a>
  <a class="btn" href="/ssl">{{icon "lock"}} SSL/TLS Certificates</a>
  <a class="btn" href="/databases">{{icon "database"}} Databases</a>
  <span class="grow"></span>
  {{if gt (len .Sites) 1}}<input class="input" style="max-width:240px" type="search" placeholder="Filter websites…" oninput="pkFilterSites(this.value)" aria-label="Filter websites">{{end}}
</div>
{{if .Error}}<div class="alert bad">{{icon "alert"}} {{.Error}}</div>{{end}}
{{range .Sites}}{{template "domcard" .}}{{else}}
<div class="pk-box"><div class="empty">
  <span class="eic">{{icon "globe"}}</span>
  <h3>No websites yet</h3>
  <p>Add your first website to get a document root, an Nginx vhost and a PHP pool provisioned automatically.</p>
  <a class="btn primary" href="/sites/add">{{icon "plus"}} Add Website</a>
</div></div>
{{end}}
{{end}}

{{define "site"}}
<div class="pk-site-head">
  <span class="dom-fav" style="background:linear-gradient(135deg,hsl({{.HeroHue}} 60% 50%),hsl({{.HeroHue}} 60% 38%))">{{.HeroLetter}}</span>
  <div class="pk-dom-id">
    <div class="pk-dom-name" style="font-size:24px;font-weight:400">{{.Site.Domain}}
      {{if .Site.Enabled}}<span class="badge ok">Active</span>{{else}}<span class="badge bad">Suspended</span>{{end}}</div>
    <div class="pk-dom-meta">
      <span>Website at <a class="mono" href="/files?path=/{{.Site.Domain}}/htdocs">{{.Site.Root}}</a></span>
      <span>PHP <b>{{.Site.PHPVersion}}</b></span>
      <span>Web server <b>{{if eq .Site.Backend "apache"}}Nginx + Apache{{else}}Nginx{{end}}</b></span>
      {{if .Site.SSL}}<span class="sec-ok">{{icon "lock"}}Secured with SSL/TLS</span>{{else}}<span class="sec-bad">{{icon "alert"}}Not secured</span>{{end}}
      {{if .Site.Cache}}<span>Cache <b>on</b></span>{{end}}
    </div>
  </div>
  <div class="dom-act">
    <a class="btn" href="/files?path=/{{.Site.Domain}}/htdocs">{{icon "folderOpen"}} Files</a>
    {{if .WPOnSite}}<a class="btn" href="/wordpress?manage={{.Site.Domain}}">{{icon "wordpress"}} WordPress</a>{{end}}
    <a class="btn primary" href="http{{if .Site.SSL}}s{{end}}://{{.Site.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open in browser</a>
  </div>
</div>

<div class="tabs">
  <a href="/site?domain={{.Site.Domain}}&tab=overview"  class="{{if eq .Tab "overview"}}active{{end}}">{{icon "layout"}} Overview</a>
  <a href="/site?domain={{.Site.Domain}}&tab=database"  class="{{if eq .Tab "database"}}active{{end}}">{{icon "database"}} Database</a>
  <a href="/site?domain={{.Site.Domain}}&tab=wordpress" class="{{if eq .Tab "wordpress"}}active{{end}}">{{icon "wordpress"}} WordPress</a>
  <a href="/site?domain={{.Site.Domain}}&tab=domains"   class="{{if eq .Tab "domains"}}active{{end}}">{{icon "globe"}} Domains</a>
  <a href="/site?domain={{.Site.Domain}}&tab=ssl"       class="{{if eq .Tab "ssl"}}active{{end}}">{{icon "shield"}} SSL</a>
  <a href="/site?domain={{.Site.Domain}}&tab=php"       class="{{if eq .Tab "php"}}active{{end}}">{{icon "cpu"}} PHP</a>
  <a href="/site?domain={{.Site.Domain}}&tab=cache"     class="{{if eq .Tab "cache"}}active{{end}}">{{icon "activity"}} Cache</a>
  <a href="/site?domain={{.Site.Domain}}&tab=analytics" class="{{if eq .Tab "analytics"}}active{{end}}">{{icon "bar"}} Analytics</a>
  <a href="/site?domain={{.Site.Domain}}&tab=usage"     class="{{if eq .Tab "usage"}}active{{end}}">{{icon "activity"}} Usage</a>
  <a href="/site?domain={{.Site.Domain}}&tab=logs"      class="{{if eq .Tab "logs"}}active{{end}}">{{icon "file"}} Logs</a>
  <a href="/files?path=/{{.Site.Domain}}/htdocs">{{icon "folderOpen"}} Files</a>
  <a href="/site?domain={{.Site.Domain}}&tab=nginx"     class="{{if eq .Tab "nginx"}}active{{end}}">{{icon "server"}} Nginx</a>
  <a href="/site?domain={{.Site.Domain}}&tab=security"  class="{{if eq .Tab "security"}}active{{end}}">{{icon "shield"}} Security</a>
  <a href="/site?domain={{.Site.Domain}}&tab=backups"   class="{{if eq .Tab "backups"}}active{{end}}">{{icon "archive"}} Backups</a>
</div>

{{if eq .Tab "overview"}}
  <details class="wz-card" open>
    <summary class="wz-head"><h2>Website tools</h2><span class="sp"></span><span class="chev">{{icon "chevronUp"}}</span></summary>
    <div class="tool-grid">
      <a class="tool" href="/files?path=/{{.Site.Domain}}/htdocs"><span class="t-ic ic-amber">{{icon "folderOpen"}}</span><span class="t-txt">File Manager<small>Upload &amp; edit site files</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=database"><span class="t-ic ic-blue">{{icon "database"}}</span><span class="t-txt">Databases<small>MySQL databases &amp; users</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=wordpress"><span class="t-ic ic-cyan">{{icon "wordpress"}}</span><span class="t-txt">WordPress<small>Install &amp; manage WordPress</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=ssl"><span class="t-ic ic-green">{{icon "lock"}}</span><span class="t-txt">SSL/TLS Certificates<small>Let&#39;s Encrypt for this site</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=php"><span class="t-ic ic-indigo">{{icon "cpu"}}</span><span class="t-txt">PHP Settings<small>Version, limits &amp; extensions</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=domains"><span class="t-ic ic-teal">{{icon "globe"}}</span><span class="t-txt">Domains &amp; Aliases<small>Extra hostnames for this site</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=cache"><span class="t-ic ic-green">{{icon "activity"}}</span><span class="t-txt">Caching<small>FastCGI page cache</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=usage"><span class="t-ic ic-teal">{{icon "activity"}}</span><span class="t-txt">Usage Graphs<small>Requests, traffic, errors, disk</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=logs"><span class="t-ic ic-indigo">{{icon "file"}}</span><span class="t-txt">Live Logs<small>Access &amp; error log</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=analytics"><span class="t-ic ic-blue">{{icon "bar"}}</span><span class="t-txt">Analytics<small>Visits, traffic &amp; status codes</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=nginx"><span class="t-ic ic-purple">{{icon "server"}}</span><span class="t-txt">Nginx Settings<small>Custom directives, validated</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=security"><span class="t-ic ic-salmon">{{icon "alert"}}</span><span class="t-txt">Malware Scan<small>Scan &amp; quarantine files</small></span></a>
      <a class="tool" href="/site?domain={{.Site.Domain}}&tab=backups"><span class="t-ic ic-teal">{{icon "archive"}}</span><span class="t-txt">Backup &amp; Restore<small>Site &amp; database backups</small></span></a>
    </div>
  </details>

  <div class="grid-2">
    <div class="card">
      <h3>Applications</h3>
      {{if .WPOnSite}}
        <div class="app-row">
          <div class="app-icon" style="background:linear-gradient(135deg,#21759b,#4a8bb5)">W</div>
          <div class="app-meta">
            <strong>WordPress</strong>{{if .WPOnSite.Version}} <span class="badge">{{.WPOnSite.Version}}</span>{{end}}
            <div class="muted mono" style="font-size:11.5px;margin-top:2px">{{.WPOnSite.Path}}</div>
          </div>
          <a class="btn mini" href="/wordpress?manage={{.Site.Domain}}">Manage</a>
        </div>
      {{end}}
      {{if .LaravelOnSite}}
        <div class="app-row">
          <div class="app-icon" style="background:linear-gradient(135deg,#ef3b2d,#b91c1c)">L</div>
          <div class="app-meta">
            <strong>Laravel</strong>{{if .LaravelOnSite.Version}} <span class="badge">{{.LaravelOnSite.Version}}</span>{{end}}
            <div class="muted mono" style="font-size:11.5px;margin-top:2px">{{.LaravelOnSite.Path}}</div>
          </div>
          <a class="btn mini" href="/files?path={{.LaravelOnSite.Path}}">Files</a>
        </div>
      {{end}}
      {{if and (not .WPOnSite) (not .LaravelOnSite)}}
        <p class="muted" style="margin:0">No application detected. Install WordPress from the <a href="/site?domain={{.Site.Domain}}&tab=wordpress" style="color:#2563eb;font-weight:700">WordPress tab</a>, scaffold Laravel from <a href="/sites/add" style="color:#2563eb;font-weight:700">Add website</a>, or upload your own files into <span class="mono">{{.Site.Root}}</span>.</p>
      {{end}}
    </div>
    <div class="card glance-card">
      <h3>At a glance</h3>
      <table class="flat">
        <tbody>
          <tr><td>Web server</td><td><span class="badge info">Nginx</span></td></tr>
          <tr><td>PHP version</td><td><span class="badge">{{.Site.PHPVersion}}</span></td></tr>
          <tr><td>SSL</td><td>{{if .Site.SSL}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge bad">off</span>{{end}}</td></tr>
          <tr><td>FastCGI cache</td><td>{{if .Site.Cache}}<span class="badge ok">on</span>{{else}}<span class="badge">off</span>{{end}}</td></tr>
          <tr><td>Document root</td><td class="mono" style="font-size:11.5px">{{.Site.Root}}</td></tr>
          <tr><td>Host</td><td>{{.ServerHostname}}</td></tr>
        </tbody>
      </table>
    </div>
  </div>

  <div class="card">
    <h3>Site controls</h3>
    <div class="actions">
      <form method="post" action="/site-action" style="display:inline"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        {{if .Site.Enabled}}<button class="btn" name="action" value="disable">{{icon "power"}} Disable</button>
        {{else}}<button class="btn primary" name="action" value="enable">{{icon "power"}} Enable</button>{{end}}
      </form>
      <form method="post" action="/site-action" style="display:inline"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn" name="action" value="permissions">{{icon "shield"}} Fix permissions</button>
      </form>
      <form method="post" action="/site-action" data-confirm="Permanently delete this site, its document root, and Nginx vhost?" style="display:inline">
        <input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn danger" name="action" value="delete">{{icon "trash"}} Delete site</button>
      </form>
    </div>
  </div>
{{end}}

{{if eq .Tab "cache"}}
  <div class="card">
    <h3>FastCGI page cache</h3>
    <p class="muted">Nginx caches whole PHP responses for anonymous traffic so cache hits never invoke PHP. This is the local-process equivalent of Varnish — same outcome at zero extra daemons.</p>
    <div class="actions" style="margin-top:8px">
      <form method="post" action="/site-action" style="display:inline"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        {{if .Site.Cache}}<button class="btn" name="action" value="cache-off">{{icon "x"}} Turn off</button>
        {{else}}<button class="btn primary" name="action" value="cache-on">{{icon "check"}} Turn on</button>{{end}}
      </form>
      <form method="post" action="/site-nginx" data-confirm="Purge the FastCGI cache (all sites) and reload Nginx?" style="display:inline">
        <input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn" name="action" value="flush">{{icon "refresh"}} Flush page cache</button>
      </form>
      <span class="muted" style="font-size:12px;align-self:center">Cache files live at <span class="mono">{{.FastCGICacheDir}}</span></span>
    </div>
  </div>

  <div class="card">
    <h3>Redis object cache</h3>
    {{if .RedisStats.Active}}
      <p class="muted">Redis is running on 127.0.0.1:6379. Plug it into WordPress with the <span class="mono">redis-cache</span> plugin, or call it directly via <span class="mono">phpredis</span> in your app.</p>
      <div class="grid" style="margin-top:10px">
        <div class="stat"><div class="label">{{icon "cpu"}} Memory</div><div class="val">{{.RedisStats.UsedMemory}}</div><div class="sub">peak {{.RedisStats.PeakMemory}}</div></div>
        <div class="stat"><div class="label">{{icon "box"}} Keys</div><div class="val">{{.RedisStats.TotalKeys}}</div><div class="sub">db0</div></div>
        <div class="stat"><div class="label">{{icon "check"}} Hit rate</div><div class="val">{{.RedisStats.HitRate}}</div><div class="sub">since boot</div></div>
      </div>
      <div class="actions" style="margin-top:10px">
        <form method="post" action="/redis" data-confirm="Flush ALL Redis keys?" style="display:inline">
          <button class="btn danger" name="action" value="flush">{{icon "trash"}} Flush Redis</button>
        </form>
        <a class="btn" href="/redis">{{icon "settings"}} Full Redis page</a>
      </div>
    {{else}}
      <div class="card empty" style="margin:0">
        <div class="empty-ic">{{icon "activity"}}</div>
        <div>
          <h3 style="margin:0 0 4px;color:var(--ink)">Redis is not running</h3>
          <p class="muted" style="margin:0 0 10px">Start it from the Redis page — first-time use auto-installs the apt package.</p>
          <a class="btn primary" href="/redis">{{icon "play"}} Open Redis page</a>
        </div>
      </div>
    {{end}}
  </div>
{{end}}

{{if eq .Tab "logs"}}{{template "sitelogs" .}}{{end}}

{{if eq .Tab "usage"}}
  {{template "graphs" (dict "Domain" .Site.Domain)}}
  <p class="muted">Sites share the server's PHP workers, so processor and memory use can only be measured for the whole server. See <a href="/monitoring" style="color:var(--link)">Monitoring</a>.</p>
{{end}}

{{if eq .Tab "analytics"}}
  <div class="toolbar">
    <div class="muted">{{.Analytics.Window}} · parsed from <span class="mono">/var/log/nginx/{{.Site.Domain}}.access.log</span></div>
    <a class="btn" href="/site?domain={{.Site.Domain}}&tab=analytics">{{icon "refresh"}} Refresh</a>
  </div>
  {{if not .Analytics.HasLog}}
    <div class="card empty">
      <div class="empty-ic">{{icon "activity"}}</div>
      <div>
        <h3 style="margin:0 0 4px;color:var(--ink)">No log file yet</h3>
        <p class="muted" style="margin:0">Per-site access logs land at <span class="mono">/var/log/nginx/{{.Site.Domain}}.access.log</span> once the vhost is rewritten. If you just upgraded the panel, toggle the site Disable + Enable from Overview (or any cache/PHP action) to regenerate the vhost — the log file will appear on the next request.</p>
      </div>
    </div>
  {{else}}
    <div class="card">
      <div class="an-headline">
        <div class="item"><div class="label">Total hits</div><div class="val">{{.Analytics.TotalHits}}</div></div>
        <div class="item"><div class="label">Unique IPs</div><div class="val">{{.Analytics.UniqueHits}}</div></div>
        <div class="item"><div class="label">Bandwidth</div><div class="val">{{.Analytics.HumanBytes}}</div></div>
      </div>
      <svg class="an-chart" viewBox="0 0 700 260" preserveAspectRatio="none">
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
        <thead><tr><th>Date</th><th>Hits</th><th>Unique IPs</th><th>Bandwidth</th></tr></thead>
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

{{if eq .Tab "domains"}}
  <div class="card">
    <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">
      <h3 style="margin:0">{{icon "globe"}} {{.Site.Domain}}</h3>
      <span class="badge ok">primary</span>
      <span class="muted mono" style="font-size:11.5px">www.{{.Site.Domain}} is included automatically</span>
    </div>
  </div>

  <div class="card">
    <h3>Aliases</h3>
    <p class="muted">Extra hostnames that serve the same content as the primary. Added to <span class="mono">server_name</span> on every panel-managed vhost — no separate docroot, no separate SSL. For a different docroot, add a new site instead (subdomain or addon).</p>
    {{if .Aliases}}
      <div style="margin-top:8px">
        {{range .Aliases}}
        <div class="alias-row">
          <span class="mono">{{.}}</span>
          <form method="post" action="/site-action" data-confirm="Remove alias {{.}} from {{$.Site.Domain}}?" style="display:inline">
            <input type="hidden" name="domain" value="{{$.Site.Domain}}">
            <input type="hidden" name="alias" value="{{.}}">
            <button class="btn mini danger" name="action" value="alias-remove">{{icon "x"}} Remove</button>
          </form>
        </div>
        {{end}}
      </div>
    {{else}}
      <p class="muted" style="margin:6px 0 0">No aliases yet.</p>
    {{end}}
    <hr class="sep">
    <form method="post" action="/site-action">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <div class="row">
        <div class="field"><label>Add alias hostname</label><input class="input mono" name="alias" placeholder="example.org" required pattern="^[a-zA-Z0-9][a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$"></div>
        <button class="btn primary" name="action" value="alias-add" style="align-self:flex-end">{{icon "plus"}} Add alias</button>
      </div>
    </form>
    <p class="muted" style="font-size:12px;margin:8px 0 0">After adding an alias, point its DNS A record at this server and for HTTPS, click <b>Install SSL</b> again on the SSL tab. The new certificate covers the alias too.</p>
  </div>

  <div class="card">
    <h3>Subdomain / Addon domain</h3>
    <p class="muted">Subdomains and addon domains each need their own document root, so the panel treats them as new sites. Open <a href="/sites/add" style="color:#2563eb;font-weight:700">Add website</a> and use a hostname like <span class="mono">blog.{{.Site.Domain}}</span> (subdomain) or any unrelated domain (addon). DNS still needs to point at this box.</p>
    <a class="btn" href="/sites/add">{{icon "plus"}} Open Add website</a>
  </div>
{{end}}

{{if eq .Tab "nginx"}}
  <div class="toolbar">
    <div class="muted">Drop in custom Nginx directives (rewrite rules, location blocks, headers) so they survive every panel-driven vhost rewrite.</div>
    <form method="post" action="/site-nginx" style="display:inline">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <button class="btn" name="action" value="flush" data-confirm="Purge the shared FastCGI cache and reload Nginx?">{{icon "refresh"}} Flush cache</button>
    </form>
  </div>
  <div class="card">
    <h3>{{icon "layers"}} Web server backend</h3>
    <p class="muted">Nginx always fronts this site (TLS, FastCGI cache, the panel proxy). You can optionally hand PHP and <span class="mono">.htaccess</span> to a private Apache backend for apps that depend on Apache rewrite rules.</p>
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
          <button class="btn" name="action" value="backend-apache" data-confirm="Serve {{.Site.Domain}} through the Apache backend? Requires Apache installed from Services & Packages.">{{icon "layers"}} Switch to Apache (.htaccess)</button>
        </form>
      {{end}}
    </div>
    <p class="muted" style="font-size:12px;margin-top:8px">Apache must be installed from <a href="/services" style="color:#2563eb;font-weight:700">Services &amp; Packages</a> first. It listens privately on <span class="mono">127.0.0.1:8080</span> and never touches ports 80/443.</p>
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
    <p class="muted" style="margin:0 0 10px">Shows the actual <span class="mono">/etc/nginx/sites-available/{{.Site.Domain}}</span> hostQ generated, including your custom config + the phpMyAdmin snippet + the SSL block.</p>
    <pre class="mono" style="background:var(--surface-2);color:var(--ink);padding:14px;border-radius:8px;font-size:12px;line-height:1.55;overflow:auto;max-height:340px;border:1px solid var(--card-line);white-space:pre">{{.NginxVhost}}</pre>
  </div>
  {{end}}
{{end}}

{{if eq .Tab "security"}}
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
              <form method="post" action="/security" style="display:inline" data-confirm="Quarantine this file? It will be moved to /var/backups/hostq/quarantine/{{$.Site.Domain}}/...">
                <input type="hidden" name="domain" value="{{$.Site.Domain}}">
                <input type="hidden" name="abs" value="{{.AbsPath}}">
                <button class="btn mini" name="action" value="quarantine">{{icon "archive"}} Quarantine</button>
              </form>
              <form method="post" action="/security" style="display:inline" data-confirm="Permanently delete this file?">
                <input type="hidden" name="domain" value="{{$.Site.Domain}}">
                <input type="hidden" name="abs" value="{{.AbsPath}}">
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
        <p class="muted" style="margin:0">The scanner walks every PHP / HTML / JS / .htaccess file under <span class="mono">{{.Site.Root}}</span> and checks them against a curated set of malware patterns (known webshells, eval-decode, RCE callbacks, hidden iframes, PHP in uploads, etc.).</p>
        <p class="muted" style="margin:6px 0 0">Findings can be <strong>quarantined</strong> (moved to <span class="mono">/var/backups/hostq/quarantine/{{.Site.Domain}}/&lt;timestamp&gt;/</span>) or deleted from this page.</p>
      </div>
    </div>
  {{end}}
{{end}}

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
      {{if .AttachableDBs}}<button class="btn" onclick="openModal('m-attachdb')">{{icon "plus"}} Attach existing</button>{{end}}
      <button class="btn primary" onclick="openModal('m-newdb')">{{icon "plus"}} New database</button>
    </div>
  </div>

  {{range .Databases}}
  <div class="card db-card">
    <div class="db-head">
      <div class="db-title">{{icon "database"}} <span class="mono">{{.Name}}</span></div>
      <div class="actions">
        <a class="btn mini" href="/pma-login?domain={{$.Site.Domain}}&db={{.Name}}&user={{.Name}}" target="_blank">{{icon "terminal"}} Open in phpMyAdmin</a>
        <button class="btn mini" onclick="openAddUser('{{.Name}}')">{{icon "plus"}} Add user</button>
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
            <button class="btn mini" onclick="openResetUser('{{.Login}}')">{{icon "key"}} Reset password</button>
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
      <div><h3 style="margin:0 0 4px;color:#0b1220">No databases yet</h3><p class="muted" style="margin:0">Click <strong>New database</strong> above. The suffix becomes part of the name, e.g. <span class="mono">{{.DBPrefix}}_main</span>.</p></div>
    </div>
  {{end}}

  <!-- modals -->
  <div class="modal-bg" id="m-newdb"><div class="modal" style="max-width:560px">
    <h3>{{icon "plus"}} New database</h3>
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
      <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-newdb')">Cancel</button><button class="btn primary" name="action" value="create">{{icon "check"}} Create</button></div>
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
      <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-attachdb')">Cancel</button><button class="btn primary" name="action" value="attach">{{icon "check"}} Attach</button></div>
    </form>
  </div></div>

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
      <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-adduser')">Cancel</button><button class="btn primary" name="action" value="user-create">{{icon "check"}} Add user</button></div>
    </form>
  </div></div>

  <div class="modal-bg" id="m-resetuser"><div class="modal">
    <h3>{{icon "key"}} Reset password</h3>
    <p class="muted">Sets a new password for user <span class="mono" id="ru-user-label"></span>.</p>
    <form method="post" action="/databases">
      <input type="hidden" name="site" value="{{.Site.Domain}}">
      <input type="hidden" name="user" id="ru-user">
      <div class="field"><label>New password (8+ chars)</label><input class="input mono" name="password" type="text" minlength="8" required></div>
      <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-resetuser')">Cancel</button><button class="btn primary" name="action" value="user-password">{{icon "check"}} Reset</button></div>
    </form>
  </div></div>

  <script>
  function openAddUser(db){ document.getElementById('mu-db').textContent=db; document.getElementById('mu-target').value=db; openModal('m-adduser'); }
  function openResetUser(u){ document.getElementById('ru-user-label').textContent=u; document.getElementById('ru-user').value=u; openModal('m-resetuser'); }
  </script>
{{end}}

{{if eq .Tab "wordpress"}}
  {{if .WPManage}}
    <div class="card">
      <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px">
        <div><h2 style="margin:0">{{icon "wordpress"}} WordPress detected</h2><p class="muted mono" style="margin:4px 0 0">{{.WPManage.Path}} · WP {{if .WPManage.Version}}{{.WPManage.Version}}{{else}}unknown{{end}} · {{.WPManage.SiteURL}}</p></div>
        <a class="btn primary" href="/wordpress?manage={{.Site.Domain}}">{{icon "settings"}} Full WordPress manager →</a>
      </div>
    </div>
    <div class="grid-2">
      <div class="card">
        <h3>{{icon "refresh"}} Quick: update core</h3>
        <form method="post" action="/wordpress"><input type="hidden" name="domain" value="{{.Site.Domain}}">
          <button class="btn primary" name="action" value="update-core">Update WordPress</button>
        </form>
      </div>
      <div class="card">
        <h3>{{icon "activity"}} Quick: flush cache</h3>
        <form method="post" action="/wordpress"><input type="hidden" name="domain" value="{{.Site.Domain}}">
          <button class="btn" name="action" value="flush-cache">Flush cache + rewrites</button>
        </form>
      </div>
    </div>
    <div class="card">
      <h3>{{icon "users"}} Users</h3>
      <table><thead><tr><th>ID</th><th>Login</th><th>Email</th><th>Roles</th></tr></thead><tbody>
        {{range .WPUsers}}<tr><td class="mono">{{.ID}}</td><td><strong>{{.Login}}</strong></td><td class="muted">{{.Email}}</td><td><span class="badge">{{.Roles}}</span></td></tr>
        {{else}}<tr><td colspan="4" class="muted">No users returned.</td></tr>{{end}}
      </tbody></table>
      <p class="muted" style="margin-top:10px">For per-user password resets, URL changes, and delete — open the <a href="/wordpress?manage={{.Site.Domain}}" style="color:#2563eb;font-weight:700">full manager</a>.</p>
    </div>

    <div class="card">
      <div class="toolbar" style="margin:0">
        <div>
          <h3 style="margin:0">{{icon "shield"}} Malfix — file integrity & repair</h3>
          <p class="muted" style="margin:4px 0 0">Verifies WordPress core, plugins, and themes against the official WordPress.org checksums. Reinstall any altered files in place.</p>
        </div>
        <form method="post" action="/malfix" style="display:inline"><input type="hidden" name="domain" value="{{.Site.Domain}}">
          <button class="btn primary" name="action" value="scan">{{icon "refresh"}} Run integrity scan</button>
        </form>
      </div>
      {{if .Malfix}}
        <hr class="sep">
        <div class="muted" style="margin-bottom:10px">Last scan {{.Malfix.When}} · {{.Malfix.Took}} · <strong>{{.Malfix.Summary}}</strong></div>
        {{if and .Malfix.CoreOK (eq (len .Malfix.PluginsFailed) 0) (eq (len .Malfix.ThemesFailed) 0)}}
          <div class="card empty" style="margin:0">
            <div class="empty-ic">{{icon "check"}}</div>
            <div><h3 style="margin:0 0 4px;color:var(--ink)">Clean install</h3><p class="muted" style="margin:0">Every core, plugin and theme file matches its WordPress.org checksum.</p></div>
          </div>
        {{else}}
          {{if or (not .Malfix.CoreOK) (gt (len .Malfix.CoreFailed) 0)}}
          <div class="db-card" style="border:1px solid var(--card-line);border-radius:10px;padding:14px 16px;margin-bottom:10px">
            <div class="db-head" style="margin-bottom:8px">
              <div class="db-title"><span class="badge bad">{{icon "alert"}} core altered</span> <span class="mono" style="font-weight:700">{{len .Malfix.CoreFailed}} file(s)</span></div>
              <form method="post" action="/malfix" data-confirm="Re-download WordPress core and overwrite altered files? wp-content (themes/plugins/uploads) and wp-config.php are kept."><input type="hidden" name="domain" value="{{.Site.Domain}}">
                <button class="btn mini primary" name="action" value="repair-core">{{icon "refresh"}} Repair core</button>
              </form>
            </div>
            {{if .Malfix.CoreFailed}}<ul class="mono" style="margin:0;padding-left:18px;font-size:12px;color:var(--ink-muted)">
              {{range .Malfix.CoreFailed}}<li>{{.}}</li>{{end}}
            </ul>{{end}}
          </div>
          {{end}}
          {{range $slug, $files := .Malfix.PluginsFailed}}
          <div class="db-card" style="border:1px solid var(--card-line);border-radius:10px;padding:14px 16px;margin-bottom:10px">
            <div class="db-head" style="margin-bottom:8px">
              <div class="db-title"><span class="badge bad">{{icon "alert"}} plugin altered</span> <span class="mono" style="font-weight:700">{{$slug}}</span> <span class="muted">— {{len $files}} file(s)</span></div>
              <form method="post" action="/malfix" data-confirm="Re-download plugin {{$slug}} from WordPress.org and overwrite altered files?"><input type="hidden" name="domain" value="{{$.Site.Domain}}"><input type="hidden" name="slug" value="{{$slug}}">
                <button class="btn mini primary" name="action" value="repair-plugin">{{icon "refresh"}} Repair plugin</button>
              </form>
            </div>
            <ul class="mono" style="margin:0;padding-left:18px;font-size:12px;color:var(--ink-muted)">
              {{range $files}}<li>{{.}}</li>{{end}}
            </ul>
          </div>
          {{end}}
          {{range $slug, $files := .Malfix.ThemesFailed}}
          <div class="db-card" style="border:1px solid var(--card-line);border-radius:10px;padding:14px 16px;margin-bottom:10px">
            <div class="db-head" style="margin-bottom:8px">
              <div class="db-title"><span class="badge bad">{{icon "alert"}} theme altered</span> <span class="mono" style="font-weight:700">{{$slug}}</span> <span class="muted">— {{len $files}} file(s)</span></div>
              <form method="post" action="/malfix" data-confirm="Re-download theme {{$slug}} from WordPress.org and overwrite altered files?"><input type="hidden" name="domain" value="{{$.Site.Domain}}"><input type="hidden" name="slug" value="{{$slug}}">
                <button class="btn mini primary" name="action" value="repair-theme">{{icon "refresh"}} Repair theme</button>
              </form>
            </div>
            <ul class="mono" style="margin:0;padding-left:18px;font-size:12px;color:var(--ink-muted)">
              {{range $files}}<li>{{.}}</li>{{end}}
            </ul>
          </div>
          {{end}}
          <form method="post" action="/malfix" data-confirm="Repair core + every altered plugin + every altered theme? Custom (non-WP.org) plugins and themes will be skipped silently — only those known to the WordPress.org repository can be re-downloaded."><input type="hidden" name="domain" value="{{.Site.Domain}}">
            <button class="btn primary" name="action" value="repair-all">{{icon "shield"}} Repair everything</button>
          </form>
        {{end}}
      {{else}}
        <hr class="sep">
        <p class="muted" style="margin:0">No integrity scan yet. The scan runs <span class="mono">wp core verify-checksums</span>, <span class="mono">wp plugin verify-checksums --all</span>, and <span class="mono">wp theme verify-checksums --all</span> and lists every file that no longer matches its published hash.</p>
        <p class="muted" style="margin:6px 0 0">Repair re-downloads the affected component from WordPress.org with <span class="mono">--force</span>. Your <span class="mono">wp-config.php</span>, <span class="mono">wp-content/uploads/</span>, and any non-WP.org code is kept untouched.</p>
      {{end}}
    </div>
  {{else}}
    <div class="card">
      <h3>Install WordPress on {{.Site.Domain}}</h3>
      <form method="post" action="/wordpress">
        <input type="hidden" name="action" value="install">
        <div class="row">
          <div class="field"><label>Domain</label><input class="input" name="domain" value="{{.Site.Domain}}" required readonly></div>
          <div class="field"><label>Site title</label><input class="input" name="title" required></div>
        </div>
        <div class="row">
          <div class="field"><label>Admin username</label><input class="input" name="admin_user" required></div>
          <div class="field"><label>Admin password</label><input class="input" name="admin_pass" type="text" required></div>
          <div class="field"><label>Admin email</label><input class="input" name="admin_email" type="email" required></div>
        </div>
        <button class="btn primary">{{icon "plus"}} Install WordPress</button>
        <p class="muted" style="margin-top:8px">Creates the DB, downloads WP core, runs <span class="mono">wp config create</span> + <span class="mono">wp core install</span>, fixes file ownership.</p>
      </form>
    </div>
  {{end}}
{{end}}

{{if eq .Tab "ssl"}}
  {{template "sslpanel" (dict "Domain" .Site.Domain "From" .Site.Domain "Result" .SSLResult "NeedEmail" .NeedEmail "Certificates" .Certificates)}}
{{end}}

{{if eq .Tab "php"}}
  <div class="grid">
    {{range .PHP}}<div class="stat">
      <div class="label">{{icon "cpu"}} PHP {{.Version}}</div>
      <div class="val">{{if eq .Status "active"}}<span class="ok">active</span>{{else}}<span class="bad">{{.Status}}</span>{{end}}</div>
      <div class="sub mono">{{.Service}}</div>
    </div>{{end}}
  </div>
  <div class="card">
    <h3>Switch PHP for {{.Site.Domain}}</h3>
    <form method="post" action="/php" data-busy="Switching PHP…">
      <input type="hidden" name="from" value="site">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <div class="row">
        <select class="input" name="version">
          <option {{if eq .Site.PHPVersion "8.4"}}selected{{end}}>8.4</option>
          <option {{if eq .Site.PHPVersion "8.3"}}selected{{end}}>8.3</option>
          <option {{if eq .Site.PHPVersion "8.2"}}selected{{end}}>8.2</option>
          <option {{if eq .Site.PHPVersion "8.5"}}selected{{end}}>8.5</option>
        </select>
        <button class="btn primary">{{icon "refresh"}} Apply (rewrites vhost, preserves SSL)</button>
      </div>
      <p class="muted" style="margin-top:8px">Currently using <strong>PHP {{.Site.PHPVersion}}</strong>. The vhost is rewritten and nginx reloaded.</p>
    </form>
  </div>

  <div class="card">
    <div class="toolbar" style="margin:0">
      <div>
        <h3 style="margin:0">PHP {{.Site.PHPVersion}} extensions</h3>
        <p class="muted" style="margin:4px 0 0">Tick what you want enabled, untick what you don't, then click <strong>Apply changes</strong>. Missing packages are installed via apt and enabled in one step. PHP-FPM is reloaded at the end.</p>
      </div>
      <span class="badge warn" title="PHP modules live per PHP version, not per site">{{icon "alert"}} affects every site on PHP {{.Site.PHPVersion}}</span>
    </div>
    <hr class="sep">
    <form method="post" action="/site-php-ext">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <table>
        <thead><tr><th style="width:38px"><input type="checkbox" id="extAll" onchange="document.querySelectorAll('.extbox').forEach(function(c){c.checked=this.checked}.bind(this))"></th><th>Extension</th><th>Status</th><th>Apt package</th><th class="right-col"></th></tr></thead>
        <tbody>
          {{range .PHPExtensions}}<tr>
            <td><input type="checkbox" class="extbox" name="ext_{{.Name}}" {{if .Enabled}}checked{{end}}></td>
            <td><strong class="mono">{{.Name}}</strong>{{if .Common}} <span class="badge info" style="margin-left:6px">common</span>{{end}}</td>
            <td>
              {{if .Loaded}}<span class="badge ok">{{icon "check"}} loaded</span>
              {{else if .Enabled}}<span class="badge ok">{{icon "check"}} enabled</span>
              {{else if .Installed}}<span class="badge">installed · disabled</span>
              {{else}}<span class="badge">not installed</span>{{end}}
            </td>
            <td class="mono muted" style="font-size:11.5px">{{.Apt}}</td>
            <td class="right-col">
              {{if .Installed}}<form method="post" action="/site-php-ext" data-confirm="Uninstall {{.Apt}}? Other sites on PHP {{$.Site.PHPVersion}} will lose this extension too." style="display:inline">
                <input type="hidden" name="domain" value="{{$.Site.Domain}}">
                <input type="hidden" name="ext" value="{{.Name}}">
                <button class="btn mini danger" name="action" value="uninstall">{{icon "trash"}}</button>
              </form>{{end}}
            </td>
          </tr>{{else}}<tr><td colspan="5" class="muted">No extensions reported for PHP {{$.Site.PHPVersion}}. Is the FPM package installed?</td></tr>{{end}}
        </tbody>
      </table>
      <div style="margin-top:12px;display:flex;gap:8px;align-items:center">
        <button class="btn primary" name="action" value="apply">{{icon "check"}} Apply changes</button>
        <span class="muted" style="font-size:12px">Reloads php{{.Site.PHPVersion}}-fpm when done.</span>
      </div>
    </form>
  </div>

  <div class="card">
    <div class="toolbar" style="margin:0">
      <div>
        <h3 style="margin:0">PHP overrides for {{.Site.Domain}}</h3>
        <p class="muted" style="margin:4px 0 0">Per-site values injected via <span class="mono">fastcgi_param PHP_VALUE</span> in the site's nginx vhost. The system-wide <span class="mono">php.ini</span> is not touched. Other sites on PHP {{.Site.PHPVersion}} keep their own settings.</p>
      </div>
      <div class="tabs" style="margin:0;padding:4px">
        <a id="phpModeManaged" class="active" onclick="phpSetMode('managed');return false" href="#">Managed</a>
        <a id="phpModeFull" onclick="phpSetMode('full');return false" href="#">Full INI</a>
      </div>
    </div>
    <hr class="sep">

    <form method="post" action="/site-action" id="phpManagedForm">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <table>
        <thead><tr><th style="width:30%">Setting</th><th>Value</th><th class="muted" style="width:42%">Hint</th></tr></thead>
        <tbody>
          {{$vals := .PHPIniValues}}
          {{range .PHPManagedKeys}}<tr>
            <td><strong class="mono">{{.Key}}</strong><div class="muted" style="font-size:11px;margin-top:2px">{{.Label}}</div></td>
            <td><input class="input mono" name="php_{{.Key}}" value="{{index $vals .Key}}" placeholder="(default)"></td>
            <td class="muted" style="font-size:11.5px">{{.Hint}}</td>
          </tr>{{end}}
        </tbody>
      </table>
      <div style="margin-top:12px;display:flex;gap:8px;align-items:center">
        <button class="btn primary" name="action" value="php-save-managed">{{icon "check"}} Save overrides</button>
        <span class="muted" style="font-size:12px">Leave a field blank to drop the override and inherit PHP's default. Nginx is reloaded after save.</span>
      </div>
    </form>

    <form method="post" action="/site-action" id="phpFullForm" style="display:none">
      <input type="hidden" name="domain" value="{{.Site.Domain}}">
      <p class="muted" style="margin:0 0 8px">Raw INI body. One <span class="mono">setting=value</span> per line. Comments start with <span class="mono">;</span> or <span class="mono">#</span>. Saved to <span class="mono">/etc/hostq/sites/{{.Site.Domain}}.php.ini</span>; the managed form above will reflect any keys it knows about after reload.</p>
      <textarea class="input mono" name="ini" rows="14" spellcheck="false" placeholder="memory_limit=512M
upload_max_filesize=128M
post_max_size=128M
max_execution_time=600
date.timezone=UTC
display_errors=Off
">{{.PHPIniRaw}}</textarea>
      <div style="margin-top:12px;display:flex;gap:8px;align-items:center">
        <button class="btn primary" name="action" value="php-save-full">{{icon "check"}} Save raw INI</button>
        <span class="muted" style="font-size:12px">Empty content removes the override file and reverts to PHP defaults.</span>
      </div>
    </form>

    <script>
    (function(){
      window.phpSetMode = function(mode){
        var managed = document.getElementById('phpManagedForm');
        var full    = document.getElementById('phpFullForm');
        var mTab    = document.getElementById('phpModeManaged');
        var fTab    = document.getElementById('phpModeFull');
        if(mode === 'full'){
          managed.style.display = 'none'; full.style.display = '';
          mTab.classList.remove('active'); fTab.classList.add('active');
        } else {
          managed.style.display = ''; full.style.display = 'none';
          mTab.classList.add('active'); fTab.classList.remove('active');
        }
      };
    })();
    </script>
  </div>
{{end}}

{{if eq .Tab "backups"}}
  <div class="grid-2">
    <div class="card">
      <h2>{{icon "archive"}} Manual backup</h2>
      <p class="muted">Creates a zip with site files and database.sql when a site database exists.</p>
      <form method="post" action="/backups"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        <button class="btn primary" name="action" value="create">{{icon "plus"}} Create backup now</button>
      </form>
    </div>
    <div class="card">
      <h2>{{icon "clock"}} Automatic backup</h2>
      <form method="post" action="/backups"><input type="hidden" name="domain" value="{{.Site.Domain}}">
        <div class="row">
          <div class="field"><label>Frequency</label><select class="input" name="frequency"><option value="daily">daily</option><option value="weekly">weekly</option><option value="monthly">monthly</option></select></div>
          <div class="field"><label>Hour</label><input class="input" name="hour" value="{{.Policy.Hour}}"></div>
        </div>
        <div class="row">
          <div class="field"><label>Keep</label><input class="input" name="keep" value="{{.Policy.Keep}}"></div>
          <div class="field"><label>Max load</label><input class="input" name="max_load" value="{{.Policy.MaxLoad}}"></div>
        </div>
        <button class="btn primary" name="action" value="policy">{{icon "check"}} Save policy</button>
      </form>
    </div>
  </div>
  <div class="card" style="padding:0">
    <table>
      <thead><tr><th>Backup</th><th>Created</th><th>Size</th><th class="right-col">Actions</th></tr></thead>
      <tbody>
        {{range .Backups}}<tr>
          <td class="mono">{{.Name}}</td><td>{{.Created}}</td><td>{{.Size}}</td>
          <td class="right-col"><div class="actions" style="justify-content:flex-end">
            <a class="btn mini primary" href="/backups?site={{.Domain}}&download={{.Name}}">{{icon "download"}}</a>
            <form method="post" action="/backups" data-confirm="Restore full site?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><input type="hidden" name="mode" value="full"><button class="btn mini" name="action" value="restore">Full</button></form>
            <form method="post" action="/backups" data-confirm="Permanently delete?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini danger" name="action" value="delete">{{icon "trash"}}</button></form>
          </div></td>
        </tr>{{else}}<tr><td colspan="4" class="muted">No backups yet.</td></tr>{{end}}
      </tbody>
    </table>
  </div>
{{end}}
{{end}}

{{define "backups"}}
<div class="page-head">
  <div><h1>Backup &amp; Restore</h1><p>{{.Site.Domain}} — website files plus its database. Kept on this server{{with .Dest}} and copied to <b>{{.Name}}</b>{{end}}.</p></div>
  <div class="actions">
    <a class="btn" href="/site?domain={{.Site.Domain}}">Back to website</a>
    <form method="post"><input type="hidden" name="domain" value="{{.Site.Domain}}"><button class="btn primary" name="action" value="create">{{icon "plus"}} Back up now</button></form>
  </div>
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
      {{if not .Dests}}<p class="muted" style="margin:0 0 10px">No off-site storage yet. <a href="/backup-storage" style="color:var(--link)">Add Amazon S3, Cloudflare R2, Google Drive or OneDrive</a> so a lost server doesn't take its backups with it.</p>{{end}}
      <button class="btn primary" name="action" value="policy">{{icon "check"}} Save</button>
    </form>
  </div>
</div>

<div class="pk-box">
  <div class="pk-box-h">On this server <span class="muted mono" style="font-weight:400;font-size:11.5px">/var/backups/hostq/sites/{{.Site.Domain}}</span></div>
  <table style="border:none;border-radius:0">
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
          <form method="post" data-confirm="Permanently delete this backup from the server?"><input type="hidden" name="domain" value="{{.Domain}}"><input type="hidden" name="name" value="{{.Name}}"><button class="btn mini danger" name="action" value="delete" title="Delete">{{icon "trash"}}</button></form>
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
  <table style="border:none;border-radius:0">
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
<div class="page-head">
  <div><h1>{{icon "wordpress"}} WordPress</h1><p>Install and manage WordPress sites via WP-CLI.</p></div>
  <span class="badge info">WP-CLI</span>
</div>
{{if .Output}}<pre class="mono">{{.Output}}</pre>{{end}}

{{if .Manage}}
<div class="card">
  <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;margin-bottom:8px">
    <div>
      <h2 style="margin:0">{{icon "wordpress"}} Manage {{.Manage.Domain}}</h2>
      <p class="muted mono" style="margin:4px 0 0">{{.Manage.Path}} · WP {{if .Manage.Version}}{{.Manage.Version}}{{else}}unknown{{end}} · {{.Manage.SiteURL}}</p>
    </div>
    <a class="btn" href="/wordpress">{{icon "chevronUp"}} Back to list</a>
  </div>
</div>
<div class="grid-2">
  <div class="card">
    <h3>{{icon "refresh"}} Update core</h3>
    <p class="muted">Run <span class="mono">wp core update</span> + <span class="mono">update-db</span>.</p>
    <form method="post"><input type="hidden" name="domain" value="{{.Manage.Domain}}">
      <button class="btn primary" name="action" value="update-core">{{icon "refresh"}} Update WordPress</button>
    </form>
  </div>
  <div class="card">
    <h3>{{icon "activity"}} Flush cache & rewrite rules</h3>
    <p class="muted">Run <span class="mono">wp cache flush</span> + <span class="mono">rewrite flush</span>.</p>
    <form method="post"><input type="hidden" name="domain" value="{{.Manage.Domain}}">
      <button class="btn" name="action" value="flush-cache">{{icon "refresh"}} Flush cache</button>
    </form>
  </div>
  <div class="card">
    <h3>{{icon "key"}} Reset user password</h3>
    <form method="post"><input type="hidden" name="domain" value="{{.Manage.Domain}}">
      <div class="field"><label>WordPress username</label><input class="input" name="user" placeholder="admin" required></div>
      <div class="field"><label>New password (8+ characters)</label><input class="input" name="password" type="text" minlength="8" required></div>
      <button class="btn primary" name="action" value="reset-pass">{{icon "key"}} Reset password</button>
    </form>
  </div>
  <div class="card">
    <h3>{{icon "globe"}} Change site URL</h3>
    <p class="muted">Updates <span class="mono">siteurl</span> + <span class="mono">home</span> and search-replaces the old URL across the DB.</p>
    <form method="post"><input type="hidden" name="domain" value="{{.Manage.Domain}}">
      <div class="field"><label>New URL</label><input class="input" name="url" placeholder="https://{{.Manage.Domain}}" value="{{.Manage.SiteURL}}" required></div>
      <button class="btn" name="action" value="change-url">{{icon "check"}} Apply new URL</button>
    </form>
  </div>
</div>
<div class="card">
  <h3>{{icon "users"}} Users</h3>
  <table>
    <thead><tr><th>ID</th><th>Login</th><th>Email</th><th>Roles</th></tr></thead>
    <tbody>
      {{range .Users}}<tr><td class="mono">{{.ID}}</td><td><strong>{{.Login}}</strong></td><td class="muted">{{.Email}}</td><td><span class="badge">{{.Roles}}</span></td></tr>
      {{else}}<tr><td colspan="4" class="muted">No users returned (WP-CLI may have failed for this install).</td></tr>{{end}}
    </tbody>
  </table>
</div>
<div class="card" style="border-color:#fecaca;background:#fff7f7">
  <h3 class="bad">{{icon "alert"}} Danger zone</h3>
  <p class="muted">Removes all files under <span class="mono">{{.Manage.Path}}</span> and drops the matching MariaDB database. The Nginx vhost and the parent site directory are kept so you can reuse the domain.</p>
  <form method="post" data-confirm="DELETE the WordPress install at {{.Manage.Path}} and DROP its database? This cannot be undone.">
    <input type="hidden" name="domain" value="{{.Manage.Domain}}">
    <button class="btn danger" name="action" value="delete">{{icon "trash"}} Delete WordPress install</button>
  </form>
</div>
{{else}}
<div class="card">
  <h3>Install new WordPress site</h3>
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
    <button class="btn primary">{{icon "plus"}} Install WordPress</button>
  </form>
</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Domain</th><th>Path</th><th>WP version</th><th>Site URL</th><th>Status</th><th class="right-col">Manage</th></tr></thead>
    <tbody>
      {{range .Installs}}<tr>
        <td><strong>{{.Domain}}</strong></td>
        <td class="mono muted">{{.Path}}</td>
        <td>{{if .Version}}<span class="badge info">{{.Version}}</span>{{else}}<span class="muted">—</span>{{end}}</td>
        <td class="mono muted">{{.SiteURL}}</td>
        <td><span class="badge ok">{{icon "check"}} {{.Status}}</span></td>
        <td class="right-col"><a class="btn mini primary" href="/wordpress?manage={{.Domain}}">{{icon "settings"}} Manage</a></td>
      </tr>
      {{else}}<tr><td colspan="6" class="muted">No WordPress installs detected under /var/www. Install one above to get started.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}
{{end}}

{{define "files"}}
<div class="page-head">
  <div>
    <h1>File Manager{{with .FMSite}} — {{.Domain}}{{end}}</h1>
    <p>{{if .FMSite}}Files of this website. Choose another site on the left, or <a href="/files?path=/" style="color:var(--link)">All websites</a> for the whole web root.{{else}}The whole web root. Choose a website on the left to work inside it. Right-click a row for actions.{{end}}</p>
  </div>
  {{with .FMSite}}<div class="actions">
    <a class="btn" href="/files?path=/{{.Domain}}/htdocs">{{icon "home"}} Document root</a>
    <a class="btn" href="http{{if .SSL}}s{{end}}://{{.Domain}}" target="_blank" rel="noopener">{{icon "external"}} Open site</a>
    <a class="btn primary" href="/site?domain={{.Domain}}">Manage website</a>
  </div>{{end}}
</div>
<div class="fm-layout">
<nav class="fm-sites" aria-label="Websites">
  <h4>Websites</h4>
  <a href="/files?path=/" class="{{if not .FMSite}}active{{end}}">{{icon "hardDrive"}}<span>All websites</span></a>
  {{range .PaletteSites}}<a href="/files?path=/{{.Domain}}/htdocs" class="{{if $.FMSite}}{{if eq $.FMSite.Domain .Domain}}active{{end}}{{end}}">{{icon "globe"}}<span>{{.Domain}}</span></a>{{end}}
</nav>
<div class="fm-main">
<div class="crumbs">
  {{range $i,$c := .Crumbs}}{{if gt $i 0}}<span class="sep">/</span>{{end}}<a href="/files?path={{$c.Path}}">{{if eq $c.Name "/"}}{{icon "home"}}{{else}}{{$c.Name}}{{end}}</a>{{end}}
</div>

<div class="fm-toolbar">
  <button class="btn" onclick="openModal('m-mkdir')">{{icon "folder"}} New folder</button>
  <button class="btn" onclick="openModal('m-touch')">{{icon "file"}} New file</button>
  <button class="btn" onclick="openModal('m-upload')">{{icon "upload"}} Upload files</button>
  <button class="btn" onclick="openModal('m-upload-dir')">{{icon "folderOpen"}} Upload folder</button>
  <a class="btn" href="/files?path={{.Path}}">{{icon "refresh"}} Refresh</a>
  <div class="grow"></div>
  <span class="badge">{{len .Items}} item(s)</span>
</div>

<div class="fm-bulkbar" id="fmBulkBar">
  <span><strong id="fmSelCount">0</strong> selected</span>
  <button type="button" class="btn mini" onclick="fmBulkClear()">Clear</button>
  <div class="grow"></div>
  <button type="button" class="btn mini" onclick="fmBulkOpen('chmod')">{{icon "shield"}} Chmod</button>
  <button type="button" class="btn mini" onclick="fmBulkWritable()">{{icon "check"}} Writable</button>
  <button type="button" class="btn mini" onclick="fmBulkOpen('copy')">{{icon "copy"}} Copy</button>
  <button type="button" class="btn mini" onclick="fmBulkOpen('move')">{{icon "move"}} Move</button>
  <button type="button" class="btn mini danger" onclick="fmBulkDelete()">{{icon "trash"}} Delete</button>
</div>

<div class="card" style="padding:0">
  <table class="fm-table">
    <thead><tr>
      <th style="width:34px"><input type="checkbox" class="fm-checkall" onchange="fmCheckAll(this)"></th>
      <th>Name</th><th>Size</th><th>Mode</th><th>Modified</th><th class="right-col">Quick actions</th>
    </tr></thead>
    <tbody id="fm-rows">
      {{range .Items}}<tr data-name="{{.Name}}" data-path="{{.Path}}" data-kind="{{.Kind}}" data-mode="{{.Mode}}">
        <td><input type="checkbox" class="fm-check" value="{{.Path}}" onchange="fmUpdateBulk()"></td>
        <td>
          {{if eq .Kind "dir"}}<a href="/files?path={{.Path}}" class="file-name dir"><span class="ic">{{icon "folder"}}</span>{{.Name}}</a>
          {{else}}<span class="file-name"><span class="ic">{{icon "file"}}</span>{{.Name}}</span>{{end}}
        </td>
        <td class="muted mono">{{.Size}}</td>
        <td class="muted mono">{{.Mode}}</td>
        <td class="muted">{{.ModTime}}</td>
        <td class="right-col">
          {{if eq .Kind "file"}}<a class="btn mini" href="/file-edit?path={{.Path}}" title="Edit in browser">{{icon "terminal"}}</a><a class="btn mini" href="/files?path={{$.Path}}&download={{.Path}}" title="Download">{{icon "download"}}</a>{{end}}
          <button class="btn mini" onclick="fmAction('rename', this)" title="Rename">{{icon "edit"}}</button>
          <button class="btn mini" onclick="fmAction('chmod', this)" title="Permissions">{{icon "shield"}}</button>
          <button class="btn mini danger" onclick="fmAction('delete', this)" title="Delete">{{icon "trash"}}</button>
        </td>
      </tr>{{else}}<tr><td colspan="6" class="muted">Folder is empty.</td></tr>{{end}}
    </tbody>
  </table>
</div>
</div></div>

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
  <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-bulkchmod')">Cancel</button><button type="button" class="btn primary" onclick="fmBulkSubmit('bulk-chmod')">{{icon "check"}} Apply</button></div>
</div></div>

<div class="modal-bg" id="m-bulkmove"><div class="modal">
  <h3>{{icon "move"}} Bulk move</h3>
  <p class="muted">Move <strong id="bmCount">0</strong> selected item(s) into a destination directory.</p>
  <div class="field">
    <label>Destination directory (under /var/www)</label>
    <div class="pick-row">
      <input class="input mono" id="bmDest" placeholder="/site.com/htdocs/archive" required>
      <button type="button" class="btn" onclick="openDirPicker('bmDest')">{{icon "folder"}} Browse</button>
    </div>
  </div>
  <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-bulkmove')">Cancel</button><button type="button" class="btn primary" onclick="fmBulkSubmit('bulk-move')">{{icon "move"}} Move</button></div>
</div></div>

<div class="modal-bg" id="m-bulkcopy"><div class="modal">
  <h3>{{icon "copy"}} Bulk copy</h3>
  <p class="muted">Copy <strong id="bcpCount">0</strong> selected item(s) into a destination directory. Directories copy recursively; existing files in the destination are overwritten.</p>
  <div class="field">
    <label>Destination directory (under /var/www)</label>
    <div class="pick-row">
      <input class="input mono" id="bcpDest" placeholder="/site.com/htdocs/backup" required>
      <button type="button" class="btn" onclick="openDirPicker('bcpDest')">{{icon "folder"}} Browse</button>
    </div>
  </div>
  <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-bulkcopy')">Cancel</button><button type="button" class="btn primary" onclick="fmBulkSubmit('bulk-copy')">{{icon "copy"}} Copy</button></div>
</div></div>

<!-- Context Menu -->
<div class="ctxmenu" id="ctxmenu">
  <button onclick="fmAction('open')" data-files-hide>{{icon "folderOpen"}} Open</button>
  <button onclick="fmAction('edit')" data-dirs-hide>{{icon "terminal"}} Edit in browser</button>
  <button onclick="fmAction('download')" data-dirs-hide>{{icon "download"}} Download</button>
  <div class="sep"></div>
  <button onclick="fmAction('rename')">{{icon "edit"}} Rename</button>
  <button onclick="fmAction('chmod')">{{icon "shield"}} Permissions (chmod)</button>
  <button onclick="fmAction('writable')">{{icon "check"}} Make writable (www-data)</button>
  <button onclick="fmAction('copy')">{{icon "copy"}} Copy to…</button>
  <button onclick="fmAction('move')">{{icon "move"}} Move to…</button>
  <div class="sep"></div>
  <button class="danger" onclick="fmAction('delete')">{{icon "trash"}} Delete</button>
</div>

<!-- Modals -->
<div class="modal-bg" id="m-mkdir"><div class="modal">
  <h3>New folder</h3><p class="muted">Create a folder in <span class="mono">{{.Path}}</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="mkdir">
    <div class="field"><label>Folder name</label><input class="input" name="name" required autofocus></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-mkdir')">Cancel</button><button class="btn primary">{{icon "plus"}} Create</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-touch"><div class="modal">
  <h3>New file</h3><p class="muted">Create an empty file in <span class="mono">{{.Path}}</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="touch">
    <div class="field"><label>File name</label><input class="input" name="name" required autofocus></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-touch')">Cancel</button><button class="btn primary">{{icon "plus"}} Create</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-upload"><div class="modal">
  <h3>Upload files</h3><p class="muted">Upload one or more files to <span class="mono">{{.Path}}</span> (max 512 MB per request).</p>
  <form method="post" enctype="multipart/form-data" class="js-upload" data-modal="m-upload"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="upload">
    <div class="field"><label>Choose files</label><input class="input" type="file" name="upload" multiple required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-upload')">Cancel</button><button class="btn primary">{{icon "upload"}} Upload</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-upload-dir"><div class="modal">
  <h3>Upload folder</h3><p class="muted">Pick a folder — every file inside it is uploaded into <span class="mono">{{.Path}}</span>, preserving the directory tree.</p>
  <form method="post" enctype="multipart/form-data" class="js-upload" data-modal="m-upload-dir"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="upload">
    <div class="field"><label>Choose folder</label><input class="input" type="file" name="upload" webkitdirectory directory multiple required></div>
    <p class="muted" style="font-size:12px;margin:0 0 6px">Hidden files and known secrets (.env, .key, .pem) are silently skipped. Max 512 MB per request.</p>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-upload-dir')">Cancel</button><button class="btn primary">{{icon "upload"}} Upload folder</button></div>
  </form>
</div></div>

<!-- Upload progress modal (driven by XHR upload event listeners) -->
<div class="modal-bg persistent" id="m-upload-progress"><div class="modal">
  <h3 id="upTitle">Uploading…</h3>
  <p class="muted" id="upSubtitle" style="margin:4px 0 12px">Preparing files…</p>
  <div class="upbar"><div class="upbar-fill" id="upBar"></div></div>
  <div class="up-stats">
    <span id="upStats">0 B / 0 B</span>
    <span><strong id="upPct">0%</strong> · <span id="upSpeed">0 B/s</span> · ETA <span id="upEta">—</span></span>
  </div>
  <div class="modal-foot">
    <button type="button" class="btn danger" id="upCancelBtn" onclick="cancelUpload()">{{icon "x"}} Cancel</button>
  </div>
</div></div>

<div class="modal-bg" id="m-rename"><div class="modal">
  <h3>Rename</h3><p class="muted">Rename <span class="mono" id="rn-from"></span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="rename"><input type="hidden" name="target" id="rn-target">
    <div class="field"><label>New name</label><input class="input" name="dest" id="rn-dest" required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-rename')">Cancel</button><button class="btn primary">{{icon "check"}} Rename</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-chmod"><div class="modal">
  <h3>Change permissions</h3><p class="muted"><span class="mono" id="cm-from"></span> — current mode <span class="mono" id="cm-cur"></span></p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="chmod"><input type="hidden" name="target" id="cm-target">
    <div class="field"><label>Octal mode</label><input class="input mono" name="mode" id="cm-mode" placeholder="755" pattern="[0-7]{3,4}" required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-chmod')">Cancel</button><button class="btn primary">{{icon "check"}} Apply</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-copy"><div class="modal">
  <h3>Copy</h3><p class="muted">Copy <span class="mono" id="cp-from"></span> to a new path under <span class="mono">/var/www</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="copy"><input type="hidden" name="target" id="cp-target">
    <div class="field"><label>Destination path</label><input class="input mono" name="dest" id="cp-dest" placeholder="/site.com/htdocs/new-name" required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-copy')">Cancel</button><button class="btn primary">{{icon "copy"}} Copy</button></div>
  </form>
</div></div>

<div class="modal-bg" id="m-move"><div class="modal">
  <h3>Move</h3><p class="muted">Move <span class="mono" id="mv-from"></span> to a new path under <span class="mono">/var/www</span>.</p>
  <form method="post"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="move"><input type="hidden" name="target" id="mv-target">
    <div class="field"><label>Destination path</label><input class="input mono" name="dest" id="mv-dest" placeholder="/site.com/htdocs/new-location" required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-move')">Cancel</button><button class="btn primary">{{icon "move"}} Move</button></div>
  </form>
</div></div>

<form method="post" id="fm-delete-form" style="display:none"><input type="hidden" name="path" value="{{.Path}}"><input type="hidden" name="action" value="delete"><input type="hidden" name="target" id="del-target"></form>

<!-- Folder picker modal -->
<div class="modal-bg" id="m-dirpicker"><div class="modal" style="max-width:560px">
  <h3>{{icon "folderOpen"}} Pick destination folder</h3>
  <div class="dp-crumbs" id="dpCrumbs"></div>
  <div class="dp-list" id="dpList"><div class="muted" style="padding:14px;text-align:center">Loading…</div></div>
  <div class="muted mono" id="dpCurrent" style="margin-top:8px;font-size:12px"></div>
  <div class="modal-foot">
    <button type="button" class="btn" onclick="closeModal('m-dirpicker')">Cancel</button>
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
      if(!confirm('Permanently delete '+name+'?')) return;
      document.getElementById('del-target').value=path;
      document.getElementById('fm-delete-form').submit(); return;
    }
    if(action==='writable'){
      if(!confirm('Make '+name+' writable by www-data (chown + chmod 775/664 recursively)?')) return;
      var f = document.createElement('form');
      f.method='post'; f.style.display='none';
      function h(n,v){ var i=document.createElement('input'); i.type='hidden'; i.name=n; i.value=v; f.appendChild(i); }
      h('path', base); h('action','writable'); h('target', path);
      document.body.appendChild(f); f.submit(); return;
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
    if(!confirm('Permanently delete '+n+' selected item(s)?')) return;
    fillTargets();
    document.getElementById('fmBulkAction').value='bulk-delete';
    document.getElementById('fmBulkForm').submit();
  };
  window.fmBulkWritable = function(){
    var n = selectedRows().length; if(!n) return;
    if(!confirm('Make '+n+' selected item(s) writable by www-data (chown + chmod 775/664 recursively)?')) return;
    fillTargets();
    document.getElementById('fmBulkAction').value='bulk-writable';
    document.getElementById('fmBulkForm').submit();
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
      if(!/^[0-7]{3,4}$/.test(m)){ alert('Mode must be 3 or 4 octal digits, e.g. 755'); return; }
      document.getElementById('fmBulkMode').value = m;
    } else if(action==='bulk-move'){
      var d = document.getElementById('bmDest').value.trim();
      if(!d){ alert('Destination required'); return; }
      document.getElementById('fmBulkDest').value = d;
    } else if(action==='bulk-copy'){
      var d2 = document.getElementById('bcpDest').value.trim();
      if(!d2){ alert('Destination required'); return; }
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
    var start = (startInput && startInput.value.trim()) || '/';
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
    addCrumb('/var/www', '/');
    var parts = dpCurrentPath.split('/').filter(Boolean);
    var acc = '';
    parts.forEach(function(p){
      acc += '/' + p;
      var sep = document.createElement('span'); sep.className='sep'; sep.textContent='/';
      crumbs.appendChild(sep);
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
<div class="page-head">
  <div><h1>{{icon "database"}} Databases</h1><p>Every MariaDB / MySQL database managed by hostQ.</p></div>
  <span class="badge info">MariaDB</span>
</div>

{{if .Created}}<div class="card credentials">{{icon "key"}}
  <div><strong>Database ready</strong> <span class="mono pill">{{.Created}}</span> · user <span class="mono pill">{{.User}}</span> · password <span class="mono pill">{{.Password}}</span><div class="muted" style="font-weight:500;margin-top:4px">Save this password — it is shown only once.</div></div>
</div>{{end}}
{{if .DBUser}}<div class="card credentials">{{icon "key"}}
  <div><strong>User ready</strong> <span class="mono pill">{{.DBUser}}</span> · password <span class="mono pill">{{.DBPass}}</span>{{if .DBName}} · on <span class="mono pill">{{.DBName}}</span>{{end}}<div class="muted" style="font-weight:500;margin-top:4px">Shown only once.</div></div>
</div>{{end}}

<div class="toolbar">
  <div class="muted">{{len .Databases}} database{{if ne (len .Databases) 1}}s{{end}} on this server</div>
  <button class="btn primary" onclick="openModal('m-dbs-newdb')">{{icon "plus"}} New database</button>
</div>

{{range .Databases}}
<div class="card db-card">
  <div class="db-head">
    <div class="db-title">{{icon "database"}} <span class="mono">{{.Name}}</span></div>
    <div class="actions">
      <a class="btn mini" href="/pma-login?user={{.Name}}&db={{.Name}}" target="_blank">{{icon "terminal"}} Open in phpMyAdmin</a>
      <button class="btn mini" onclick="dbsOpenAddUser('{{.Name}}')">{{icon "plus"}} Add user</button>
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
          <button class="btn mini" onclick="dbsOpenResetUser('{{.Login}}')">{{icon "key"}} Reset password</button>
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
    <div><h3 style="margin:0 0 4px;color:var(--ink)">No databases yet</h3><p class="muted" style="margin:0">Click <strong>New database</strong> above. Database names are auto-prefixed with <span class="mono">hostq_</span> so panel-managed ones stand out.</p></div>
  </div>
{{end}}

<!-- New database modal -->
<div class="modal-bg" id="m-dbs-newdb"><div class="modal" style="max-width:560px">
  <h3>{{icon "plus"}} New database</h3>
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
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-dbs-newdb')">Cancel</button><button class="btn primary" name="action" value="create">{{icon "check"}} Create</button></div>
  </form>
</div></div>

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
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-dbs-adduser')">Cancel</button><button class="btn primary" name="action" value="user-create">{{icon "check"}} Add user</button></div>
  </form>
</div></div>

<!-- Reset password modal -->
<div class="modal-bg" id="m-dbs-resetuser"><div class="modal">
  <h3>{{icon "key"}} Reset password</h3>
  <p class="muted">Sets a new password for user <span class="mono" id="dbs-ru-user-label"></span>.</p>
  <form method="post" action="/databases">
    <input type="hidden" name="user" id="dbs-ru-user">
    <div class="field"><label>New password (8+ chars)</label><input class="input mono" name="password" type="text" minlength="8" required></div>
    <div class="modal-foot"><button type="button" class="btn" onclick="closeModal('m-dbs-resetuser')">Cancel</button><button class="btn primary" name="action" value="user-password">{{icon "check"}} Reset</button></div>
  </form>
</div></div>

<script>
function dbsOpenAddUser(db){ document.getElementById('dbs-mu-db').textContent=db; document.getElementById('dbs-mu-target').value=db; openModal('m-dbs-adduser'); }
function dbsOpenResetUser(u){ document.getElementById('dbs-ru-user-label').textContent=u; document.getElementById('dbs-ru-user').value=u; openModal('m-dbs-resetuser'); }
</script>
{{end}}

{{define "php"}}
<div class="page-head">
  <div><h1>{{icon "cpu"}} PHP Manager</h1><p>Switch PHP-FPM versions per site.</p></div>
  <span class="badge info">FPM</span>
</div>
<div class="grid">
  {{range .PHP}}<div class="stat">
    <div class="label">{{icon "cpu"}} PHP {{.Version}}</div>
    <div class="val">{{if eq .Status "active"}}<span class="ok">active</span>{{else}}<span class="bad">{{.Status}}</span>{{end}}</div>
    <div class="sub mono">{{.Service}}</div>
  </div>{{end}}
</div>
<div class="card">
  <h3>Switch PHP for a site</h3>
  <form method="post"><div class="row">
    <select class="input" name="domain">{{range .Sites}}<option value="{{.Domain}}">{{.Domain}} — currently {{.PHPVersion}}</option>{{end}}</select>
    <select class="input" name="version"><option>8.4</option><option>8.3</option><option>8.2</option><option>8.5</option></select>
    <button class="btn primary">{{icon "refresh"}} Apply</button>
  </div></form>
</div>
{{end}}

{{define "services"}}
<div class="page-head">
  <div><h1>{{icon "server"}} Services &amp; Packages</h1><p>Install, remove, and control every managed component from one place.</p></div>
</div>
<div class="card">
  <p class="muted" style="margin:0">Each row is a server component hostQ knows how to manage end-to-end. <strong>Install</strong> runs <span class="mono">apt-get install -y -qq</span> non-interactively (with debconf preseed where required) and enables the systemd unit. <strong>Start / Restart / Stop</strong> control the unit. <strong>Start</strong> on a missing package auto-installs it first so the empty-state buttons just work.</p>
</div>
<div class="card" style="padding:0">
  <table>
    <thead><tr><th>Component</th><th>Status</th><th>Version</th><th class="right-col">Actions</th></tr></thead>
    <tbody>
      {{range .Services}}<tr>
        <td>
          <strong>{{.Name}}</strong>
          <div class="muted" style="font-size:11.5px;margin-top:2px">{{.Description}}</div>
          <div class="muted mono" style="font-size:11px;margin-top:2px">{{if .Apt}}apt: {{.Apt}}{{else}}built-in{{end}}{{if .Service}} · unit: {{.Service}}{{end}}</div>
        </td>
        <td>
          {{if .Installed}}<span class="badge ok">{{icon "check"}} installed</span>{{else}}<span class="badge">{{icon "x"}} not installed</span>{{end}}
          {{if .Service}}{{if .Active}}<br><span class="badge ok" style="margin-top:4px">{{icon "check"}} active</span>{{else if .Installed}}<br><span class="badge bad" style="margin-top:4px">stopped</span>{{end}}{{end}}
        </td>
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
            {{if .Apt}}<form method="post" style="display:inline"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini primary" name="action" value="install">{{icon "download"}} Install</button></form>{{else}}<span class="muted">built-in</span>{{end}}
          {{end}}
        </div></td>
      </tr>{{else}}<tr><td colspan="4" class="muted">No managed components declared.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "cron"}}
<div class="page-head">
  <div><h1>{{icon "clock"}} Cron Manager</h1><p>Manage scheduled commands created by hostQ.</p></div>
</div>
<div class="card">
  <h3>Add cron job</h3>
  <form method="post">
    <div class="row">
      <div class="field"><label>Job name</label><input class="input" name="name" placeholder="daily clean cache"></div>
      <div class="field"><label>User</label><select class="input" name="user"><option>root</option><option>www-data</option></select></div>
    </div>
    <div class="row">
      <div class="field"><label>Minute</label><input class="input mono" name="minute" placeholder="*"></div>
      <div class="field"><label>Hour</label><input class="input mono" name="hour" placeholder="*"></div>
      <div class="field"><label>Day</label><input class="input mono" name="day" placeholder="*"></div>
      <div class="field"><label>Month</label><input class="input mono" name="month" placeholder="*"></div>
      <div class="field"><label>Weekday</label><input class="input mono" name="weekday" placeholder="*"></div>
    </div>
    <div class="field"><label>Command</label><input class="input mono" name="command" placeholder="/usr/bin/php /var/www/site/htdocs/cron.php"></div>
    <button class="btn primary" name="action" value="create">{{icon "plus"}} Add cron job</button>
    <p class="muted" style="margin-top:8px">Fields accept <span class="mono">*</span>, a number, or step syntax like <span class="mono">*/15</span>. Stored in <span class="mono">/etc/cron.d/hostq-user-jobs</span>.</p>
  </form>
</div>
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
        <td class="right-col">{{if eq .Source "managed"}}<form method="post" data-confirm="Delete this cron job?"><input type="hidden" name="id" value="{{.ID}}"><button class="btn mini danger" name="action" value="delete">{{icon "trash"}}</button></form>{{end}}</td>
      </tr>{{else}}<tr><td colspan="6" class="muted">No cron jobs found.</td></tr>{{end}}
    </tbody>
  </table>
</div>
{{end}}

{{define "account"}}
<div class="page-head">
  <div><h1>{{icon "users"}} Account</h1><p>Manage your panel administrator credentials and panel access.</p></div>
</div>
<div class="grid-2">
  <div class="card">
    <h2>{{icon "info"}} Current account</h2>
    <p class="muted" style="margin-top:4px">Logged in as <strong>{{if .Account}}{{.Account.Username}}{{else}}admin{{end}}</strong> · role <span class="badge">{{if .Account}}{{.Account.Role}}{{else}}admin{{end}}</span></p>
  </div>
  <div class="card">
    <h2>{{icon "key"}} Change password</h2>
    <form method="post">
      <div class="field"><label>Current password</label><input class="input" type="password" name="current" required></div>
      <div class="field"><label>New password</label><input class="input" type="password" name="next" minlength="10" required></div>
      <div class="field"><label>Confirm new password</label><input class="input" type="password" name="confirm" minlength="10" required></div>
      <button class="btn primary">{{icon "check"}} Update password</button>
    </form>
  </div>
</div>

<div class="card">
  <h2>{{icon "globe"}} Panel access hostname</h2>
  <p class="muted" style="margin-top:4px">Bind the panel to a real domain instead of using the bare-IP <span class="mono">:8090</span> setup port. The panel writes an nginx vhost that proxies the hostname to <span class="mono">127.0.0.1:8090</span> and exposes <span class="mono">/phpmyadmin/</span> on the same origin so phpMyAdmin SSO works.</p>

  {{if .PanelHost.Hostname}}
    <div class="card credentials" style="margin:12px 0 0">{{icon "check"}}
      <div>
        <strong>Current:</strong> <a class="mono pill" href="{{if .PanelHost.SSL}}https{{else}}http{{end}}://{{.PanelHost.Hostname}}/" target="_blank" style="color:#fff;text-decoration:none">{{if .PanelHost.SSL}}https://{{else}}http://{{end}}{{.PanelHost.Hostname}}/</a>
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
      <form method="post" action="/account" data-confirm="Remove the {{.PanelHost.Hostname}} proxy vhost? The panel keeps working on :8090 and your Let's Encrypt cert (if any) is kept on disk." style="display:inline">
        <button class="btn danger" name="action" value="panel-host-remove">{{icon "trash"}} Remove panel hostname</button>
      </form>
    </div>
  {{else}}
    <form method="post" action="/account" style="margin-top:10px">
      <div class="row">
        <div class="field"><label>Hostname</label><input class="input mono" name="hostname" placeholder="panel.example.com" required pattern="^[a-zA-Z0-9][a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$"></div>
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

<div class="card">
  <h2>{{icon "shield"}} Admin IP allowlist</h2>
  <p class="muted" style="margin-top:4px">Restrict the admin scope (<span class="mono">/services</span>, <span class="mono">/account</span>, <span class="mono">/audit</span>, <span class="mono">/firewall</span>, <span class="mono">/security</span>, <span class="mono">/malfix</span>, <span class="mono">/php</span>, <span class="mono">/redis</span>) to specific IPs or CIDRs. User-side pages (sites, files) are unaffected. Loopback (<span class="mono">127.0.0.1</span>) is always allowed for last-resort recovery.</p>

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
  <div><h1>{{icon "shield"}} Firewall</h1><p>Choose which ports are open, and see who fail2ban has blocked for repeated attacks.</p></div>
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

{{if .Output}}<div class="card credentials">{{icon "info"}} {{.Output}}</div>{{end}}

{{template "ufwcard" .UFW}}

<div class="card">
  <h2>{{icon "shield"}} Fail2ban</h2>
  <div class="row" style="gap:12px;margin-top:4px">
    <div>fail2ban-client: {{if .State.Installed}}<span class="badge ok">{{icon "check"}} installed</span>{{else}}<span class="badge bad">not installed</span>{{end}}</div>
    <div>Daemon: {{if .State.Running}}<span class="badge ok">{{icon "check"}} active</span>{{else}}<span class="badge">inactive</span>{{end}}</div>
    <div>Jails: <span class="badge">{{len .State.Jails}}</span></div>
  </div>
  {{if not .State.Installed}}<p class="muted" style="margin-top:8px">fail2ban isn't installed on this server. Install it to start banning attackers automatically — defaults cover SSH out of the box, with optional jails for nginx auth, recidive, and more.</p>{{end}}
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
  <div><h1>{{icon "activity"}} Audit Log</h1><p>The last 200 audit entries — newest first.</p></div>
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
  <div><h1>{{icon "globe"}} Add website</h1><p>Create a new vhost. Start with an empty docroot or install WordPress in one shot.</p></div>
  <a class="btn" href="/sites">{{icon "chevronUp"}} Back</a>
</div>
{{if .Error}}<div class="alert bad">{{icon "alert"}} {{.Error}}</div>{{end}}
{{if .Output}}<pre class="mono" style="background:var(--surface-2);color:var(--ink);padding:14px;border-radius:8px;font-size:12px;line-height:1.55;overflow:auto;max-height:340px;border:1px solid var(--card-line);white-space:pre-wrap">{{.Output}}</pre>{{end}}
<form method="post" action="/sites/add">
  <div class="card">
    <h3>How do you want to start?</h3>
    <div class="mode-row" id="modePicker">
      <label class="mode-card checked" data-mode="blank">
        <input type="radio" name="mode" value="blank" checked>
        <div class="mode-body" style="display:flex;flex-direction:column;align-items:center;gap:10px">
          <div class="mode-ic">{{icon "folder"}}</div>
          <div class="mode-title">Start from scratch</div>
          <div class="mode-desc">Empty docroot with a placeholder index.html. Upload your own files or deploy via FTP / git.</div>
        </div>
      </label>
      <label class="mode-card" data-mode="wordpress">
        <input type="radio" name="mode" value="wordpress">
        <div class="mode-body" style="display:flex;flex-direction:column;align-items:center;gap:10px">
          <div class="mode-ic">{{icon "wordpress"}}</div>
          <div class="mode-title">Install WordPress</div>
          <div class="mode-desc">Download WP, create a database, run install. Ready to log in when the page reloads.</div>
        </div>
      </label>
      <label class="mode-card" data-mode="laravel">
        <input type="radio" name="mode" value="laravel">
        <div class="mode-body" style="display:flex;flex-direction:column;align-items:center;gap:10px">
          <div class="mode-ic">{{icon "code"}}</div>
          <div class="mode-title">Install Laravel</div>
          <div class="mode-desc">Composer scaffold, a fresh database, .env wired up and app key generated. Docroot points at <span class="mono">public/</span>.</div>
        </div>
      </label>
    </div>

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
  cards.forEach(function(c){
    c.addEventListener('click', function(){
      var r = c.querySelector('input[type=radio]');
      r.checked = true;
      refresh();
    });
  });
  refresh();
})();
</script>
{{end}}

{{define "fileedit"}}
<div class="page-head">
  <div>
    <h1>{{icon "terminal"}} {{.Name}}</h1>
    <p class="muted mono">{{.Path}}</p>
  </div>
  <a class="btn" href="/files?path={{.Parent}}">{{icon "chevronUp"}} Back to files</a>
</div>
<form method="post" action="/file-edit" id="editForm">
  <input type="hidden" name="path" value="{{.Path}}">
  <div class="edit-toolbar">
    <button class="btn primary" type="submit">{{icon "check"}} Save (Ctrl+S)</button>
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
    if(dirty && !confirm('Discard unsaved changes?')){ e.preventDefault(); }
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
  <div><h1>Security Updates</h1><p>Nginx, PHP and OpenSSL on this server, checked against security advisories published through {{.Report.Advisory}}. Nothing is upgraded automatically — you decide when.</p></div>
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
  <table style="border:none;border-radius:0">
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
  <table style="border:none;border-radius:0">
    <tbody>{{range .Report.Hardening}}<tr><td><b>{{.Name}}</b></td><td><span class="badge {{.Level}}">{{.Status}}</span></td><td class="muted" style="font-size:12px">{{.Note}}</td></tr>{{else}}<tr><td class="muted">Nothing to harden on this host.</td></tr>{{end}}</tbody>
  </table>
</div>

<div class="pk-box">
  <div class="pk-box-h">Risky Nginx directives</div>
  {{if .Report.Findings}}
  <table style="border:none;border-radius:0">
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

<div class="pk-box">
  <div class="pk-box-h">Destinations {{with .Version}}<span class="muted" style="font-weight:400;font-size:12px">{{.}}</span>{{end}}</div>
  {{if .Dests}}
  <table style="border:none;border-radius:0">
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
  {{else}}<div class="pk-box-b muted">No destinations yet — add one below.</div>{{end}}
</div>

<div class="pk-box">
  <div class="pk-box-h">Add a destination</div>
  <div class="pk-box-b">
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
      <button class="btn primary" type="submit">{{icon "plus"}} Add &amp; test connection</button>
    </form>
  </div>
</div>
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
  <div><h1>{{icon "activity"}} Redis</h1><p>Optional in-memory cache. Used by WordPress object-cache plugins when installed.</p></div>
  {{if .Stats.Active}}<span class="badge ok">{{icon "check"}} active</span>{{else}}<span class="badge bad">{{icon "x"}} stopped</span>{{end}}
</div>
{{if .Stats.Active}}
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
      <p class="muted" style="margin:0 0 10px">The package is installed but the service is stopped. Start it whenever you need a fast in-memory cache.</p>
      <form method="post" action="/redis"><button class="btn primary" name="action" value="start">{{icon "play"}} Start Redis</button></form>
    </div>
  </div>
{{end}}
{{end}}
`

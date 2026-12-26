package panel

import "html/template"

// The look of the whole panel lives here: one stylesheet and the two-tone
// tool icons. Colours are tokens at the top, once for light and once for dark.

// toolIcon draws a 24x24 two-tone icon in the current text colour. Shapes with
// class "o" are the lighter tone and "k" is cut out in the card colour.
func toolIcon(name string) template.HTML {
	if brandIcons[name] != "" {
		return brandSVG(name, "30")
	}
	return template.HTML(`<svg class="tico" viewBox="0 0 24 24" width="34" height="34" fill="currentColor" aria-hidden="true">` + toolIcons[name] + `</svg>`)
}

var toolIcons = map[string]string{
	"files":     `<path class="o" d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4.6l2 2.2h8.4A1.5 1.5 0 0 1 21 8.7V13H3z"/><path d="M2.2 10.5h19.6l-1.5 8.2a1.5 1.5 0 0 1-1.5 1.3H5.2a1.5 1.5 0 0 1-1.5-1.3z"/>`,
	"database":  `<path class="o" d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6z"/><ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 10.4V13c0 1.7 3.6 3 8 3s8-1.3 8-3v-2.6c0 1.7-3.6 3-8 3s-8-1.3-8-3z"/>`,
	"ssl":       `<path class="o l" d="M7.6 11V7.8a4.4 4.4 0 0 1 8.8 0V11"/><rect x="4" y="10.5" width="16" height="11" rx="2"/><path class="k" d="M12 14v3.6"/>`,
	"backup":    `<rect class="o" x="2.5" y="3" width="19" height="6" rx="1.5"/><path d="M4 10.3h16V19a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path class="k" d="M12 12.6v5M9.6 15.4l2.4 2.4 2.4-2.4"/>`,
	"domains":   `<circle class="o" cx="12" cy="12" r="10"/><path class="l" d="M2.6 12h18.8M12 2.4c5 5.6 5 13.6 0 19.2M12 2.4c-5 5.6-5 13.6 0 19.2"/>`,
	"cache":     `<circle class="o" cx="12" cy="12" r="10"/><path d="M13.4 3.6 6.4 13.4h4.5l-.9 7 7.4-10.2h-4.7z"/>`,
	"doctor":    `<rect class="o" x="2.5" y="3.5" width="19" height="17" rx="2.5"/><path class="l" d="M2.8 12.2h4.6l2.2-5 4 10 2.3-5h5.3"/>`,
	"alerts":    `<rect class="o" x="2.5" y="4.5" width="19" height="15" rx="2.5"/><path class="l" d="m4.5 8 7.5 5.4L19.5 8"/>`,
	"adverts":   `<path class="o" d="M9.5 7.2 20 2.8v16.4L9.5 14.8z"/><path d="M4.6 7.2h4.9v7.6H4.6A2.6 2.6 0 0 1 2 12.2V9.8a2.6 2.6 0 0 1 2.6-2.6zM5.4 16.2h3.4l1 4.6a.9.9 0 0 1-.9 1.1H7.4a.9.9 0 0 1-.9-.7z"/>`,
	"usage":     `<rect class="o" x="2.5" y="3" width="19" height="18" rx="2"/><path class="l" d="M5.8 15.4 10 10.6l3.4 3.2 4.8-5.6"/>`,
	"logs":      `<path class="o" d="M4.5 3.8A1.8 1.8 0 0 1 6.3 2h8.2l5 5v13.2a1.8 1.8 0 0 1-1.8 1.8H6.3a1.8 1.8 0 0 1-1.8-1.8z"/><path d="M14.5 2l5 5h-3.6a1.4 1.4 0 0 1-1.4-1.4z"/><path class="l" d="M8 11.5h8M8 15h8M8 18.4h4.6" style="stroke-width:1.7"/>`,
	"analytics": `<rect class="o" x="3" y="12" width="4.8" height="9" rx="1"/><rect x="9.6" y="7.5" width="4.8" height="13.5" rx="1"/><rect class="o" x="16.2" y="3" width="4.8" height="18" rx="1"/>`,
	"scan":      `<path class="o" d="M12 1.8 3.8 4.9v6.4c0 6 5.2 9.6 8.2 10.9 3-1.3 8.2-4.9 8.2-10.9V4.9z"/><path class="l" d="M8.2 12.2l2.7 2.7 5-5.4"/>`,
}

const styleTemplates = `
{{define "styles"}}<style>
:root{
  --nav:#17263b;--nav-2:#22364f;--nav-line:#2a3f5a;--nav-ink:#cbd6e3;--nav-mute:#8a9db5;--signal:#35b6ec;
  --page:#f2f4f7;--card:#fff;--surface-2:#f6f8fa;--surface-hover:#edf3fa;
  --card-line:#e2e7ed;--card-line-2:#c6cfd9;
  --ink:#1b2a3b;--ink-muted:#5c6d80;
  --brand-2:#1469c2;--brand-3:#0f559f;--link:#1261b4;
  --ok:#1c8049;--warn:#96610a;--bad:#c2352b;
  --ok-bg:#e6f4eb;--warn-bg:#fdf1d9;--bad-bg:#fcebe9;--info-bg:#e6f0fb;
  --c-purple:#7a55c7;--c-cyan:#1590b8;--c-green:#23925a;--c-salmon:#d2503f;
  --c-amber:#d08612;--c-blue:#1f74cc;--c-teal:#12877c;--c-indigo:#4a5cc7;
  --bg:var(--nav);--panel:#101c2d;--panel-2:var(--nav-2);--text:var(--nav-ink);--muted:var(--nav-mute);--line:var(--nav-line);--nav-bar:var(--signal);--surface:var(--card);
  --r:7px;--rc:11px;--lift:0 1px 2px rgba(18,32,51,.05);--shadow-lg:0 12px 36px rgba(18,32,51,.17),0 2px 6px rgba(18,32,51,.08);
  --ease:cubic-bezier(.2,.75,.25,1);--nav-w:236px;
}
[data-theme="dark"]{
  color-scheme:dark;
  --nav:#0d141e;--nav-2:#1b2939;--nav-line:#223142;--panel:#121b27;
  --page:#111923;--card:#19232f;--surface-2:#1f2b39;--surface-hover:#243447;
  --card-line:#2b394a;--card-line-2:#42556b;
  --ink:#e3eaf2;--ink-muted:#9aabbd;
  --brand-2:#2478d2;--brand-3:#3a8ae0;--link:#74b6f7;
  --ok:#5cc88b;--warn:#e5b04b;--bad:#f2877d;
  --ok-bg:#17352a;--warn-bg:#3a2f18;--bad-bg:#3e2324;--info-bg:#1b324b;
  --c-purple:#a98ce8;--c-cyan:#4cbfe2;--c-green:#5cc88b;--c-salmon:#f0877a;
  --c-amber:#ecb04c;--c-blue:#6aaef2;--c-teal:#4cc3b6;--c-indigo:#8e9cf0;
  --lift:none;--shadow-lg:0 12px 38px rgba(0,0,0,.5);
}
*{box-sizing:border-box}
[hidden]{display:none!important}
html,body{margin:0;padding:0;background:var(--page);color:var(--ink);font-family:"Open Sans","Segoe UI",system-ui,-apple-system,Roboto,"Helvetica Neue",sans-serif;font-size:14px;line-height:1.5}
a{color:var(--link);text-decoration:none}
p a:hover,td a:hover{text-decoration:underline}
button{font-family:inherit;font-size:inherit}
svg{flex:none;vertical-align:middle}
:focus-visible{outline:2px solid var(--brand-2);outline-offset:2px}
.side :focus-visible{outline-color:var(--signal);outline-offset:-2px}
.stat .val,.vital b,.viz-now,.up-ver b{font-variant-numeric:tabular-nums}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12.5px}
.muted{color:var(--ink-muted)}
.ok{color:var(--ok)}.bad{color:var(--bad)}.warn{color:var(--warn)}
h1,h2,h3,h4{text-wrap:balance}
hr.sep{border:0;border-top:1px solid var(--card-line);margin:16px 0}

/* ---- frame: sidebar, top bar, page ---- */
.shell{display:grid;grid-template-columns:var(--nav-w) minmax(0,1fr);min-height:100vh}
.side{background:var(--nav);color:var(--nav-ink);position:sticky;top:0;height:100vh;display:flex;flex-direction:column;z-index:30;view-transition-name:side}
.side-scroll{flex:1;min-height:0;overflow-y:auto;overflow-x:hidden;padding-bottom:12px;scrollbar-width:thin;scrollbar-color:var(--nav-line) transparent}
.brand{display:flex;align-items:center;gap:11px;height:56px;flex:none;padding:0 18px;font-weight:700;font-size:18px;color:#fff;letter-spacing:-.01em;white-space:nowrap}
.brand{--logo:#2f8cff}
.brand .lg-full{display:block;width:auto;height:38px;flex:none;color:#fff}
.up-card .brand .lg-full{height:46px}
#hq-ctype{margin-top:18px}
.navgroup{margin:20px 0 5px;padding:0 22px;font-size:12px;color:var(--nav-mute);white-space:nowrap}
.navgroup:first-child{margin-top:8px}
.nav a{position:relative;display:flex;align-items:center;gap:12px;height:35px;margin:1px 10px;padding:0 12px;border-radius:var(--r);color:var(--nav-ink);font-size:13.5px;white-space:nowrap}
.nav a svg{width:17px;height:17px;opacity:.75}
.nav a .logo-php{width:24px;height:24px;margin:0 -3.5px;opacity:.9}
.nav a:hover{background:rgba(255,255,255,.055);color:#fff}
.nav a.active{background:var(--nav-2);color:#fff;font-weight:600}
.nav a.active svg{opacity:1;color:var(--signal)}
.nav .cnt{margin-left:auto;background:#d5473c;color:#fff;border-radius:9px;font-size:11px;font-weight:700;padding:0 6px;line-height:18px}
.nav .cnt.up{background:var(--signal);color:#0b2233}
.side-foot{flex:none;border-top:1px solid var(--nav-line);display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px 8px 20px;font-size:12px;color:var(--nav-mute);white-space:nowrap}
.side-foot button{width:32px;height:32px;border:0;border-radius:var(--r);background:none;color:var(--nav-mute);display:grid;place-items:center;cursor:pointer}
.side-foot button:hover{background:rgba(255,255,255,.07);color:#fff}
.side-foot button svg{transition:transform .2s var(--ease)}
[data-nav="mini"]{--nav-w:60px}
@media (min-width:901px){
  [data-nav="mini"] .side .nav a span:not(.cnt),[data-nav="mini"] .side-foot>span{display:none}
  [data-nav="mini"] .navgroup{height:1px;margin:9px 14px;padding:0;background:var(--nav-line);font-size:0}
  [data-nav="mini"] .side .brand{padding:0 9px}
  [data-nav="mini"] .side .brand .lg-full{width:43px;height:33px}
  [data-nav="mini"] .nav a{margin:1px 8px;padding:0 13px}
  [data-nav="mini"] .nav .cnt{position:absolute;right:3px;top:2px;font-size:10px;line-height:15px;padding:0 4px}
  [data-nav="mini"] .side-foot{padding:8px 14px}
  [data-nav="mini"] .side-foot button svg{transform:rotate(180deg)}
}
.main{min-width:0}
.topbar{position:sticky;top:0;z-index:20;height:56px;display:flex;align-items:center;gap:14px;padding:0 28px;background:var(--card);border-bottom:1px solid var(--card-line);view-transition-name:topbar}
.iconbtn.burger{display:none}
.pk-search{display:flex;align-items:center;gap:10px;flex:0 1 300px;min-width:0;height:36px;padding:0 10px 0 12px;border:1px solid var(--card-line);border-radius:var(--r);background:var(--surface-2);color:var(--ink-muted);font-size:13.5px;cursor:text;text-align:left}
.pk-search:hover{border-color:var(--card-line-2)}
.pk-search svg{width:16px;height:16px}
.pk-search .kbd{margin-left:auto}
.topbar .right{margin-left:auto;display:flex;align-items:center;gap:6px}
.kbd{font-size:11.5px;padding:1px 6px;border-radius:4px;border:1px solid var(--card-line);background:var(--card);color:var(--ink-muted);white-space:nowrap}
.iconbtn{position:relative;width:36px;height:36px;border:0;border-radius:var(--r);background:none;color:var(--ink-muted);display:grid;place-items:center;cursor:pointer}
.iconbtn:hover{background:var(--surface-hover);color:var(--ink)}
.iconbtn .n{position:absolute;top:2px;right:1px;min-width:16px;padding:0 4px;border-radius:8px;background:var(--brand-2);color:#fff;font-size:10.5px;font-weight:700;line-height:16px;text-align:center}
.menu{position:relative}
.menu summary{list-style:none;cursor:pointer}
.menu summary::-webkit-details-marker{display:none}
.pk-user{display:flex;align-items:center;gap:9px;height:40px;padding:0 10px 0 6px;border-radius:var(--r);font-size:13.5px}
.pk-user:hover,.menu[open] .pk-user{background:var(--surface-hover)}
.pk-user .av{text-transform:uppercase;width:28px;height:28px;border-radius:50%;background:var(--brand-2);color:#fff;display:grid;place-items:center;font-size:13px;font-weight:700}
.pk-user svg{width:14px;height:14px;transform:rotate(90deg);color:var(--ink-muted)}
.menu-pop{position:absolute;right:0;top:calc(100% + 6px);z-index:60;min-width:220px;padding:6px;background:var(--card);border:1px solid var(--card-line);border-radius:var(--r);box-shadow:var(--shadow-lg);animation:pop .14s var(--ease)}
.menu-pop a,.menu-pop button,.ctxmenu button{display:flex;align-items:center;gap:11px;width:100%;padding:8px 10px;border:0;border-radius:4px;background:none;color:var(--ink);font-size:13.5px;text-align:left;cursor:pointer;text-decoration:none}
.menu-pop a:hover,.menu-pop button:hover,.ctxmenu button:hover{background:var(--surface-hover)}
.menu-pop svg,.ctxmenu svg{width:16px;height:16px;color:var(--ink-muted)}
.bell summary{position:relative}.bell[open] summary{background:var(--surface-hover);color:var(--ink)}
.bell .dot{position:absolute;top:8px;right:8px;width:9px;height:9px;border-radius:50%;background:#d5473c;box-shadow:0 0 0 2px var(--card)}
.bell .menu-pop{width:350px}.bell .menu-pop>b{display:block;padding:8px 10px 6px;font-size:14px}
#bell-list{max-height:min(60vh,430px);overflow-y:auto}#bell-list>p{margin:6px 10px 10px}
.bell-row{position:relative;display:flex;gap:12px;padding:7px 10px 7px 26px;font-size:13.5px;line-height:1.4}
.bell-row::before{content:"";position:absolute;left:11px;top:13px;width:7px;height:7px;border-radius:50%;background:#2aa865}.bell-row.bad::before{background:#d5473c}
.bell-row.new{background:var(--info-bg);border-radius:5px}
.bell-row div{flex:1;min-width:0}.bell-row small{display:block;color:var(--ink-muted);font-size:12.5px;overflow-wrap:anywhere}
.bell-row time{flex:none;color:var(--ink-muted);font-size:12.5px;white-space:nowrap}
.menu-pop hr,.ctxmenu .sep{height:1px;border:0;background:var(--card-line);margin:6px 0}
/* website switcher, and the switch between a website and the server */
.switch{min-width:0}
.switch summary{display:flex;align-items:center;gap:10px;height:36px;max-width:300px;padding:0 10px;border:1px solid var(--card-line);border-radius:var(--r);background:var(--card);font-size:14px;font-weight:600}
.switch summary:hover,.switch[open] summary{border-color:var(--brand-2);background:var(--surface-hover)}
.switch summary>svg{width:16px;height:16px;color:var(--ink-muted)}
.switch summary>svg:last-child{width:14px;height:14px;margin-left:auto;transform:rotate(90deg)}
.switch .dom-fav{width:22px;height:22px;font-size:11.5px}
.switch .nm{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.switch .menu-pop{left:0;right:auto;width:320px}
.switch .menu-pop .find{margin:2px 2px 6px}
.switch-list{max-height:min(50vh,380px);overflow:auto}
.switch-list a .nm{flex:1}
.switch-list a.on{background:var(--info-bg);font-weight:600}
.switch-list p{margin:8px 10px}
.seg{display:flex;padding:3px;border-radius:var(--r);background:var(--surface-2);border:1px solid var(--card-line)}
.seg a{display:flex;align-items:center;gap:7px;height:28px;padding:0 12px;border-radius:4px;color:var(--ink-muted);font-size:13px;font-weight:600;white-space:nowrap}
.seg a svg{width:15px;height:15px}
.seg a:hover{color:var(--ink)}
.seg a.on{background:var(--card);color:var(--link);box-shadow:0 1px 2px rgba(18,32,51,.16)}
.seg.in-side{display:none;margin:6px 14px 4px;background:rgba(0,0,0,.18);border-color:var(--nav-line)}
.seg.in-side a{flex:1;justify-content:center;height:36px;color:var(--nav-ink)}
.seg.in-side a.on{background:var(--nav-2);color:#fff}
@media (max-width:1180px) and (min-width:901px){.pk-search{flex:none}.pk-search span{display:none}.pk-user span:not(.av){display:none}}

.content{padding:20px 28px 56px;max-width:1480px}
.pk-crumb{display:flex;align-items:center;flex-wrap:wrap;gap:7px;margin-bottom:8px;font-size:13px;color:var(--ink-muted)}
.pk-crumb .sep{opacity:.6}
.pk-crumb a:hover{text-decoration:underline}
.scrim{display:none}
@media (max-width:900px){
  .shell{grid-template-columns:minmax(0,1fr)}
  .side{position:fixed;left:0;width:272px;z-index:800;transform:translateX(-100%);visibility:hidden;transition:transform .24s var(--ease),visibility 0s .24s}
  .nav a{height:44px}
  [data-drawer="open"] .side{transform:none;visibility:visible;transition:transform .24s var(--ease);box-shadow:var(--shadow-lg)}
  [data-drawer="open"] .scrim{display:block;position:fixed;inset:0;z-index:790;background:rgba(12,22,36,.5);animation:fade .2s}
  .side-foot button{display:none}
  .iconbtn.burger{display:grid}
  .topbar{padding:0 12px;gap:8px}
  .content{padding:16px 14px 48px}
  .pk-search .kbd,.pk-search span,.pk-user span:not(.av),.pk-user>svg{display:none}
  .pk-search{flex:none;padding:0 10px}
  .topbar .seg,.top-new span{display:none}
  .top-new{padding:0 10px}
  .seg.in-side{display:flex}
  .switch{flex:1 1 0;min-width:0}
  .switch summary{width:100%}
  .bell .menu-pop{position:fixed;left:12px;right:12px;top:60px;width:auto}
  .switch .menu-pop{position:fixed;left:12px;right:12px;top:60px;width:auto}
}

/* ---- page parts ---- */
.page-head{display:flex;justify-content:space-between;align-items:flex-start;gap:12px 20px;flex-wrap:wrap;margin:0 0 20px}
.page-head h1,.pk-title{margin:0;font-size:25px;line-height:1.25;font-weight:600;letter-spacing:-.015em;overflow-wrap:anywhere}
.page-head h1 svg{display:none}
.page-head p{margin:5px 0 0;color:var(--ink-muted);max-width:76ch}
.actions{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.toolbar,.pk-toolbar{display:flex;align-items:center;justify-content:space-between;gap:10px 14px;flex-wrap:wrap;margin:0 0 14px}
.toolbar h2,.toolbar h3{margin:0}
.grow{flex:1}
.find{position:relative;flex:0 1 280px;min-width:180px}
.find svg{position:absolute;left:10px;top:10px;width:16px;height:16px;color:var(--ink-muted);pointer-events:none}
.find .input{padding-left:34px}

.card,.pk-box,details.wz-card{background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:16px}
.card{padding:18px 20px}
.card h2,.card h3{margin:0 0 6px;font-size:16px;font-weight:600;letter-spacing:-.005em}
.card h2>svg,.card h3>svg{display:none}
.card>p:first-of-type{margin-top:4px}
.card form>h3{margin-bottom:10px}
.pk-box-h{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;padding:13px 20px;border-bottom:1px solid var(--card-line);font-size:16px;font-weight:600}
.pk-box-h a{font-size:13px;font-weight:400}
.pk-box-h a:hover{text-decoration:underline}
.pk-box-b{padding:16px 20px}.pk-box-b.tight{padding-top:6px;padding-bottom:6px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:16px;overflow:hidden}
.grid-2{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(380px,100%),1fr));gap:0 16px;align-items:start}
.cols{display:grid;grid-template-columns:minmax(0,1fr) 330px;gap:0 20px;align-items:start}
@media (max-width:1420px){.cols{grid-template-columns:minmax(0,1fr)}}
.stat{padding:15px 20px;box-shadow:1px 0 var(--card-line),0 1px var(--card-line)}
.stat .label{display:flex;align-items:center;gap:7px;color:var(--ink-muted);font-size:13px}
.stat .label svg{width:14px;height:14px}
.stat .val{margin-top:3px;font-size:21px;font-weight:600;line-height:1.25;letter-spacing:-.01em}
.stat .sub{font-size:12.5px;color:var(--ink-muted)}

.wz-head{display:flex;align-items:center;gap:11px;padding:13px 20px;cursor:pointer;list-style:none}
.wz-head::-webkit-details-marker{display:none}
.wz-head h2{margin:0;font-size:16px;font-weight:600}
.wz-head .sp{flex:1}
.wz-head .chev{color:var(--ink-muted);transition:transform .2s var(--ease)}
details.wz-card:not([open]) .chev{transform:rotate(180deg)}

/* buttons and fields */
.btn{display:inline-flex;align-items:center;justify-content:center;gap:8px;min-height:36px;padding:0 14px;border:1px solid var(--card-line-2);border-radius:var(--r);background:var(--card);color:var(--ink);font-size:13.5px;font-weight:600;line-height:1.3;box-shadow:var(--lift);cursor:pointer;white-space:nowrap;text-decoration:none!important;transition:background .12s,border-color .12s}
.btn:hover{background:var(--surface-2);border-color:var(--ink-muted)}
.btn:active{transform:translateY(1px)}
.btn svg{width:16px;height:16px;opacity:.8}
.btn.primary{background:var(--brand-2);border-color:var(--brand-2);color:#fff}
.btn.primary:hover{background:var(--brand-3);border-color:var(--brand-3)}
.btn.primary svg{opacity:1}
.btn.danger{color:var(--bad)}
.btn.danger:hover{background:var(--bad-bg);border-color:var(--bad)}
.btn.danger.solid{background:#c2352b;border-color:#c2352b;color:#fff}
.btn.danger.solid:hover{background:#a42a21}
.btn.mini{min-height:30px;padding:0 10px;font-size:13px;font-weight:400;gap:6px}
.btn.mini svg{width:14px;height:14px}
.btn[disabled]{opacity:.55;cursor:not-allowed}
.btn.busy,.btn.busy[disabled]{opacity:1;cursor:progress}
.btn.busy::before,.jobcard .ring{content:"";flex:none;width:14px;height:14px;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:spin .8s linear infinite}
.input{width:100%;min-height:36px;padding:7px 11px;border:1px solid var(--card-line-2);border-radius:var(--r);background:var(--card);color:var(--ink);font-family:inherit;font-size:14px;line-height:1.4}
.input.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:13px}
.input:hover{border-color:var(--ink-muted)}
.input:focus{outline:2px solid var(--brand-2);outline-offset:-1px;border-color:var(--brand-2)}
.input::placeholder{color:var(--ink-muted);opacity:.75}
.input[readonly]{background:var(--surface-2)}
.field{display:flex;flex-direction:column;gap:5px;margin-bottom:14px}
.field label{font-size:13px;font-weight:600}
.row{display:flex;gap:0 14px;flex-wrap:wrap}
.row>*{flex:1;min-width:170px}
.row>.btn{flex:0 0 auto;min-width:0;margin-bottom:14px}
.row>select.input{margin-bottom:14px}
input[type=checkbox],input[type=radio]{width:16px;height:16px;accent-color:var(--brand-2);cursor:pointer}

/* lists */
table{width:100%;border-collapse:collapse;color:var(--ink)}
th,td{padding:11px 14px;text-align:left;font-size:13.5px;border-bottom:1px solid var(--card-line);vertical-align:middle}
th:first-child,td:first-child{padding-left:20px}
th:last-child,td:last-child{padding-right:20px}
th{font-size:12.5px;font-weight:600;color:var(--ink-muted);background:var(--surface-2);white-space:nowrap}
.card[style*="padding:0"]>table:first-child th,.pk-box>table:first-child th{border-top:0}
tbody tr:last-child td{border-bottom:0}
tbody tr:hover{background:var(--surface-2)}
.right-col{text-align:right}
.right-col .actions{justify-content:flex-end}
.right-col form,.actions form{display:inline-flex}
.card,.pk-box{overflow-x:auto}
.card:not([style*="padding:0"]) table{margin-top:10px}
.card:not([style*="padding:0"]) th:first-child,.card:not([style*="padding:0"]) td:first-child{padding-left:12px}
table.flat th{background:none}
.kv td{padding:9px 0!important}
.kv td:first-child{color:var(--ink-muted);width:42%;padding-right:12px!important}
.kv tr:hover{background:none}
.srv .kv td{overflow-wrap:anywhere}
.badge{display:inline-flex;align-items:center;gap:5px;border-radius:20px;padding:2px 9px;font-size:12px;font-weight:600;line-height:1.5;background:var(--surface-2);color:var(--ink-muted);white-space:nowrap}
.badge svg{width:12px;height:12px}
.badge.ok{color:var(--ok);background:var(--ok-bg)}
.badge.bad{color:var(--bad);background:var(--bad-bg)}
.badge.warn{color:var(--warn);background:var(--warn-bg)}
.badge.info{color:var(--link);background:var(--info-bg)}
.state{display:inline-flex;align-items:center;gap:8px;white-space:nowrap}
.state::before{content:"";width:8px;height:8px;border-radius:50%;background:var(--card-line-2)}
.state.on::before{background:#2aa865;box-shadow:0 0 0 3px rgba(42,168,101,.17)}
.state.off::before{background:#d5473c;box-shadow:0 0 0 3px rgba(213,71,60,.17)}

.pk-alert,.alert{display:flex;align-items:center;gap:13px;flex-wrap:wrap;padding:12px 16px;border-radius:var(--rc);margin-bottom:16px;font-size:13.5px;color:var(--ink)}
.pk-alert svg,.alert svg{width:19px;height:19px}
.pk-alert .grow{flex:1 1 240px;min-width:0}
.pk-alert.bad,.alert.bad{background:var(--bad-bg)}.pk-alert.bad>svg,.alert.bad>svg{color:var(--bad)}
.pk-alert.warn,.alert.warn{background:var(--warn-bg)}.pk-alert.warn>svg,.alert.warn>svg{color:var(--warn)}
.pk-alert.ok,.alert.ok{background:var(--ok-bg)}.pk-alert.ok>svg,.alert.ok>svg{color:var(--ok)}
.pk-alert.info,.alert.info{background:var(--info-bg)}.pk-alert.info>svg,.alert.info>svg{color:var(--link)}
/* Several notices become one list: the colour is in the sign, only red fills its row. */
.notices{background:var(--card);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:16px}
.notices>.pk-alert{margin:0;border:1px solid var(--card-line);border-bottom-width:0;border-radius:0;padding:9px 12px 9px 16px;min-height:55px}
.notices>.pk-alert:not(.bad){background:none}
.notices>.pk-alert:not([class*=" "])>svg{color:var(--link)}
.notices>.pk-alert:first-child{border-radius:var(--rc) var(--rc) 0 0}.notices>.pk-alert:last-child{border-bottom-width:1px;border-radius:0 0 var(--rc) var(--rc)}.notices>.pk-alert:only-child{border-radius:var(--rc)}
.why{padding:0 2px;border:0;background:none;color:var(--link);font:inherit;cursor:pointer;text-decoration:underline;text-decoration-color:transparent;text-underline-offset:2px}.why:hover,.why[aria-expanded="true"]{text-decoration-color:currentColor}
.why-text{max-width:78ch;margin:4px 0 3px;color:var(--ink-muted)}
.copy{display:inline-grid;place-items:center;width:26px;height:26px;margin:-5px 0 -5px 4px;vertical-align:middle;border:0;border-radius:5px;background:none;color:var(--ink-muted);cursor:pointer}
.copy:hover{background:var(--surface-hover);color:var(--ink)}.copy svg{width:14px;height:14px}.copy.done{color:var(--ok)}
/* a switch: it moves at once and says so itself when it did not work */
.sw{display:block;width:42px;height:24px;padding:3px;border:0;border-radius:12px;background:var(--card-line-2);cursor:pointer;transition:background .16s var(--ease)}
.sw i{display:block;width:18px;height:18px;border-radius:50%;background:#fff;box-shadow:0 1px 2px rgba(0,0,0,.25);transition:transform .16s var(--ease)}
.sw[aria-checked="true"]{background:var(--brand-2)}.sw[aria-checked="true"] i{transform:translateX(18px)}
.sw:hover{filter:brightness(.94)}.sw.busy i{animation:swWait .9s ease-in-out infinite alternate}@keyframes swWait{to{opacity:.45}}
.sw-head{display:flex;align-items:center;justify-content:space-between;gap:16px}.sw-head h3{margin:0}.sw-head+p{margin-top:6px!important}
.act{display:inline-flex;align-items:center;gap:10px}.act::before{content:"";flex:none;width:7px;height:7px;border-radius:50%;background:#2aa865}.act.bad::before{background:#d5473c}.act.busy::before{background:#d08612}
.pk-alert.ssl-result{align-items:flex-start;flex-wrap:nowrap}
.ssl-result .when{color:var(--ink-muted);font-size:12.5px;margin-left:6px}
.ssl-result ol{margin:8px 0 0;padding-left:20px}
.ssl-result details{margin-top:8px}.ssl-result summary{cursor:pointer}
.ssl-result .pk-log{margin-top:8px;max-height:260px}
.card.credentials{display:flex;align-items:flex-start;gap:12px;background:var(--ok-bg);border-color:var(--ok)}
.card.credentials>svg{color:var(--ok);margin-top:2px}
.mono.pill{display:inline-block;background:var(--card);color:var(--ink);border:1px solid var(--card-line-2);padding:1px 8px;border-radius:4px;user-select:all;overflow-wrap:anywhere}
.pk-log,pre.mono{margin:0;padding:14px 16px;max-height:420px;overflow:auto;border-radius:var(--r);background:#111c2a!important;color:#d2e0ee!important;font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12.5px;line-height:1.55;white-space:pre-wrap;overflow-wrap:anywhere}
.empty{display:flex;flex-direction:column;align-items:center;gap:8px;padding:44px 24px;text-align:center;color:var(--ink-muted)}
.empty h3{margin:0!important;font-size:17px;font-weight:600;color:var(--ink)}
.empty p{margin:0!important;max-width:56ch}
.empty .btn{margin-top:10px}
.empty .eic,.empty-ic{color:var(--c-blue)}
.empty .eic svg,.empty-ic svg{width:44px;height:44px;stroke-width:1.3}

/* ---- tools: the two-tone icons ---- */
.tico .o{opacity:.32}
.tico .l{fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.tico .k{fill:none;stroke:var(--card);stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.ic-purple{color:var(--c-purple)}.ic-cyan{color:var(--c-cyan)}.ic-green{color:var(--c-green)}.ic-salmon{color:var(--c-salmon)}
.ic-amber{color:var(--c-amber)}.ic-blue{color:var(--c-blue)}.ic-teal{color:var(--c-teal)}.ic-indigo{color:var(--c-indigo)}
.tool-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(214px,1fr));gap:2px 10px}
.tool{display:flex;align-items:center;gap:13px;padding:9px 10px;margin-left:-10px;border-radius:var(--r);color:var(--link)}
.tool:hover{background:var(--surface-hover)}
.tool .t-ic{display:grid;transition:transform .2s var(--ease)}
.tool:hover .t-ic{transform:scale(1.09)}
.tool .t-txt{min-width:0;font-size:14px;line-height:1.3}
.tool small{display:block;margin-top:1px;color:var(--ink-muted);font-size:12.5px}

/* ---- websites: rows that unfold ---- */
.sites{background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:16px}
.site-cols,.site-row{display:grid;grid-template-columns:44px minmax(190px,2.4fr) minmax(104px,1fr) minmax(128px,1.1fr) minmax(60px,.6fr) minmax(76px,.7fr) 88px;align-items:center;gap:0 12px;padding-right:16px}
.site-cols{height:37px;font-size:12.5px;font-weight:600;color:var(--ink-muted);background:var(--surface-2);border-bottom:1px solid var(--card-line);border-radius:var(--rc) var(--rc) 0 0}
.site-item+.site-item{border-top:1px solid var(--card-line)}
.site-row{min-height:60px;cursor:pointer}
.site-row:hover{background:var(--surface-2)}
.twist{width:44px;height:44px;border:0;background:none;color:var(--ink-muted);display:grid;place-items:center;cursor:pointer}
.twist svg{width:18px;height:18px;transition:transform .22s var(--ease)}
.site-item.open .twist svg{transform:rotate(90deg)}
.site-name{display:flex;align-items:center;gap:12px;min-width:0}
.site-name a{font-size:15.5px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.site-name a:hover{text-decoration:underline}
.dom-fav{flex:none;width:32px;height:32px;border-radius:var(--r);display:grid;place-items:center;color:#fff;font-weight:700;font-size:15px}
.sec-ok,.sec-none{display:inline-flex;align-items:center;gap:7px;white-space:nowrap}
.sec-ok{color:var(--ok)}.sec-none{color:var(--ink-muted)}.sec-none:hover{color:var(--link)}
.sec-ok svg,.sec-none svg{width:15px;height:15px}
.fold{display:grid;grid-template-rows:0fr;visibility:hidden;transition:grid-template-rows .26s var(--ease),visibility 0s .26s}
.fold>div{overflow:hidden;min-height:0}
.site-item.open .fold{grid-template-rows:1fr;visibility:visible;transition:grid-template-rows .26s var(--ease)}
.fold-in{display:grid;grid-template-columns:minmax(0,1fr) 290px;gap:0 32px;padding:20px 24px 22px 56px;border-top:1px solid var(--card-line)}
.facts{align-self:start;padding-left:26px;border-left:1px solid var(--card-line)}
.cols .fold-in{grid-template-columns:minmax(0,1fr)}.cols .facts{display:none}
.facts .kv td:first-child,.cols .kv td:first-child{width:34%}
.facts .kv td{font-size:13px;padding:7px 0!important}
.facts .btn{width:100%;margin-top:12px}
@media (max-width:1180px){.fold-in{grid-template-columns:minmax(0,1fr);padding-left:24px}.facts{border:0;padding:0;margin-top:20px}}
@media (min-width:821px) and (max-width:1100px){.site-cols,.site-row{grid-template-columns:40px minmax(150px,2.4fr) minmax(100px,1fr) minmax(124px,1.1fr) minmax(50px,.5fr) minmax(70px,.7fr) 88px;gap:0 8px;padding-right:10px}}
@media (max-width:820px){
  .site-cols{display:none}
  .site-row{grid-template-columns:40px minmax(0,1fr) auto;padding:8px 10px 8px 0}
  .site-row>.c-hide{display:none}
  .site-row>.c-state{grid-column:2;grid-row:2;font-size:13px;margin-left:44px}
  .site-row>.site-go{grid-column:3;grid-row:1/3}
  .fold-in{padding:16px}
  .tool-grid{grid-template-columns:repeat(auto-fill,minmax(170px,1fr))}
}

/* ---- one website: heading and grouped tabs ---- */
.pk-site-head{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin:0 0 14px}
.pk-site-head .dom-fav{width:44px;height:44px;font-size:20px}
.pk-site-head h1{margin:0;font-size:25px;line-height:1.2;font-weight:600;letter-spacing:-.015em;overflow-wrap:anywhere}
.pk-site-head .id{flex:1 1 260px;min-width:0}
.pk-site-head .id div{display:flex;flex-wrap:wrap;gap:2px 18px;margin-top:3px;font-size:13.5px}
.halves{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0 20px;align-items:start}
@media (max-width:1100px){.halves{grid-template-columns:minmax(0,1fr)}}
.pick{margin:0 0 14px;padding:0;border:0}
.pick legend{padding:0;margin-bottom:6px;font-size:13px;font-weight:600}
.pk-check{display:flex;align-items:center;gap:10px;padding:8px 0;border-bottom:1px solid var(--card-line);cursor:pointer}
ul.plain{margin:6px 0 0;padding-left:18px;color:var(--ink-muted);line-height:1.8}
.newlogin{max-width:480px;margin-top:8px}.newlogin .mono{user-select:all}
.pk-user .av svg{width:16px;height:16px;color:#fff;margin:0}
.subtabs{display:flex;gap:6px;overflow-x:auto;padding:12px 0 16px;scrollbar-width:none}
.subtabs a{padding:5px 13px;border-radius:15px;color:var(--link);font-size:13.5px;white-space:nowrap}
.subtabs a:hover{background:var(--card)}
.subtabs a.active{background:var(--brand-2);color:#fff;font-weight:600}
.alias-row{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:10px 0;border-bottom:1px solid var(--card-line)}
.alias-row:last-child{border-bottom:0}
.app-row{display:flex;align-items:center;gap:13px;padding:8px 0}
.app-icon{width:36px;height:36px;border-radius:var(--r);display:grid;place-items:center;color:#fff;font-weight:700;font-size:17px;flex:none}
.app-icon svg{width:21px;height:21px}
.wp-mark{color:#21759b;line-height:0}[data-theme="dark"] .wp-mark{color:#6fb7da}.wp-mark svg{width:38px;height:38px}
.svc{display:flex;gap:14px;align-items:flex-start}.svc-ic{flex:none;width:34px;height:34px;display:grid;place-items:center;border-radius:var(--r);background:var(--surface-2);color:var(--ink-muted)}
.chips{display:flex;flex-wrap:wrap;gap:6px}
.ticks{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:4px 16px;margin:10px 0 14px}
.ticks label{display:flex;align-items:center;gap:9px;padding:5px 0;cursor:pointer}
.pick-list{max-height:210px;overflow:auto}
.exts td:not(:first-child),.exts th:not(:first-child){width:19%}
.app-meta{flex:1;min-width:0;overflow-wrap:anywhere}
.stack{display:grid;gap:8px}
.stack .btn{width:100%}
.db-head{display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px}
.db-title{font-size:15px;font-weight:600;display:flex;align-items:center;gap:10px}
.db-title .mono{font-size:14.5px}
.db-title>svg{color:var(--c-blue)}
.mode-row{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px;margin-bottom:18px}
.mode-card{position:relative;display:flex;flex-direction:column;align-items:center;gap:8px;padding:20px 16px;border:1px solid var(--card-line-2);border-radius:var(--r);text-align:center;cursor:pointer;transition:border-color .12s,background .12s}
.mode-card:hover{border-color:var(--brand-2)}
.mode-card input{position:absolute;opacity:0}
.mode-row.big{grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:16px}
.mode-row.big .mode-card{justify-content:center;gap:12px;min-height:190px;width:100%;padding:28px 20px;background:var(--surface-2);color:var(--ink);font:inherit;text-decoration:none}
.mode-row.big .mode-card.checked{background:var(--surface-hover)}
.mode-row.big .mode-ic svg{width:48px;height:48px}
.mode-row.big .mode-title{font-size:17px}
.mode-row.big form{display:flex;margin:0}
.mode-card.off{cursor:default}.mode-card.off:hover{border-color:var(--card-line-2)}
.mode-card.off .mode-ic,.mode-card.off .mode-title{opacity:.5}
.mode-card.checked{border-color:var(--brand-2);box-shadow:inset 0 0 0 1px var(--brand-2);background:var(--surface-hover)}
.mode-card:focus-within{outline:2px solid var(--brand-2);outline-offset:2px}
.mode-ic{color:var(--c-blue)}
.mode-ic svg{width:32px;height:32px;stroke-width:1.5}
.mode-title{font-weight:600;font-size:15px}
.mode-desc{color:var(--ink-muted);font-size:13px}

/* ---- overview of one website ---- */
.pulse{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin-bottom:16px;padding:16px 20px;background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift)}
.pulse .grow{flex:1 1 260px;min-width:0}
.pulse b{display:block;margin-bottom:2px;font-size:17px;font-weight:600;overflow-wrap:anywhere}
.pulse .grow span{margin-right:8px;color:var(--ink-muted);font-size:14px}
.pulse-dot{flex:none;width:12px;height:12px;border-radius:50%;background:var(--link)}
.pulse.ok .pulse-dot{background:#2aa865}.pulse.bad .pulse-dot{background:#d5473c}
.quick{display:grid;grid-template-columns:repeat(auto-fit,minmax(168px,1fr));gap:12px;margin-bottom:16px}
.quick form{display:grid;margin:0}
.quick a,.quick button{display:grid;align-content:start;gap:2px;padding:15px 16px 14px;background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);color:var(--ink);font:inherit;text-align:left;text-decoration:none;cursor:pointer}
.quick a:hover,.quick button:hover:not(:disabled){border-color:var(--brand-2);background:var(--surface-hover)}
.quick button:disabled{opacity:.6;cursor:default}
.quick svg{width:21px;height:21px;margin-bottom:7px;color:var(--link)}
.quick b{font-size:14.5px;font-weight:600}.quick small{color:var(--ink-muted);font-size:12.5px}

/* ---- Site Doctor ---- */
.doc-row{display:flex;align-items:flex-start;gap:14px;flex-wrap:wrap;padding:15px 20px;border-bottom:1px solid var(--card-line)}
.doc-row:last-child{border-bottom:0}
.doc-row .grow{flex:1 1 300px;min-width:0}.doc-row b{font-size:14.5px;font-weight:600}
.doc-row p{margin:2px 0 0;color:var(--ink-muted);font-size:13.5px;max-width:70ch}
.doc-row details{margin-top:6px;font-size:13px}.doc-row summary{cursor:pointer;color:var(--link)}
.doc-row pre{margin:6px 0 0;white-space:pre-wrap;overflow-wrap:anywhere}
.doc-ic svg{width:19px;height:19px;color:var(--link)}.doc-row.warn .doc-ic svg{color:var(--warn)}.doc-row.bad .doc-ic svg{color:var(--bad)}
.doc-good{display:flex;flex-wrap:wrap;gap:8px 20px;padding:14px 20px;color:var(--ink-muted);font-size:13.5px}
.doc-good span{display:inline-flex;align-items:center;gap:7px}.doc-good svg{width:15px;height:15px;color:var(--ok)}
.preset{padding:4px 0}.preset p{margin:2px 0 10px;color:var(--ink-muted);font-size:13.5px}

/* ---- home ---- */
.facts-line{display:flex;flex-wrap:wrap;gap:3px 20px;margin-top:5px;color:var(--ink-muted)}.facts-line .mono{font-size:13px}
/* The server at a glance: one panel, so that the lines between its parts are enough. */
.home-top{display:grid;grid-template-columns:minmax(0,1fr) 212px;background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:20px;overflow:hidden}
.home-top .viz{display:contents}
.home-top .toolbar{grid-column:1/-1;margin:0;padding:8px 9px 8px 20px;border-bottom:1px solid var(--card-line);justify-content:flex-start}
.home-top .viz-range{margin-left:auto}
.home-top .viz-grid{gap:0;margin:0}
.home-top .viz-grid .card{border:0;border-radius:0;box-shadow:none;padding:14px 12px 8px 20px;overflow:visible}
.home-top .viz-grid .card+.card{border-left:1px solid var(--card-line)}
.home-top .viz-grid h3{color:var(--ink-muted);font-weight:400}
.home-side{display:grid;grid-template-rows:1fr 1fr;border-left:1px solid var(--card-line)}
.home-side .vital+.vital{border-left:0;border-top:1px solid var(--card-line)}
.home-side .vital{padding:13px 20px}
@media (max-width:1000px){.home-top{grid-template-columns:minmax(0,1fr)}.home-side{grid-template:auto/1fr 1fr;border-left:0;border-top:1px solid var(--card-line)}.home-side .vital+.vital{border-top:0;border-left:1px solid var(--card-line)}}
@media (max-width:900px){.home-top .viz-grid .card+.card{border-left:0;border-top:1px solid var(--card-line)}}
.vitals{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift);margin-bottom:20px;overflow:hidden}
.vital{padding:16px 20px 18px}
a.vital{color:inherit}a.vital:hover{background:var(--surface-2);text-decoration:none}.vital small{color:var(--ink-muted);font-size:12.5px}
.vital+.vital{border-left:1px solid var(--card-line)}
.vital span{color:var(--ink-muted);font-size:13px}
.vital b{display:block;margin:2px 0 1px;font-size:22px;line-height:1.25;font-weight:600;letter-spacing:-.015em;overflow-wrap:anywhere}
.meter{height:6px;margin-top:11px;border-radius:3px;background:var(--card-line);overflow:hidden}
.meter i{display:block;height:100%;border-radius:3px;background:var(--brand-2);transform-origin:left;animation:grow .7s var(--ease)}
.meter i.high{background:#d5473c}
@media (max-width:820px){.vitals{grid-template-columns:repeat(2,minmax(0,1fr))}.vital:nth-child(3){border-left:0}.vital:nth-child(n+3){border-top:1px solid var(--card-line)}}
.pk-stack-row{display:flex;align-items:center;gap:10px;padding:9px 0;border-bottom:1px solid var(--card-line)}
.pk-stack-row:last-child{border-bottom:0}
.pk-stack-row .nm{flex:1;min-width:0}
.pk-stack-row .v{color:var(--ink-muted);font-size:13px}

/* ---- file manager ---- */
.crumbs{display:flex;align-items:center;gap:2px;flex-wrap:wrap;margin-bottom:12px;font-size:14px}
.crumbs a{padding:3px 6px;border-radius:4px}
.crumbs a:hover{background:var(--card)}
.crumbs .sep,.dp-crumbs .sep{color:var(--ink-muted)}
.fm-toolbar{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:12px}
.fm-bulkbar{display:none;align-items:center;gap:8px;flex-wrap:wrap;padding:8px 14px;margin-bottom:12px;border-radius:var(--r);background:var(--info-bg);animation:pop .16s var(--ease)}
.fm-bulkbar.show{display:flex}
.file-name{display:inline-flex;align-items:center;gap:11px;color:var(--ink);overflow-wrap:anywhere}
.file-name.dir{color:var(--link);font-weight:600}
.file-name .ic{color:var(--ink-muted)}
.file-name .ic svg{width:20px;height:20px}
.file-name.dir .ic svg{color:var(--c-amber);fill:var(--warn-bg)}
.fm-table td{padding-top:7px;padding-bottom:7px}
.fm-table .right-col{white-space:nowrap}
.fm-table .right-col .btn{border-color:transparent;background:none;padding:0 7px;color:var(--ink-muted)}
.fm-table .right-col .btn:hover{color:var(--ink);background:var(--surface-hover)}
.fm-table .right-col .btn.danger:hover{color:var(--bad);background:var(--bad-bg)}
.ctxmenu{position:fixed;z-index:1000;min-width:220px;padding:6px;display:none;background:var(--card);border:1px solid var(--card-line);border-radius:var(--r);box-shadow:var(--shadow-lg)}
.ctxmenu.show{display:block;animation:pop .12s var(--ease)}
.ctxmenu .danger,.ctxmenu .danger svg{color:var(--bad)}
.pick-row{display:flex;gap:8px}
.pick-row .input{flex:1;min-width:0}
.dp-crumbs{display:flex;flex-wrap:wrap;gap:2px;align-items:center;margin-bottom:8px}
.dp-crumbs a{padding:2px 7px;border-radius:4px;cursor:pointer}
.dp-crumbs a:hover{background:var(--surface-hover)}
.dp-list{max-height:320px;overflow:auto;border:1px solid var(--card-line);border-radius:var(--r)}
.dp-row{display:flex;align-items:center;gap:10px;padding:9px 12px;cursor:pointer;border-bottom:1px solid var(--card-line)}
.dp-row:last-child{border-bottom:0}
.dp-row:hover{background:var(--surface-hover)}
.dp-row .ic{width:22px;text-align:center}
.upbar{height:8px;border-radius:4px;background:var(--card-line);overflow:hidden}
.upbar-fill{height:100%;width:0;background:var(--brand-2);transition:width .15s linear}
.up-stats{display:flex;justify-content:space-between;gap:12px;font-size:13px;color:var(--ink-muted);margin-top:9px;font-variant-numeric:tabular-nums}
.edit-toolbar{display:flex;align-items:center;gap:10px 14px;flex-wrap:wrap;padding:10px 14px;background:var(--card);border:1px solid var(--card-line);border-bottom:0;border-radius:var(--r) var(--r) 0 0}
.edit-toolbar .meta{color:var(--ink-muted);font-size:13px}
.edit-wrapper{display:flex;border:1px solid var(--card-line);border-radius:0 0 var(--r) var(--r);overflow:hidden}
.edit-gutter,.edit-area{margin:0;font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:13px;line-height:1.55;padding:14px 12px}
.edit-gutter{flex:none;width:56px;background:var(--surface-2);color:var(--ink-muted);text-align:right;user-select:none;overflow:hidden;white-space:pre}
.edit-area{flex:1;min-width:0;min-height:66vh;resize:vertical;border:0;background:var(--card);color:var(--ink);outline:0;tab-size:2;white-space:pre-wrap}
.edit-area.nowrap{white-space:pre}
.edit-wrapper:focus-within{border-color:var(--brand-2)}

/* ---- side panels, dialogs, search ---- */
.modal-bg{position:fixed;inset:0;z-index:900;display:none;justify-content:flex-end;background:rgba(12,22,36,.45);animation:fade .18s}
.modal-bg.show{display:flex}
.modal{position:relative;width:100%;max-width:480px!important;height:100%;overflow-y:auto;padding:24px 28px;background:var(--card);box-shadow:var(--shadow-lg);animation:slide .26s var(--ease)}
.modal.wide{max-width:680px!important}
.modal h3{margin:0 40px 4px 0;font-size:20px;font-weight:600;letter-spacing:-.01em}
.modal h3 svg{display:none}
.modal>p.muted{margin:0 0 20px}
.modal .modal-foot{display:flex;gap:8px;justify-content:flex-end;margin-top:22px;padding-top:16px;border-top:1px solid var(--card-line)}
.modal .close{position:absolute;right:16px;top:18px;width:36px;height:36px;border:0;border-radius:var(--r);background:none;color:var(--ink-muted);display:grid;place-items:center;cursor:pointer}
.modal .close:hover{background:var(--surface-hover);color:var(--ink)}
.modal-bg.mid{justify-content:center;align-items:center;padding:20px;z-index:920}
.modal-bg.mid .modal{height:auto;max-height:calc(100vh - 40px);border-radius:var(--rc);animation-name:pop}
#hq-confirm .modal{max-width:440px!important}
#hq-confirm p{margin:8px 0 0;font-size:14.5px;overflow-wrap:anywhere}
#palette{align-items:flex-start;padding-top:10vh}
.modal.palette{max-width:600px!important;padding:0;overflow:hidden}
.palette-input{border:0;border-bottom:1px solid var(--card-line);border-radius:0;padding:16px 20px;font-size:16px}
.palette-input:focus{outline:0;border-color:var(--card-line)}
.palette-list{max-height:52vh;overflow-y:auto;padding:8px}
.palette-cat{padding:9px 12px 4px;font-size:12.5px;color:var(--ink-muted)}
.palette-row{display:flex;padding:9px 12px;border-radius:4px;color:var(--ink);font-size:14px}
.palette-row:hover,.palette-row.on{background:var(--surface-hover)}
.palette-row.on{box-shadow:inset 3px 0 var(--brand-2)}
.palette-label{flex:1;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.palette-hint{display:none}
.palette-empty{padding:24px;text-align:center;color:var(--ink-muted)}
.palette-foot{display:flex;gap:16px;justify-content:flex-end;padding:9px 16px;border-top:1px solid var(--card-line);background:var(--surface-2);font-size:12px;color:var(--ink-muted)}
.toasts{position:fixed;top:70px;right:20px;z-index:9999;display:flex;flex-direction:column;gap:8px;max-width:calc(100% - 40px);pointer-events:none}
.toast,.jobcard{background:var(--card);color:var(--ink);border:1px solid var(--card-line-2);border-radius:var(--r);box-shadow:var(--shadow-lg);font-size:13.5px}
.toast{pointer-events:auto;display:flex;align-items:flex-start;gap:11px;width:380px;max-width:100%;padding:13px 14px;transform:translateX(30px);opacity:0;transition:transform .26s var(--ease),opacity .2s}
.toast.show{transform:none;opacity:1}
.toast .dot{flex:none;width:10px;height:10px;margin-top:5px;border-radius:50%;background:var(--brand-2)}
.toast.ok .dot{background:#2aa865}.toast.bad .dot{background:#d5473c}
.toast .msg{flex:1;min-width:0;overflow-wrap:anywhere;white-space:pre-wrap}
.toast .x,.jobcard .x{border:0;background:none;color:var(--ink-muted);font-size:18px;line-height:1.1;cursor:pointer;padding:0 3px}
.jobdock{position:fixed;right:20px;bottom:20px;z-index:9998;display:flex;flex-direction:column;gap:8px;width:370px;max-width:calc(100vw - 40px)}
.jobcard{display:flex;align-items:flex-start;gap:12px;padding:13px 14px;animation:pop .2s var(--ease)}
.jobcard .grow{min-width:0;overflow-wrap:anywhere}
.jobcard .hint,.jobcard .time{color:var(--ink-muted);font-size:12.5px}
.jobcard .time{font-variant-numeric:tabular-nums}
.jobcard .ring{margin-top:3px;color:var(--brand-2)}
.jobcard.ok .ring,.jobcard.bad .ring{animation:none;width:10px;height:10px;border:0;margin-top:5px;background:#2aa865}
.jobcard.bad .ring{background:#d5473c}

/* ---- analytics ---- */
.an-headline{display:flex;gap:12px 36px;flex-wrap:wrap;padding-bottom:12px}
.an-headline .label{color:var(--ink-muted);font-size:13px}
.an-headline .val{font-size:24px;font-weight:600;letter-spacing:-.015em;line-height:1.25}
.an-chart{width:100%;height:auto;max-height:340px;display:block}
.an-chart .grid line{stroke:var(--card-line)}
.an-chart .axis text{font-size:11px;fill:var(--ink-muted)}
.an-chart .bar{fill:#2e7dd6}

/* ---- updates ---- */
.up-now{display:flex;align-items:center;gap:18px 32px;flex-wrap:wrap;padding:20px}
.up-now .grow{flex:1 1 240px}
.up-now p{margin:3px 0 0;color:var(--ink-muted)}
.up-ver span{display:block;font-size:13px;color:var(--ink-muted)}
.up-ver b{font-size:24px;font-weight:600;letter-spacing:-.015em}
.up-ver.new b{color:var(--link)}
.up-rel+.up-rel{border-top:1px solid var(--card-line)}
.up-rel summary{display:flex;align-items:center;gap:12px;padding:13px 20px;cursor:pointer}
.up-rel summary:hover{background:var(--surface-2)}
.up-notes{padding:0 20px 18px;max-width:78ch}
.up-notes h4{margin:14px 0 4px;font-size:14px}
.up-notes p{margin:4px 0}
.up-notes .li{position:relative;padding-left:16px;margin:4px 0}
.up-notes .li::before{content:"";position:absolute;left:3px;top:.6em;width:5px;height:5px;border-radius:50%;background:var(--card-line-2)}
.up-notes code{display:block;padding:8px 12px;background:var(--surface-2);border-radius:4px;overflow-x:auto}
.up-lock{min-height:100vh;display:grid;place-items:center;padding:24px 16px;background:var(--nav)}
.up-card{width:100%;max-width:460px;padding:26px 28px;background:var(--panel);border:1px solid var(--line);border-radius:8px;color:var(--text)}
.up-card .brand{height:auto;margin:0 0 22px;padding:0}
.up-card h1{margin:0 0 6px;font-size:23px;font-weight:600;color:#fff}
.up-card p{margin:0;color:var(--muted)}
.up-card ol{list-style:none;margin:22px 0;padding:0;display:grid;gap:12px}
.up-card li{display:flex;align-items:center;gap:12px;color:var(--muted)}
.up-card .dot{flex:none;width:14px;height:14px;border:2px solid #4a6078;border-radius:50%}
.up-card li.done{color:var(--text)}
.up-card li.done .dot{background:#35b56a;border-color:#35b56a}
.up-card li.now{color:#fff;font-weight:600}
.up-card li.now .dot{border-color:var(--signal);border-right-color:transparent;animation:spin .8s linear infinite}
.up-foot{display:flex;justify-content:space-between;gap:16px;padding-top:14px;border-top:1px solid var(--line);font-size:13px;color:var(--muted)}
.up-card details{margin-top:12px;font-size:13px}
.up-card summary{cursor:pointer;color:var(--signal)}
.up-card .pk-log{margin-top:8px;max-height:220px}

/* ---- sign in ---- */
.lg-page{min-height:100vh;display:grid;grid-template-columns:minmax(300px,42%) 1fr}
.lg-side{--logo:#2f8cff;background:var(--nav);color:#fff;display:grid;place-items:center;padding:32px}
.lg-art{display:block;width:min(400px,100%);height:auto}
.lg-art .lamps circle{animation:lgLamp 3.2s steps(1) infinite}
.lg-art .lamps .l2{animation-duration:1.9s;animation-delay:.4s}
.lg-art .lamps .l3{animation-duration:4.7s;animation-delay:1.1s}
.lg-art .lamps .l4{animation-duration:2.6s;animation-delay:.7s}
.lg-art .lamps .l5{animation-duration:5.3s;animation-delay:1.8s}
.lg-art .lamps .l6{animation-duration:3.8s;animation-delay:.2s}
.lg-art .rise path{transform-box:fill-box;transform-origin:bottom;animation:lgRise .7s var(--ease) backwards}
.lg-art .rise .b2{animation-delay:.12s}
.lg-art .rise .b3{animation-delay:.24s}
@keyframes lgLamp{0%,62%,74%{opacity:1}56%,68%{opacity:.25}}
@keyframes lgRise{from{transform:scaleY(0)}}
.lg-host{margin:0 0 20px;color:var(--ink-muted);overflow-wrap:anywhere}
.lg-host b{font-weight:400;color:var(--ink)}
.lg-main{display:grid;place-items:center;padding:32px 24px}
.lg-form{width:100%;max-width:400px;padding:28px 30px;background:var(--card);border:1px solid var(--card-line);border-radius:var(--rc);box-shadow:var(--lift)}
.lg-form h1{margin:0 0 2px;font-size:24px;font-weight:600;letter-spacing:-.015em}
.lg-form .input{height:42px}
.lg-form .btn.primary{width:100%;height:42px;margin-top:4px}
.lg-pass{position:relative}
.lg-pass .input{padding-right:66px}
.lg-pass button{position:absolute;right:5px;top:5px;height:32px;padding:0 10px;border:0;border-radius:4px;background:none;color:var(--link);font-size:13px;font-weight:600;cursor:pointer}
.lg-pass button:hover{background:var(--surface-hover)}
.lg-caps{font-size:13px;color:var(--warn)}
.lg-form details{margin-top:18px;color:var(--ink-muted)}
.lg-form summary{cursor:pointer;color:var(--link)}
.lg-form details p{margin:8px 0}
.lg-form code{display:block;padding:9px 12px;border:1px solid var(--card-line);border-radius:4px;background:var(--card);color:var(--ink);user-select:all}
@media (max-width:800px){.lg-page{grid-template-columns:1fr;grid-template-rows:auto 1fr}.lg-side{padding:20px 14px;place-items:center start}.lg-art{width:190px}.lg-main{place-items:start center;padding:20px 14px}.lg-form{max-width:none;padding:22px 20px}}

/* ---- Server Doctor ---- */
.mode-cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:12px;margin-bottom:16px}
.mode-cards form{display:flex}
.mode-card{flex:1;display:flex;flex-direction:column;align-items:flex-start;justify-content:flex-start;gap:3px;text-align:left;padding:14px 16px;border:1px solid var(--card-line);border-radius:var(--r);background:var(--card);color:var(--ink);font:inherit;cursor:pointer}
.mode-card span{color:var(--ink-muted);font-size:13px}
.mode-card:hover{border-color:var(--link)}
.mode-card.on{border-color:var(--link);box-shadow:inset 0 0 0 1px var(--link)}
.mode-card.on b::after{content:" ✓";color:var(--link)}

/* ---- sliders: What's new and Security setup ---- */
.sl-track{display:grid;overflow:hidden}
.slide{grid-area:1/1;min-width:0;display:flex;flex-direction:column;visibility:hidden;opacity:0;transform:translateX(44px);transition:transform .28s var(--ease),opacity .2s,visibility 0s .28s}
.slide.past{transform:translateX(-44px)}
.slide.on{visibility:visible;opacity:1;transform:none;transition-delay:0s}
.sl-art{--card:var(--nav);display:grid;place-items:center;height:132px;background:var(--nav);color:var(--signal)}
.sl-art .tico{width:72px;height:72px}
.sl-body{padding:22px 28px 6px}
.sl-body h3{margin:0 0 6px;font-size:20px;font-weight:600;letter-spacing:-.01em}
.sl-body p{margin:0 0 12px;max-width:62ch}
.sl-body ul{margin:0 0 16px;padding-left:18px}.sl-body li{margin:5px 0}
.sl-links{display:flex;flex-wrap:wrap;gap:6px 14px;margin:0 0 16px;overflow-wrap:anywhere}
.sl-foot{display:flex;align-items:center;gap:8px;padding:14px 28px 20px}
.sl-dots{display:flex;flex-wrap:wrap;margin:0 auto 0 -8px}
.sl-dots button{width:22px;height:28px;padding:0;border:0;background:none;display:grid;place-items:center;cursor:pointer}
.sl-dots button::before{content:"";width:8px;height:8px;border-radius:4px;background:var(--card-line-2);transition:width .2s var(--ease)}
.sl-dots button[aria-current]::before{width:20px;background:var(--brand-2)}
.modal.news{max-width:560px!important;padding:0}
.sl-logo{position:absolute;left:0;top:8px;z-index:1;height:auto;padding:0 20px}.sl-logo .lg-full{height:30px}
.modal.news .close{color:#fff}.modal.news .close:hover{background:var(--nav-2);color:#fff}
.sl-page{display:grid;grid-template-columns:290px minmax(0,1fr);padding:0;overflow:hidden}
.sl-main{display:flex;flex-direction:column;min-width:0;border-left:1px solid var(--card-line)}
.sl-main .sl-track{flex:1}
.sl-rail{list-style:none;margin:0;padding:8px}
.sl-rail button{display:flex;align-items:center;gap:11px;width:100%;min-height:42px;padding:6px 10px;border:0;border-radius:var(--r);background:none;color:var(--ink);text-align:left;cursor:pointer}
.sl-rail button:hover{background:var(--surface-hover)}
.sl-rail button[aria-current]{background:var(--info-bg);font-weight:600}
.sl-rail i{flex:none;display:grid;place-items:center;width:24px;height:24px;border-radius:50%;border:1px solid var(--card-line-2);color:var(--ink-muted);font-style:normal;font-size:12.5px;font-weight:600}
.sl-rail .done i{border-color:transparent;background:var(--ok-bg);color:var(--ok)}
.sl-rail svg{width:15px;height:15px}.sl-rail small{margin-left:auto;color:var(--ink-muted);font-weight:400}
.sl-state{display:flex;align-items:flex-start;gap:9px;font-weight:600}.sl-state svg{width:18px;height:18px;margin-top:2px}
@media (max-width:800px){.sl-dots button{width:18px}.sl-dots button[aria-current]::before{width:14px}.sl-page{grid-template-columns:minmax(0,1fr)}.sl-rail{order:2;border-top:1px solid var(--card-line)}.sl-main{border-left:0}.sl-art{height:104px}.sl-body{padding:18px 18px 4px}.sl-foot{padding:12px 18px 16px}.sl-page .sl-dots{visibility:hidden}.sl-logo{padding:0 16px}.sl-logo .lg-full{height:22px}}

/* ---- motion: it answers what the person did, and stops when asked to ---- */
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes fade{from{opacity:0}}
@keyframes pop{from{opacity:0;transform:translateY(-6px) scale(.985)}}
@keyframes slide{from{transform:translateX(60px);opacity:0}}
@keyframes grow{from{transform:scaleX(0)}}
@view-transition{navigation:auto}
::view-transition-old(root),::view-transition-new(root){animation-duration:.16s}
@media (prefers-reduced-motion:reduce){
  *,::before,::after{animation-duration:.01ms!important;animation-iteration-count:1!important;transition-duration:.01ms!important;transition-delay:0s!important}
  .btn.busy::before,.jobcard .ring,.up-card li.now .dot{animation-duration:2.4s!important;animation-iteration-count:infinite!important}
  @view-transition{navigation:none}
}
@media print{.side,.topbar,.jobdock,.toasts{display:none}}
</style>{{end}}
`

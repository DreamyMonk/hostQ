package main

// The slides of What's new, and the pages of both sliders. See welcome.go.

var newsSlides = []NewsSlide{
	{Icon: "scan", Title: "The public part of hostQ is no longer root", Text: "hostQ now runs in two parts. The one that talks to the internet has almost no rights on the server.",
		Points: []string{"It cannot read the passwords or the files of your websites", "The part with root rights checks every sign-in itself", "If the panel freezes, it now starts again by itself", "Nothing to set up. It needs about 10 MB more memory"},
		Href:   "/security-setup", Button: "Open Security setup"},
	{Icon: "shield", Title: "PHP gets security fixes again", Text: "The place where Ubuntu servers got their PHP was shut down on 20 November 2026. Its maintainer has a new one.",
		Points: []string{"Press Apply on the Security Updates page to change to it", "Your PHP versions and settings stay", "Nothing changes until you press it", "Nginx now shows whether Ubuntu has added the fixes"},
		Href:   "/security-updates", Button: "Open Security Updates"},
	{Icon: "alerts", Title: "hostQ writes to you when something is wrong", Text: "You no longer have to open the panel to find out that a backup failed or the disk is full.",
		Points: []string{"By Telegram or email, set up in a few minutes", "Off until you turn it on", "Also notices backups that were never made", "At most 6 messages in an hour"},
		Href:   "/alerts", Button: "Set up alerts"},
	{Icon: "doctor", Title: "The server repairs itself", Text: "Server Doctor looks every minute whether the web server, PHP and the database are working.",
		Points: []string{"Automatic: starts again what crashed, and clears a full disk", "Ask first: shows the problem and waits for you", "Off: does not look at all", "It never touches the files and databases of your websites"},
		Href:   "/server-doctor", Button: "Choose how it works"},
	{Icon: "adverts", Title: "Visitors from adverts wait less", Text: "Google and Facebook add a code to every link. Until now each of those visitors got a page that was made from nothing.",
		Points: []string{"They now get the stored page, like everybody else", "Google Analytics and advert reports still see the code", "Updates are now signed, and a changed one is not installed"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "scan", Title: "A hacked website stays alone", Text: "Every new website has its own Linux user, so it cannot read the files and passwords of the others.",
		Points: []string{"One button separates the websites that you already have", "Lock code: WordPress can read its code but not change it", "PHP files among the uploads do not run", "Guessing WordPress passwords is slowed down"},
		Href:   "/security-setup", Button: "Open Security setup"},
	{Icon: "cache", Title: "Stored pages are much faster", Text: "WordPress pages are compressed once instead of for every visitor.",
		Points: []string{"Only the pages that changed are made again", "The page cache fills itself after it was cleared", "Smaller copies of pictures (WebP), if you turn them on", "Tuning divides the memory of this server"},
		Href:   "/performance", Button: "Open Performance"},
	{Icon: "ssl", Title: "Safer to sign in", Text: "The panel uses HTTPS from the first start.",
		Points: []string{"Two-step login: your password and a code from your phone", "Signing out ends the session on the server too", "hostQ looks for updates only when you ask, and never installs one by itself"},
		Href:   "/account#two-step", Button: "Set up two-step login"},
}

const welcomeTemplates = `
{{define "slidefoot"}}<div class="sl-foot"><div class="sl-dots"></div><button type="button" class="btn" data-sl="back">Back</button><button type="button" class="btn primary" data-sl="next">Next</button></div>{{end}}

{{define "news"}}<div class="modal-bg mid show" id="news"><div class="modal news" role="dialog" aria-label="What is new in hostQ"><div class="brand sl-logo">{{template "logo" .}}</div><div data-slides="0">
  <div class="sl-track">{{range .News}}<section class="slide"><div class="sl-art">{{tico .Icon}}</div><div class="sl-body">
    <h3>{{.Title}}</h3><p class="muted">{{.Text}}</p>
    <ul>{{range .Points}}<li>{{.}}</li>{{end}}</ul>
    <p><a href="{{.Href}}">{{.Button}}</a></p></div></section>{{end}}</div>
  {{template "slidefoot"}}</div></div></div>{{end}}

{{define "secsetup"}}
<div class="page-head"><div><h1>Security setup</h1><p>{{if eq .Done .Needed}}All {{.Needed}} steps are done.{{else}}{{.Done}} of {{.Needed}} steps are done.{{end}} Nothing changes until you do it yourself.</p></div></div>
<div class="card sl-page" data-slides="{{.First}}">
  <ol class="sl-rail">{{range $i, $s := .Steps}}<li{{if .Done}} class="done"{{end}}><button type="button" data-go><i>{{if .Done}}{{icon "check"}}{{else}}{{add $i 1}}{{end}}</i><span>{{.Name}}</span>{{if .Optional}}<small>Optional</small>{{end}}</button></li>{{end}}</ol>
  <div class="sl-main"><div class="sl-track">{{range .Steps}}<section class="slide"><div class="sl-art">{{tico .Icon}}</div><div class="sl-body">
    <h3>{{.Name}}</h3><p>{{.Why}}</p>
    <p class="sl-state"><span class="{{if .Done}}ok{{else if .Optional}}muted{{else}}warn{{end}}">{{if .Done}}{{icon "check"}}{{else}}{{icon "info"}}{{end}}</span><span>{{.State}}</span></p>
    {{if .Links}}<div class="sl-links">{{range .Links}}<a href="{{.Href}}">{{.Name}}</a>{{end}}</div>{{end}}
    {{if .Href}}<p><a class="btn{{if not .Done}} primary{{end}}" href="{{.Href}}">{{if .Done}}Look at it{{else}}{{.Button}}{{end}}</a></p>{{end}}</div></section>{{end}}</div>
  {{template "slidefoot"}}</div>
</div>
<p class="muted">No list makes a server unbreakable. Keep WordPress and its plugins up to date, and use a password that you use nowhere else.</p>
{{end}}
`

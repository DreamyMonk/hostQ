package panel

// The slides of What's new, and the pages of both sliders. See welcome.go.

var newsSlides = []NewsSlide{
	{Icon: "scan", Title: "A filter against attacks", Text: "hostQ can refuse harmful requests to your websites and block the addresses that keep trying.",
		Points: []string{"Off until you turn it on, for one website or for all", "If too many visitors come at once, new ones see a check for about a second. Stored pages stay open", "The new page Attacks shows what happened on all websites", "A basic protection: keep WordPress and its plugins up to date"},
		Href:   "/attacks", Button: "Open Attacks"},
	{Icon: "usage", Title: "Everything at a glance", Text: "The panel looks calmer and answers faster.",
		Points: []string{"Home shows the processor and the memory of this server", "Long warnings are one line, with Why? for the rest", "Switches save at once, without loading the page again", "The bell shows what happened, also by itself"},
		Href:   "/", Button: "Look at Home"},
	{Icon: "redis", Title: "Redis for one website", Text: "A website can have its own Redis, which no other website can open.",
		Points: []string{"Helps shops, forums and busy admin areas. A small blog does not need it", "Off until you turn it on, on the page Caching of a website", "hostQ connects WordPress for you", "If it stops, hostQ keeps the website online"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "ssl", Title: "Two-step login for customers", Text: "Customers can now ask for a code from their phone at every sign-in, as you can.",
		Points: []string{"They turn it on under Password & Login", "If someone loses the phone, press Lost phone on the page Customers", "A restore now names files that are newer than the backup, which helps after a break-in", "Updates are built with a current version of Go"},
		Href:   "/customers", Button: "Open Customers"},
	{Icon: "scan", Title: "The public part of hostQ is no longer root", Text: "hostQ now runs in two parts. The one that talks to the internet has almost no rights on the server.",
		Points: []string{"It cannot read the passwords or the files of your websites", "The part with root rights checks every sign-in itself", "If the panel freezes, it now starts again by itself", "Nothing to set up. It needs about 10 MB more memory"},
		Href:   "/security-setup", Button: "Open Security setup"},
	{Icon: "php", Title: "PHP gets security fixes again", Text: "The place where Ubuntu servers got their PHP was shut down on 20 November 2026. Its maintainer has a new one.",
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

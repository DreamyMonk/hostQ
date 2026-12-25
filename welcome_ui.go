package main

// The slides of What's new, and the pages of both sliders. See welcome.go.

var newsSlides = []NewsSlide{
	{Icon: "scan", Title: "A hacked website stays alone", Text: "Every new website has its own Linux user, so it cannot read the files and passwords of the others.",
		Points: []string{"One button separates the websites that you already have", "Lock code: WordPress can read its code but not change it", "PHP files among the uploads do not run", "Guessing WordPress passwords is slowed down"},
		Href:   "/security-setup", Button: "Open Security setup"},
	{Icon: "cache", Title: "Stored pages are much faster", Text: "WordPress pages are compressed once instead of for every visitor.",
		Points: []string{"Only the pages that changed are made again", "The page cache fills itself after it was cleared", "Smaller copies of pictures (WebP), if you turn them on", "Tuning divides the memory of this server"},
		Href:   "/performance", Button: "Open Performance"},
	{Icon: "domains", Title: "Everything about a website in one place", Text: "Open a website to find its files, databases, PHP, scheduled tasks and WordPress.",
		Points: []string{"Site Doctor finds the usual problems and offers a button for each fix", "Cloudflare: DNS, HTTPS mode, page caching and Under Attack mode", "SFTP logins that reach only that website", "Planned WordPress posts appear on time"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "usage", Title: "More for your customers", Text: "Give somebody a login for their own websites, and choose how much they can do.",
		Points: []string{"Files, databases, WordPress, PHP and domains, if you allow it", "Limits for disk space, traffic and the number of websites", "Website shows one website, Admin shows the server"},
		Href:   "/customers", Button: "Open Customers"},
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

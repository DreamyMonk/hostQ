package panel

const alertTemplates = `
{{define "alerts"}}
<div class="page-head"><div><h1>Alerts</h1><p>hostQ writes to you when something needs you. Off until you set it up.</p></div>
  {{if or .MailOn .ChatOn}}<div class="actions"><form method="post" action="/alerts" data-busy="Sending…"><button class="btn" name="action" value="test">{{icon "mail"}} Send a test</button></form></div>{{end}}</div>

{{if .HealOff}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>Server Doctor is off.</b> You only get alerts about backups, because nobody looks after the services.</div><a class="btn" href="/server-doctor">Open Server Doctor</a></div>{{end}}
{{range .Open}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Title}}.</b> Since {{.Since.Format "Jan 2, 15:04"}}. {{.Text}}</div></div>{{end}}

<div class="pk-box"><div class="pk-box-h">Telegram {{if .ChatOn}}{{if .A.Chat.Err}}<span class="badge bad">Not working</span>{{else}}<span class="badge ok">On</span>{{end}}{{end}}</div><div class="pk-box-b">
  {{if .ChatOn}}
    {{with .A.Chat.Err}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>The last message did not arrive.</b> {{.}}</div></div>{{end}}
    <p style="margin-top:0">@{{.A.Chat.Bot}} writes to <b>{{if .A.Chat.Name}}{{.A.Chat.Name}}{{else}}your chat{{end}}</b>.</p>
    <form method="post" action="/alerts" data-confirm="Stop the messages in Telegram? hostQ forgets the token."><button class="btn danger" name="action" value="chat-off">Turn off</button></form>
  {{else if .ChatHalf}}
    <p style="margin-top:0"><b>One step is left.</b> Open your bot, press <b>Start</b> there, and come back.</p>
    <div class="actions"><a class="btn primary" href="{{.A.Chat.Link}}" target="_blank" rel="noopener noreferrer">Open @{{.A.Chat.Bot}}</a>
      <form method="post" action="/alerts" data-busy="Looking…"><button class="btn" name="action" value="chat-find">I pressed Start</button></form>
      <form method="post" action="/alerts"><button class="btn" name="action" value="chat-off">Cancel</button></form></div>
    <p class="muted" style="margin-bottom:0">No Telegram on this device? Send this to @{{.A.Chat.Bot}}: <span class="mono">/start {{.A.Chat.Code}}</span></p>
  {{else}}
    <p style="margin-top:0">Free, and it works on servers that cannot send email.</p>
    <ol class="steps"><li>In Telegram, open <a href="https://t.me/BotFather" target="_blank" rel="noopener noreferrer">@BotFather</a> and send <span class="mono">/newbot</span>.</li><li>Choose a name. BotFather gives you a token.</li><li>Paste the token here.</li></ol>
    <form method="post" action="/alerts" autocomplete="off" data-busy="Asking Telegram…"><div class="row"><div class="field"><label for="al-token">Token of the bot</label><input class="input mono" type="password" id="al-token" name="token" required autocomplete="off" spellcheck="false"></div></div>
      <button class="btn primary" name="action" value="chat-token">Next</button></form>
  {{end}}</div></div>

<div class="pk-box"><div class="pk-box-h">Email {{if .MailOn}}{{if .A.Mail.Err}}<span class="badge bad">Not working</span>{{else}}<span class="badge ok">On</span>{{end}}{{end}}</div><div class="pk-box-b">
  {{with .A.Mail.Err}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>The last message did not arrive.</b> {{.}}</div></div>{{end}}
  <p style="margin-top:0">hostQ sends through the mail account that you enter, for example at Gmail or Brevo.</p>
  <form method="post" action="/alerts" autocomplete="off" data-busy="Sending a test…" data-hint="This can take half a minute.">
    <div class="row"><div class="field"><label for="al-to">Send alerts to</label><input class="input" type="email" id="al-to" name="to" value="{{.A.Mail.To}}" required placeholder="you@example.com"></div>
      <div class="field"><label for="al-from">Sender <span class="muted">(empty: the user name)</span></label><input class="input" type="email" id="al-from" name="from" value="{{.A.Mail.From}}"></div></div>
    <div class="row"><div class="field"><label for="al-host">Mail server</label><input class="input mono" id="al-host" name="host" value="{{.A.Mail.Host}}" required placeholder="smtp.gmail.com" spellcheck="false"></div>
      <div class="field"><label for="al-port">Port</label><select class="input" id="al-port" name="port">{{range .Ports}}<option{{if eq . $.A.Mail.Port}} selected{{end}}>{{.}}</option>{{end}}</select></div></div>
    <div class="row"><div class="field"><label for="al-user">User name</label><input class="input" id="al-user" name="user" value="{{.A.Mail.User}}" autocomplete="off" spellcheck="false"></div>
      <div class="field"><label for="al-pass">Password</label><input class="input" type="password" id="al-pass" name="pass" autocomplete="new-password"{{if .A.Mail.User}} placeholder="Unchanged"{{end}}></div></div>
    <p class="muted">Gmail and others want an <b>app password</b> instead of your normal one. Many hosting companies, such as DigitalOcean, block ports 587 and 465. Then use 2525 if your mail service offers it, or Telegram.</p>
    <button class="btn primary" name="action" value="mail-save">Send a test and save</button></form>
  {{if .MailOn}}<form method="post" action="/alerts" style="margin-top:10px" data-confirm="Stop the emails? hostQ forgets the password."><button class="btn danger" name="action" value="mail-off">Turn off</button></form>{{end}}
</div></div>

<div class="pk-box"><div class="pk-box-h">When it writes</div><div class="pk-box-b">
  <ul style="margin-top:0"><li>A service has stopped or does not answer, and could not be repaired</li><li>The disk is almost full, or the memory ran out</li><li>A backup failed, was not copied off this server, or was not made for days</li><li>A certificate was not renewed</li><li>All of this works again</li></ul>
  <form method="post" action="/alerts"><input type="hidden" name="action" value="repairs"><p>{{if .A.Quiet}}You do not hear about problems that hostQ repaired by itself. <button class="btn mini" name="value" value="1">Tell me too</button>{{else}}You also hear about problems that hostQ repaired by itself. <button class="btn mini" name="value" value="0">Only what needs me</button>{{end}}</p></form>
  <p>A problem is told after about two minutes, then once a day until it is gone. There are at most 6 messages in an hour.</p>
  <p style="margin-bottom:0"><b>If the whole server is off, it cannot write.</b> For that, use a free service that opens your website from outside every few minutes.</p></div></div>

<div class="pk-box"><div class="pk-box-h">What leaves this server</div><div class="pk-box-b muted">The name of the server ({{.Server}}), names of websites, and what is wrong. It goes only to the mail server and the chat above. The password and the token are in a file that only the system administrator can read.</div></div>
{{end}}
`

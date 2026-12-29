# Security

hostQ is beta software, and a part of it runs as root. This page says what it does to protect
a server, and what it does not do. The checklist for running it in production is
in [SECURITY_PRODUCTION.md](SECURITY_PRODUCTION.md).

## Report a vulnerability

Please report it privately: open the repository's
[Security page](https://github.com/DreamyMonk/hostQ/security) and choose **Report
a vulnerability**. Do not open a public issue, and do not test on servers that
are not yours.

Helpful to include: the hostQ version, the steps, and what an attacker gains.
**Help & Diagnostics** in the panel makes a report without private data.

Fixes go into the newest release only. There is no bug bounty.

## Who can do what

| Who | Rights |
|---|---|
| Administrator | Everything. The part of the panel that does the work is root, so this password controls the server. |
| Customer | Only the websites given to them, and only what the README lists under Customers. |
| A website's code | Its own Linux user. Websites made before v0.20.0 share `www-data` until you separate them. |
| Visitors | The websites, and the sign-in page if they can reach the panel. |

- The panel runs in two parts. The one that talks to the internet is the user
  `hostq-web`. It has no root rights and cannot get any, and it cannot read
  `/etc/hostq`. The other part is root. It listens only on a private socket on the
  same server, and it checks the password and every session itself.
- This does not help against somebody who has the administrator's password. If the
  public part is ever taken over, it can also read what passes through it, such as
  the password of somebody who signs in at that time.
- Programs that run a website's code (WP-CLI, Composer, Artisan) never run as
  root. The file manager works with the website's file rights.
- Every new website has its own Linux user and cannot read the files of the others.
  Websites made before v0.20.0 share `www-data`: they can read and change each
  other's files, and their code can also reach the PHP of separated websites.
  **Websites & Domains** has a button that separates all of them. Use it
  if your websites belong to different people.
- phpMyAdmin has its own Linux user too. Only the panel can reach it, for people
  who are signed in. Websites cannot, and Nginx does not serve it.
- Redis can be turned on for one website, under **Caching**. That one runs as the user
  of the website, and the others cannot open it. The shared Redis has no password: if you
  start it, every website can read and change what the others keep in it.
- PHP files among the uploads do not run, password guessing on WordPress is slowed
  down, and new websites cannot start programs on the server. **Lock code** also stops
  a WordPress website from changing its own code. None of this protects the database
  of a website that somebody has taken over.
- The **attack filter** can be turned on for each website. It is a basic list of what only
  attackers send, with limits, and not a full web application firewall. Before it blocks an
  address it asks DNS whether that belongs to a search engine.

## Signing in

- Passwords are stored as bcrypt hashes. The installer makes the first one.
- Two-step login with an authenticator app is available for the administrator.
  Customers can turn it on for themselves, under **Password & Login**.
- Sessions are signed cookies that end after a day, when you sign out, or when
  the password changes.
- After 10 wrong tries, an address waits 15 minutes. Many tries from many addresses
  are slowed down together.
- An allowlist can limit the administrator pages to your addresses.
- The panel accepts forms only from its own pages, and browsers run only the
  scripts that the panel itself put in a page.

## HTTPS

The setup port speaks HTTPS from the first start, with a certificate that the
server makes itself. Browsers warn about it. Compare its fingerprint with
`sudo hostq fingerprint`. Then give the panel a hostname with a Let's Encrypt
certificate and close the setup port.

## No telemetry

hostQ contains no analytics, crash reporting or tracking, and sends its makers
nothing. By itself it does not even look for updates.

It contacts other servers only for something you asked for:

| When | Whom |
|---|---|
| You check for updates, or turned on "Tell me about new versions" | GitHub, for the list of releases |
| You install or update software | The servers of your system (Ubuntu, Debian, Rocky Linux or AlmaLinux), PHP, MariaDB, WordPress and Composer, and for hostQ itself GitHub and Google, who make Go |
| You request a certificate, and when it renews | Let's Encrypt |
| You set up a backup destination | That storage service |
| You connect a website to Cloudflare | Cloudflare, for that website |
| You set up alerts | Telegram or your mail server, with the name of the server, names of websites and what is wrong |

GitHub and the others see your server's IP address then, as with any download.
WordPress and its plugins, the operating system and Certbot have their own rules
and may contact their makers themselves.

## What security patching covers

- **Security Updates** compares the installed Nginx, PHP and OpenSSL with a list
  of known problems that comes with each hostQ release, and checks risky settings.
- When you press **Apply**, it installs the newest packages that your system's
  package sources offer and applies the hardening settings. If PHP still comes
  from `ppa:ondrej/php`, which gets no more fixes, it changes that source to the
  maintainer's new one and checks its signing key first.
- Problems that became known after your hostQ release are not in the list. No
  tool can fix a vulnerability before a patch exists.
- WordPress core, plugins, themes and your own code are not covered.
- Releases are signed with a key that is not on GitHub, and the updater refuses what
  that key did not sign. The finished programs are part of this: anybody can build the
  same files from the source with `scripts/build-release.sh` and compare them.
- hostQ installs nothing on its own. Your system may install its own
  security patches. The **Updates** page shows whether yours does.

## Known limits

- One password and one phone control the whole server. Keep the panel behind a
  hostname with HTTPS, and use the allowlist if your address does not change.
- The first install checks the same signature. The script that does it comes from
  GitHub over HTTPS, so there you trust GitHub, as with `git clone`.
- The scrubber for diagnostics is careful, not perfect. Read a report before you
  post it.
- An independent audit has not been done yet. The README lists
  [what the project checked itself](README.md#security-audit).

# Performance and memory

hostQ can divide a server's memory between PHP, MariaDB, Redis, Nginx and
itself, so that they fit together. With many websites on a small server, all limits
together can still be more than there is. The page Performance shows the sum. This
matters most on a server with 1 GB.

## Use it

In the panel: **Performance** in the menu. In the console:

```bash
sudo hostq tune --check   # show the plan, change nothing
sudo hostq tune           # apply it
sudo hostq tune --undo    # go back
sudo hostq tune --night on   # change the PHP limits of websites at night, see below
```

- A **new server** is tuned by the installer (`HOSTQ_TUNE=false` skips this).
- A **server that already runs** is never tuned by itself, also not by an update.
- After you change the size of the server, run it again. Home reminds you.
- PHP and MariaDB restart. Websites may show an error for a few seconds.

## The plan

These are the starting points. Redis and Apache only count when installed.

| Memory | MariaDB pool | OPcache | Redis | Kept for the system | PHP starts workers |
|---|---|---|---|---|---|
| below 700 MB | 48 MB | from 32 MB | 24 MB | 150 MB | when a visitor comes |
| 1 GB | 128 MB | from 64 MB | 64 MB | 200 MB | when a visitor comes |
| 2 GB | 384 MB | from 128 MB | 128 MB | 320 MB | when a visitor comes |
| 4 GB | 1024 MB | from 192 MB | 256 MB | 550 MB | some wait ready |
| 6 GB and more | 28% | from 256 MB | 6%, up to 2 GB | 300 MB and 10% | some wait ready |

**OPcache grows with the websites.** One WordPress needs about 20 MB for its
compiled code. When there is no room, every later website is compiled again for
each visitor. So hostQ plans 24 MB for each website, up to a quarter of the memory
and 512 MB, as long as enough PHP workers are left.

What is left goes to PHP workers, at about 56 MB each and at most 20 for each
processor core. PHP versions with more websites get more of them. If a small
server runs so much that not even one worker for each PHP version is left, the
database pool shrinks first. If it still does not fit, hostQ says so.

## PHP limits of websites

A website with a user of its own, as every new one has, also has PHP workers of its own:
2 to 5, depending on the memory. They only run while visitors come. That number is a
limit: the next visitor waits a moment, and one busy website cannot stop the others.

The page **Performance** compares these limits with what happened in the last seven days:

- A website whose visitors had to wait in **five minutes or more** gets half as many again, as
  long as there is memory and the database has a connection for each worker. It gets at
  most eight for each processor core, because more would only wait for the same core.
- When all limits together are more than the memory, websites that were quiet give some
  back, down to two. A busy website never gets less than it has, and can always go back
  up to the usual number.
- After a limit was raised, only what happened with the new one counts, and the website
  keeps it for at least a month.

Nothing changes until you press **Use these limits**, or run `sudo hostq tune`. Home tells
you when it would help. PHP then reads its settings again and gives running pages up to
five seconds to finish. The database is not touched.

If you want hostQ to do this by itself, press **Do this every night**. It is off until
then. Between 3 and 5 at night it changes only these limits, only if a website needs
it, and writes it in the activity log.

To know this, hostQ asks Linux every ten seconds whether visitors wait for PHP. That takes
a few milliseconds, the websites notice nothing, and nothing leaves the server.

## What it changes

Everything goes into files of its own. Two lines are changed in packaged files,
marked with "hostQ", and `--undo` turns them back.

| Part | File |
|---|---|
| PHP workers | `/etc/php/X/fpm/pool.d/zz-hostq-tuning.conf` |
| OPcache | `/etc/php/X/fpm/conf.d/99-hostq-tuning.ini` |
| MariaDB | `/etc/mysql/mariadb.conf.d/zz-hostq-tuning.cnf` |
| Nginx | `/etc/nginx/conf.d/hostq-tuning.conf`, `/etc/nginx/modules-enabled/99-hostq-tuning.conf`, and `worker_connections` in `nginx.conf` |
| Redis | `/etc/redis/hostq-tuning.conf`, and one `include` line in `redis.conf` |
| Apache | `/etc/apache2/conf-enabled/hostq-tuning.conf` |
| Linux | `/etc/sysctl.d/60-hostq-tuning.conf`, `/etc/modules-load.d/hostq-tuning.conf` |
| Out of memory | `hostq-tuning.conf` in the systemd folders of MariaDB and PHP |

- **Each part is checked by itself.** hostQ writes the files, runs the test of
  the program (`nginx -t`, `php-fpm -t` and so on), applies them, and for PHP and
  MariaDB looks whether they still run. If a step fails, that part gets its old
  files back.
- **Your own settings win.** What you set in the other files of MariaDB, Nginx,
  PHP, Redis or Linux is left alone. A `www.conf` with your own numbers stays in
  charge of its pool. The Apache limits are the exception: they are always set.
- **Copies** of changed files are in `/var/backups/hostq/tuning-*` (the last five).
- **Room for connections.** The firewall remembers each connection. With 1 GB,
  Linux has room for 8,192 of them and keeps closed ones for two minutes, so at
  about 70 new visitors a second it turns people away while the processor idles.
  hostQ makes room for 65,536 and forgets closed ones after 30 seconds.
- **PHP versions that nothing uses are switched off.** They start when a website
  needs them. phpMyAdmin runs on the version that most websites use, so it does
  not keep another one running.

Left alone on purpose:

- `innodb_flush_log_at_trx_commit` stays at 1. Another value is faster, but a
  crash can lose the last orders.
- `skip_name_resolve` stays off. Database users here are made for `localhost`, and
  apps that connect to `127.0.0.1` would be refused.
- The PHP JIT compiler stays off. It helps calculations, not websites that wait
  for a database.

Redis throws out the oldest entries when it is full. If a website keeps its queue
or sessions in Redis, only entries with an expiry date may go, so no work is lost.

## Page cache

A new WordPress website starts with the page cache on. Each page is kept for one
minute, so a change is soon visible, and **Clear cache** shows it at once. For all
other websites, and those that existed before, the page cache is off until you turn
it on; pages are then kept for ten minutes. With the page cache:

- Only visitors without personal cookies get stored pages. hostQ knows the
  cookies of common statistics, adverts and cookie notices; any other cookie means
  that the page is made fresh. That is slower for a few visitors, and never shows
  one person's page to another.
- Cart, checkout, account, login and admin addresses are never stored.
- Visitors from adverts and newsletters get the stored page too. Google, Facebook and
  others add a code to every link (`gclid`, `fbclid`, `utm_source` and so on), which
  would otherwise make each of those addresses a new page. hostQ leaves the code out
  when it looks for the page. The browser keeps it, so statistics that run in the
  browser still see it. Measured on the test server: 5 ms instead of about 120 ms.
- When a stored page runs out, one visitor's request renews it and the others get
  the old one meanwhile. The same happens when PHP fails.

- **Pages are compressed once.** Nginx would compress a stored page again for each
  visitor, which takes most of the time that such a page costs. For WordPress, hostQ
  stores the compressed page instead. This is left out when a cache plugin with an
  `advanced-cache.php` is active, because such plugins compress pages themselves.
- **Style sheets and scripts are compressed once** too, for all websites on Nginx.
  A changed file is noticed within three seconds.
- **The store is filled again after clearing.** hostQ opens the front page and up
  to 24 pages that it links to, one at a time and with pauses. It does this on the
  server itself and only after a clearing, not when a page simply runs out.

Websites made before this version get these rules when you press **Refresh all
websites** on the Websites page, or with `sudo hostq rebuild`.

### Smart clearing

The overview of a WordPress website has a line **Caching** in its health list. It tells you
when this is off or when its plugin is missing, with a button that puts it right. The X
closes such a hint for good.

With WordPress, pages can stay stored for up to six hours. It is on for new WordPress
websites; for others, turn it on under **Caching**. hostQ then puts one small file into
WordPress, `wp-content/mu-plugins/hostq-cache.php`, which does three things:

- It tells hostQ which pages changed. After an edit, only that page, the front page and
  the lists it is in are cleared. A new post, or another title, menu, theme or setting,
  can show on every page, so all pages of the website are cleared.
- It adds **Clear cache** to the top bar, for administrators and editors.
- It lets only plain pages stay for hours. Searches, addresses with a query, and pages
  that send cookies or cache rules of their own keep the short time.

A change reaches visitors within about two seconds, and hostQ opens the cleared pages
again so that nobody waits. WooCommerce prices and stock are included.

**Safe when something is missing.** If the file is deleted or hostQ does not run, new
pages are kept only for the short time again. Pages that were stored for hours before
that can stay until their time is over; **Clear cache** in hostQ removes them.

**Not noticed:** changes made directly in the database, and files of a plugin changed
over SFTP. Press **Clear cache** after those. Files of the theme are checked every five
minutes. WordPress networks (multisite) keep the short time.

The file sends nothing over the network and holds no password. It leaves a note in
`/var/lib/hostq-cache/`, in a folder that only its own website and hostQ can open. To switch
it off by hand, put `define('HOSTQ_CACHE', false);` into `wp-config.php`.

## Find what slows WordPress down

Open a website, then **WordPress → Speed** and press **Check now**. hostQ makes the front
page four times without the page cache and shows:

- how long it took, and how much of that each plugin needed
- how much data WordPress loads for every page, and the largest parts of it
- expired data and old versions of pages that can go
- which caches are off

Only the front page is measured, so a plugin that is slow in the basket of a shop does not
show. For the measuring, hostQ puts one file into `wp-content/mu-plugins/` and removes it
after some seconds. It answers only hostQ. Visitors notice nothing.

**Clean** makes a backup first. Then it deletes expired data, and old versions of pages
except the newest 10 of each. Pages, comments and settings are not touched.

**Your choice** has three switches. They are off until you turn them on:

| Switch | What it does |
|---|---|
| No emoji script | Leaves out a script that only very old browsers need |
| Fewer requests from the admin area | Open admin pages ask the server every two minutes. Notices come later, such as that somebody else edits the same page |
| Keep 10 old versions of a page | WordPress otherwise keeps every version that was ever saved |

They are in the file `wp-content/mu-plugins/hostq-speed.php`, which hostQ removes when all
are off. hostQ does not combine or delay scripts and styles, because that often breaks
shops and page builders.

## Smaller pictures (WebP)

Off until you turn it on under **Caching** on the page of a website. hostQ then
makes a smaller copy of each JPG and PNG picture, and Nginx gives it to browsers
that can show it.

- Your own files are never changed. The copies are in `.hostq-webp` in the folder
  of the website, and turning this off deletes them.
- New and changed pictures follow within ten minutes. The work has the lowest
  priority and stops while the disk is more than 90% full.
- PNG copies look exactly the same. JPG copies are made with quality 82, so very
  small differences are possible.
- Left out: pictures under 4 KB or over 13 million pixels, animations, other colour
  profiles than sRGB, and copies that would save less than 10%.
- Visitors who come through Cloudflare get the originals, because Cloudflare would
  mix up the two kinds. Websites on Apache cannot use this.

The copies need disk space of their own.

## Planned posts in WordPress

WordPress looks for due work, such as a planned post, only when a page is made.
With stored pages or few visitors that can be late, so hostQ opens `wp-cron.php` of
every active WordPress website on this server every five minutes. When there is
nothing to do, that takes about 0.03 seconds of CPU time.

## Measure it

Results are in the [README](../README.md#benchmarks), and compared with other panels in
[Comparison](COMPARISON.md). These commands give comparable numbers. Do it on a
test server, once before and once after `sudo hostq tune`, each time after a
restart and five quiet minutes.

**Memory**

```bash
free -m
ps -eo rss,comm --sort=-rss | head -n 15
systemd-cgtop -b -n 1 -m | head -n 15
```

`ps` counts memory that PHP workers share once for each worker, so its sum is too
high. The Performance page counts it once.

**Load.** Install [k6](https://k6.io) on another computer, not on the server, and
save this as `load.js`:

```js
import http from 'k6/http';
import { check } from 'k6';

// CACHED=1: a new visitor each time. Otherwise a cookie makes PHP do the work.
const params = __ENV.CACHED ? {} : { headers: { Cookie: 'hostq_test=1' } };

export const options = { vus: Number(__ENV.VUS || 20), duration: '60s' };

export default function () {
  const r = http.get(__ENV.URL, params);
  check(r, { 'status is 200': (x) => x.status === 200 });
}
```

```bash
k6 run -e URL=https://example.com/ -e CACHED=1 -e VUS=50 load.js   # page cache on
k6 run -e URL=https://example.com/ -e VUS=10 load.js               # PHP and database
k6 run -e URL=https://example.com/ -e VUS=25 load.js
```

Note `http_reqs` (requests per second), `http_req_duration p(95)` and the failed
checks. Raise `VUS` until checks fail: that is what the server can take.

**Afterwards**

```bash
sudo nginx -t
sudo dmesg -T | grep -i -E 'out of memory|oom-kill'   # should print nothing
sudo grep -h 'max_children' /var/log/php*-fpm.log     # PHP had no free worker
```

Lines about `max_children` under heavy load are expected: visitors then wait a
moment instead of the server running out of memory. A separated website has a limit
of its own (2 visitors in PHP at once with 1 GB of memory, 5 from about 2.3 GB), so
a busy website does not stop the others. If you see them on normal
days, the server is too small for its websites.

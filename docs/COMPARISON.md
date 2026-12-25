# hostQ compared with CloudPanel, HestiaCP and CyberPanel

Measured on 24 and 25 December 2026. **These tests were made by the hostQ project
itself.** Everything needed to repeat them is below, and the places where another
panel wins are named.

## In short

- **WordPress pages that PHP has to make:** hostQ was the fastest of the four, by
  9 to 32% after correcting for the processor.
- **Stored pages:** hostQ and CyberPanel are far ahead of the other two. After
  correcting for the processor, CyberPanel is the fastest.
- **Memory at rest:** HestiaCP needs the least (433 MB), then hostQ (about 460 MB).
- hostQ was **improved during this comparison**. Its first result for stored pages was
  437 per second; the reason was found and fixed. Both numbers are in the tables.
  The other panels were tested as they come and may have room for improvement too.

## The servers

Four new cloud servers of the same kind and in the same city: 1 shared vCPU, 1 GB of
RAM (961 MB usable), 24 GB of disk, Ubuntu 24.04. Each panel was installed with its own
installer on an empty server.

| Panel | Version and choices |
|---|---|
| hostQ | beta of 25 December 2026, Nginx, MariaDB 12.3 |
| HestiaCP | 1.10.11, Nginx without Apache, MariaDB 12.3, no mail, DNS, FTP or antivirus |
| CloudPanel | 2.5.4, Nginx with Varnish 7.5, MariaDB 10.11 |
| CyberPanel | 3.0 build 22, OpenLiteSpeed 2.5.8, MariaDB 10.11, minimal mode, LiteSpeed Cache plugin |

CloudPanel asks for at least 2 GB of RAM, the others for 1 GB. It is included because
all four were to run on the same server, but **a larger server would suit it better**.

**The website** was the same on all four: WordPress 7.2 with its standard theme, 30
posts and 5 pages, no extra plugins, PHP 8.4, the same HTTPS certificate, HTTP/1.1 and
gzip. The front page has 140 KB, about 25 KB compressed.

## Memory and installation

Memory five minutes after a restart, with this website and no visitors:

| Panel | Used at rest | Lowest free memory under load | Installation | Disk used after it |
|---|---|---|---|---|
| HestiaCP | 433 MB | 364 MB | 3 min 52 s | 4.5 GB |
| **hostQ** | 456 to 464 MB | 431 MB | not measured | 5.7 GB, with three more test websites |
| CyberPanel | 509 MB | 284 MB | 13 min 17 s | 8.5 GB |
| CloudPanel | 715 MB | 101 MB | 10 min 14 s | 6.6 GB |

HestiaCP was installed without its mail, DNS, FTP and antivirus parts, and CyberPanel in
its minimal mode. With them they need more. An empty Ubuntu server used 289 MB.

## Pages that PHP has to make

The page cache of every panel was off. This is what signed-in visitors, shops and
baskets get. Medians of six rounds.

### One visitor at a time

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| **hostQ** | 8.1 | 8.6 | 115 ms | 370 ms | 6.7 to 8.7 |
| CloudPanel | 6.5 | 7.8 | 145 ms | 201 ms | 6.2 to 7.4 |
| CyberPanel (OpenLiteSpeed) | 5.5 | 6.7 | 166 ms | 780 ms | 5.1 to 6.1 |
| HestiaCP | 5.9 | 6.2 | 162 ms | 473 ms | 3.9 to 6.1 |

### 10 visitors at once

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| **hostQ** | 7.0 | 7.0 | 1.4 s | 2.0 s | 6.3 to 7.5 |
| CloudPanel | 5.1 | 5.8 | 1.8 s | 2.2 s | 5.0 to 6.6 |
| CyberPanel (OpenLiteSpeed) | 5.0 | 5.6 | 1.9 s | 2.3 s | 4.2 to 5.0 |
| HestiaCP | 4.7 | 5.2 | 1.7 s | 3.3 s | 4.7 to 5.3 |

### 50 visitors at once

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| **hostQ** | 7.6 | 7.9 | 6.1 s | 6.6 s | 6.6 to 7.8 |
| CyberPanel (OpenLiteSpeed) | 4.7 | 6.0 | 8.1 s | 10.3 s | 4.7 to 5.3 |
| HestiaCP | 5.0 | 5.9 | 8.3 s | 10.7 s | 4.3 to 5.3 |
| CloudPanel | 3.5 | 4.0 | 7.7 s | 12.7 s | 3.0 to 3.8 |

## Stored pages

Each panel with its own page cache switched on. New WordPress websites have it on from the
start in hostQ and CyberPanel; in CloudPanel and HestiaCP somebody has to switch it on.
Medians of five rounds.

### 50 visitors at once

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| CyberPanel (OpenLiteSpeed) | 5,300 | 7,060 | 9 ms | 17 ms | 4,860 to 5,600 |
| **hostQ** | 6,220 | 6,140 | 7 ms | 18 ms | 5,050 to 6,730 |
| CloudPanel | 1,310 | 1,410 | 27 ms | 47 ms | 2.8 to 1,330 |
| hostQ, before this work | 437 | 442 | 108 ms | 190 ms | 395 to 459 |
| HestiaCP | 231 | 270 | 206 ms | 284 ms | 209 to 250 |

### 200 visitors at once

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| CyberPanel (OpenLiteSpeed) | 5,310 | 6,990 | 36 ms | 63 ms | 4,130 to 5,760 |
| **hostQ** | 5,240 | 5,650 | 34 ms | 96 ms | 5,170 to 5,940 |
| hostQ, before this work | 417 | 412 | 437 ms | 611 ms | 331 to 453 |
| HestiaCP | 240 | 267 | 805 ms | 932 ms | 214 to 243 |
| CloudPanel | 37.7 | 45.3 | 53 ms | 192 ms | 12.5 to 1,310 |

### A script file (jquery.min.js), 50 at once

| Panel | Pages per second | Corrected for the processor | Half were faster than | 99% were faster than | All rounds |
|---|---|---|---|---|---|
| CyberPanel (OpenLiteSpeed) | 5,770 | 7,870 | 8 ms | 16 ms | 5,520 to 6,170 |
| **hostQ** | 5,800 | 6,380 | 7 ms | 18 ms | 5,280 to 6,240 |
| hostQ, before this work | 416 | 413 | 116 ms | 158 ms | 275 to 425 |
| HestiaCP | 226 | 246 | 217 ms | 267 ms | 131 to 238 |
| CloudPanel | 195 | 237 | 245 ms | 313 ms | 181 to 209 |

"hostQ, before this work" compressed each page again for every visitor, as HestiaCP does.
Now hostQ stores the compressed page.

**CloudPanel.** Its results differ so much between rounds for one reason. It passes each
stored page from Nginx to Varnish over a new connection inside the server. Linux
remembers every connection for two minutes and on this server size has room for 8,192,
so after about ten seconds of full load the room was used up and new visitors were
dropped. With room left it reached about 1,300 pages per second. A larger server has
more room, and the limit can be raised by hand. In normal use, few websites get there.

These numbers show how much work a page costs, not how fast a website feels. More
than 200 stored pages per second is far more than a small website needs. For one visitor, the
distance to the server matters more.

## A user of its own for each website

HestiaCP, CloudPanel and CyberPanel give each website its own Linux user from the start,
so that a hacked website cannot read the others. **In hostQ this took one click and was
off in the tests above**, because each panel was tested with its usual settings. Since
then it is on for every new website. hostQ was measured both ways, 3 rounds each, corrected for the processor:

| Pages per second, made by PHP | Shared user | Own user |
|---|---|---|
| One visitor at a time | 8.4 | 8.5 |
| 10 at once | 7.8 | 7.3 |
| 50 at once | 8.2 | 8.6 |

The differences are smaller than the accuracy of the tests: the protection costs no
measurable speed.

## Why the results differ

All but CyberPanel use Nginx as the web server. What differs is the work for each visit:

- **Stored pages.** hostQ stores the compressed page and only sends it. HestiaCP
  compresses the stored page again for each visitor. CloudPanel gets it from Varnish
  over a new connection each time. CyberPanel's web server
  is too fast to be compressing each time, so it most likely stores them compressed too.
- **HestiaCP** limits PHP to the folders of the website with `open_basedir`. PHP then
  stops remembering where files are. Looking up 262 files took about 15 ms with it and
  0.9 ms without it on that server.
- **CloudPanel** is set up for larger servers: 512 MB for the database, 768 MB for
  compiled PHP and up to 250 PHP workers. With 50 visitors this server had to use swap.
- **hostQ** sizes PHP and the database for the memory of the server.

## How it was measured

- The load came from **another of the four servers over the network** with `wrk`, 1 thread,
  over HTTPS and with `Accept-Encoding: gzip`. No panel was tested by its own server.
- The order of the panels changed in every round.
- **Corrected for the processor:** shared processors are not equal. The one of the
  CyberPanel server ran at 2.0 GHz and the others at 2.5 GHz, and the speed changed by up to
  40% within minutes. So before and after each run, the same PHP program made the same
  WordPress page on each server, and the result was corrected by that speed. Both numbers
  are shown. Differences below about 10% mean nothing.
  For stored pages this correction is only an estimate, because PHP does no work there:
  uncorrected, hostQ and CyberPanel were about equal.
- In total 2,017,991 requests were counted here. None got an error page, but
  CloudPanel dropped connections as described above.
- hostQ's pages without cache were measured before its last changes, which concern only
  stored pages and files. Memory at rest was measured after them.
- In the fastest tests the server that made the load was busy too (up to about 90% of its
  processor), so hostQ and CyberPanel may be able to do a little more.

## What this does not show

- One small server size, one website without plugins, and one day.
- No mail, DNS, backups, security or ease of use. The panels differ much in features:
  HestiaCP and CyberPanel can run mail and DNS, which hostQ does not offer.
- No HTTP/2 or HTTP/3, and no Brotli.
- Tuned settings. With changes by hand, every one of these panels can be made faster.

## Repeat it

```bash
# From another server, with bench.test pointing to the tested one in /etc/hosts
wrk -t1 -c10 -d12s --timeout 30s --latency -H 'Accept-Encoding: gzip' https://bench.test/
wrk -t1 -c50 -d8s --timeout 30s --latency -H 'Accept-Encoding: gzip' https://bench.test/
```

If a number here is wrong or unfair to a panel, please open an issue on GitHub.

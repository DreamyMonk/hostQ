# Test report: hostQ, CloudPanel, HestiaCP and CyberPanel

How fast is the same WordPress website on the same small server under four hosting
panels?

| | |
|---|---|
| **Date** | 25 December 2026, 08:49 to 09:30 UTC |
| **Place** | DigitalOcean, Bangalore, India (data centre BLR1) |
| **Servers** | Four of the same kind, one for each panel: 1 shared vCPU, 1 GB of RAM |
| **Website** | WordPress 7.2 with 30 posts, over HTTPS |
| **Amount** | 6 rounds, 1,567,061 requests, none with an error page |
| **Made by** | The hostQ project itself. This is not an independent test |

## 1. Result

Pages per second, corrected for the speed of the processor
([why](#how-the-numbers-were-made)). **Bold** is best; values within 10% (memory: 5%)
count as equal.

| | hostQ | CloudPanel | HestiaCP | CyberPanel |
|---|---|---|---|---|
| PHP pages, 1 visitor | **8.8** | **8.0** | 6.5 | 7.6 |
| PHP pages, 10 at once | **7.8** | 6.3 | 5.3 | 5.8 |
| PHP pages, 50 at once | **8.6** | 4.3 | 5.7 | 5.7 |
| Stored pages, 50 at once | 6,220 | 1,300 | 220 | **7,060** |
| Stored pages, 200 at once | 6,250 | 18 ¹ | 230 | **7,230** |
| A script file, 50 at once | 5,980 | 210 | 220 | **7,830** |
| Memory used at rest (MB) | 494 | 722 | **433** | 511 |
| Lowest free memory under load (MB) | **429** | 91 | 386 | 308 |

- **PHP pages** are made new for each visit: signed-in visitors, shops, baskets.
- **Stored pages** come from the cache of the panel: everybody else.

¹ CloudPanel also reached about 1,300, until this small server had no room left for new
connections. Then it dropped visitors. A larger server has more room.

**What this means**

- **hostQ** is fastest where PHP makes the page, level with CloudPanel for a single
  visitor, and keeps the most memory free under load.
- **CyberPanel** is fastest at stored pages and files. hostQ comes second; without the
  correction, the two are about equal. Both are far faster there than a small website
  needs.
- **HestiaCP** needs the least memory at rest.
- **CloudPanel** is meant for servers with 2 GB of RAM or more.

## 2. The servers

All four were rented for testing at the same provider, in the same data centre.

| | hostQ | CloudPanel | HestiaCP | CyberPanel |
|---|---|---|---|---|
| Place | Bangalore | Bangalore | Bangalore | Bangalore |
| Processor | 1 shared vCPU, 2.0 GHz | the same | the same | the same |
| Memory, usable | 961 MB | 961 MB | 961 MB | 961 MB |
| Disk | 25 GB SSD | 25 GB SSD | 25 GB SSD | 25 GB SSD |
| System | Ubuntu 24.04.5 | Ubuntu 24.04.5 | Ubuntu 24.04.5 | Ubuntu 24.04.5 |
| Swap | 2 GB | 2 GB | 1 GB | 1 GB |
| Most swap used in the tests | 0 MB | 303 MB | 0 MB | 0 MB |
| Speed of the processor ² | 92% | 95% | 100% | 78% |

² Shared processors are not equally fast, even in servers of the same kind. This is how
fast each one ran the same PHP program, compared with the fastest of the four.

## 3. The software

| | hostQ | CloudPanel | HestiaCP | CyberPanel |
|---|---|---|---|---|
| Panel | code of v0.20.0 (beta) | 2.5.4 | 1.10.11 | 3.0 build 22 |
| Web server | Nginx 1.24.0 | Nginx 1.30.9 | Nginx 1.31.11 | OpenLiteSpeed 2.5.8 |
| Page cache | Nginx | Varnish 7.5.0 | Nginx | LiteSpeed Cache plugin |
| PHP | 8.4.28 | 8.4.29 | 8.4.29 | 8.4.29 |
| MariaDB | 12.3.4 | 10.11.14 | 12.3.4 | 10.11.20 |
| Installed | as usual | as usual | without Apache, mail, DNS and FTP | minimal mode |

The panels were used as their installers set them up. Only their own page cache was
switched on for the stored pages, and off for the PHP pages. Two of them use a small
WordPress plugin for that: hostQ its own, CyberPanel the one of LiteSpeed. The installer of
hostQ also divides the memory between PHP, the database and Nginx. On the hostQ server
there were three small test websites and a copy of the tested one.

**The website** was the same everywhere: WordPress 7.2 with 30 posts, 5 pages and the two
plugins that come with it, both off. The front page had the same size on all four, about
140 KB before compression.

## 4. How it was tested

| Time (UTC) | Step |
|---|---|
| 08:43 | All four servers restarted |
| 5 quiet minutes later | Memory at rest measured |
| 08:49 to 09:03 | Stored pages and the script file, 6 rounds |
| 09:18 to 09:30 | PHP pages, 6 rounds |

- **Where the visitors came from:** always from one of the other three servers, in turn,
  so every panel was tested by all three. They are about 0.5 to 1 millisecond apart.
  Real visitors are further away, which adds the same time for every panel.
- **What one test was:** the program `wrk` opened 1 to 200 connections and asked for the
  page again and again for 6 to 12 seconds.

### How the numbers were made

- Each number is the median of six rounds.
- **Corrected for the processor:** before and after each test, the tested server ran the
  same PHP program, and the result was corrected by that speed. For stored pages this is
  only an estimate, because PHP has little to do with them.
- The numbers without the correction are [at the end](#6-all-numbers).

## 5. What this test cannot tell

- hostQ was improved with tests like these. Nobody tuned the other panels for them.
- It is one website on one kind of small server, in one place, on one day. A shop, many
  plugins or a larger server can give another order.
- The servers that played the visitors had one processor too. At more than 5,000 pages per
  second they were busy as well, so small differences there mean little.
- **Not measured:** mail, DNS, backups, security, ease of use, HTTP/3. HestiaCP and
  CyberPanel can run mail and DNS, which hostQ does not offer.

## 6. All numbers

<details>
<summary>Measured, corrected, and the range of the six rounds</summary>

| Test | Panel | Measured | Lowest to highest | Corrected | 99% faster than |
|---|---|---|---|---|---|
| PHP pages, 1 visitor | hostQ | 8.0 | 7.2 to 8.9 | 8.8 | 173 ms |
| PHP pages, 1 visitor | CloudPanel | 7.5 | 6.9 to 8.0 | 8.0 | 184 ms |
| PHP pages, 1 visitor | HestiaCP | 6.5 | 4.9 to 7.0 | 6.5 | 221 ms |
| PHP pages, 1 visitor | CyberPanel | 5.9 | 5.4 to 6.9 | 7.6 | 237 ms |
| PHP pages, 10 at once | hostQ | 7.4 | 5.6 to 8.4 | 7.8 | 1.6 s |
| PHP pages, 10 at once | CloudPanel | 6.0 | 5.0 to 6.0 | 6.3 | 2.2 s |
| PHP pages, 10 at once | HestiaCP | 5.4 | 4.5 to 5.6 | 5.3 | 2.7 s |
| PHP pages, 10 at once | CyberPanel | 4.7 | 4.0 to 5.3 | 5.8 | 2.3 s |
| PHP pages, 50 at once | hostQ | 7.8 | 7.0 to 8.5 | 8.6 | 6.5 s |
| PHP pages, 50 at once | CloudPanel | 4.0 | 3.7 to 4.2 | 4.3 | 11.3 s |
| PHP pages, 50 at once | HestiaCP | 5.3 | 5.3 to 6.0 | 5.7 | 9.3 s |
| PHP pages, 50 at once | CyberPanel | 4.6 | 3.9 to 5.0 | 5.7 | 10.4 s |
| Stored pages, 50 at once | hostQ | 5,720 | 4,070 to 6,690 | 6,220 | 16 ms |
| Stored pages, 50 at once | CloudPanel | 1,310 | 5.9 to 1,340 | 1,300 | 47 ms |
| Stored pages, 50 at once | HestiaCP | 240 | 230 to 240 | 220 | 238 ms |
| Stored pages, 50 at once | CyberPanel | 5,350 | 1,050 to 6,050 | 7,060 | 18 ms |
| Stored pages, 200 at once | hostQ | 6,090 | 4,970 to 6,390 | 6,250 | 57 ms |
| Stored pages, 200 at once | CloudPanel | 17.9 | 1.5 to 1,300 | 17.6 | 1.6 s |
| Stored pages, 200 at once | HestiaCP | 240 | 210 to 250 | 230 | 896 ms |
| Stored pages, 200 at once | CyberPanel | 5,560 | 5,060 to 5,880 | 7,230 | 58 ms |
| A script file, 50 at once | hostQ | 5,460 | 4,560 to 6,390 | 5,980 | 38 ms |
| A script file, 50 at once | CloudPanel | 210 | 200 to 220 | 210 | 244 ms |
| A script file, 50 at once | HestiaCP | 220 | 220 to 230 | 220 | 248 ms |
| A script file, 50 at once | CyberPanel | 6,020 | 5,320 to 6,220 | 7,830 | 14 ms |

</details>

## 7. Repeat it

**On your own server, with any panel:** this measures one website on the server it runs
on, takes about two minutes and prints a table that you can post. It changes nothing,
sends nothing anywhere, and has no names or addresses in the result. Read it first, it is
[one short file](../scripts/bench.sh).

```bash
curl -fsSLO https://raw.githubusercontent.com/DreamyMonk/hostQ/main/scripts/bench.sh
sudo bash bench.sh example.com
```

Its visitors run on the same server, so compare its numbers only with others of the same
script. It says little about stored pages, for which the test below is better. We have run
it on hostQ only so far.

**As in this report:** run this from another server, with `bench.test` pointing to the tested one:

```bash
wrk -t1 -c50 -d8s --timeout 30s --latency -H 'Accept-Encoding: gzip' https://bench.test/
```

If a number here is wrong or unfair to a panel, please open an issue on GitHub.

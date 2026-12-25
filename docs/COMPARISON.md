# hostQ, CloudPanel, HestiaCP and CyberPanel compared

Pages per second on the same small server, with the same WordPress website. **Bold** is
best; values within 10% (memory: 5%) count as equal.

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

**In short**

- **hostQ** is fastest where PHP makes the page, level with CloudPanel for a single
  visitor, and keeps the most memory free under load.
- **CyberPanel** is fastest at stored pages and files. hostQ comes second; without the
  correction explained below, the two are about equal. Both are far faster there than a
  small website needs.
- **HestiaCP** needs the least memory at rest.
- **CloudPanel** is meant for servers with 2 GB of RAM or more.

## How it was measured

- **The hostQ project made these tests itself**, and hostQ was improved with tests like
  these. The other panels were used as their installers set them up, with their own page
  cache switched on for stored pages.
- **Servers:** four of the same kind in the same city on 25 December 2026: 1 shared
  vCPU, 1 GB of RAM (961 MB usable), Ubuntu 24.04.
- **Website:** WordPress 7.2, 30 posts, 5 pages, PHP 8.4, HTTPS. The front page had the
  same size on all four.
- **Load:** 6 rounds, always over the network from one of the other three servers,
  which took turns. The numbers are medians.
- **Corrected for the processor:** shared processors are not equally fast. Before and
  after each test, the tested server made the same page with the same PHP program, and
  the result was corrected by that speed. For stored pages this is only an estimate.
- **Memory:** five quiet minutes after a restart.
- 1,567,061 requests in total, none with an error page.

| Panel | Version |
|---|---|
| hostQ | beta of 25 December 2026, Nginx, MariaDB 12.3. Three more small test websites and a copy of the tested one were on this server |
| CloudPanel | 2.5.4, Nginx with Varnish 7.5, MariaDB 10.11 |
| HestiaCP | 1.10.11, Nginx without Apache, MariaDB 12.3, installed without mail, DNS and FTP |
| CyberPanel | 3.0 build 22, OpenLiteSpeed, MariaDB 10.11, minimal mode, LiteSpeed Cache plugin for stored pages |

**Not measured:** mail, DNS, backups, security, ease of use, larger servers, HTTP/3.
HestiaCP and CyberPanel can run mail and DNS, which hostQ does not offer.

<details>
<summary>All numbers, also without the correction</summary>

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

To repeat it, run this from another server, with `bench.test` pointing to the tested one:

```bash
wrk -t1 -c50 -d8s --timeout 30s --latency -H 'Accept-Encoding: gzip' https://bench.test/
```

If a number here is wrong or unfair to a panel, please open an issue on GitHub.

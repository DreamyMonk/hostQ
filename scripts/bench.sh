#!/usr/bin/env bash
# Measures how fast one website is on the server it runs on, with any panel.
#
#   sudo bash bench.sh example.com
#
# It only asks this server, never another one, sends nothing anywhere and changes
# nothing. It takes about two minutes, and the website is slower meanwhile. The
# result has no names and no addresses in it, so it can be posted as it is.
#
# The visitors run on the same server and need some of its processor. That is the
# same for every panel, but the numbers are lower than those of a test from outside.
set -u
export LC_ALL=C
SITE="${1:-}" ROUNDS="${ROUNDS:-3}" SECONDS_EACH="${SECONDS_EACH:-6}"
die() { echo "$*" >&2; exit 1; }
[[ "$SITE" =~ ^[A-Za-z0-9][A-Za-z0-9.-]*$ ]] || die "Usage: sudo bash bench.sh example.com"
[[ "$ROUNDS" =~ ^[1-9]$ && "$SECONDS_EACH" =~ ^([1-9]|1[0-9]|20)$ ]] || die "ROUNDS is 1 to 9, SECONDS_EACH 1 to 20."
command -v curl >/dev/null || die "curl is missing."
curl --help all 2>/dev/null | grep -q -- --parallel-immediate || die "This needs curl 7.68 or newer."
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"; [[ -z "${WATCH:-}" ]] || kill "$WATCH" 2>/dev/null' EXIT

# Everything goes to this server, whatever the name service says. A cookie that
# WordPress uses for people who are signed in keeps stored pages away. It is not
# a valid one, so nobody is signed in.
FRESH="wordpress_logged_in_bench=bench"
visit() { # visit COOKIE PAGES AT_ONCE: one line for each page
  local args=(-sk --compressed --max-time 60 --noproxy "*" --connect-to "::$HERE:" -A "Mozilla/5.0 hostq-bench" -o /dev/null -w '%{http_code} %{time_total}\n')
  [[ -z "$1" ]] || args+=(-b "$1")
  (($3 == 1)) || args+=(--parallel --parallel-immediate --parallel-max "$3")
  curl "${args[@]}" "$URL#[1-$2]" 2>/dev/null
}
now() { date +%s%N; }

# A web server shows some page for names that it does not know. That is not the
# website, unless the certificate has its name.
page() { curl -sk --max-time 30 --noproxy "*" --connect-to "::$2:" "$1" | sha256sum; }
known() { # known ADDRESS URL
  [[ "$2" != https:* ]] || ! openssl s_client -connect "$1:443" -servername "$SITE" </dev/null 2>/dev/null |
    openssl x509 -noout -checkhost "$SITE" 2>/dev/null | grep -q 'does match' || return 0
  [[ "$(page "$2" "$1")" != "$(page "${2%%:*}://no-website-$RANDOM$RANDOM.invalid/" "$1")" ]]
}

# Some panels let a website listen only on the public address of the server.
URL="" HERE="" code=""
for address in 127.0.0.1 $(hostname -I 2>/dev/null); do
  [[ "$address" != *:* ]] || address="[$address]"
  for try in "https://$SITE/" "http://$SITE/"; do
    code="$(curl -sk --max-time 30 --noproxy "*" --connect-to "::$address:" -o /dev/null -w '%{http_code}' "$try")"
    [[ "$code" == 200 ]] && known "$address" "$try" && { URL="$try" HERE="$address"; break 2; }
  done
done
[[ -n "$URL" ]] || die "$SITE is not a website on this server, or it does not answer with a page (last answer: ${code:-none}). Use the name that visitors end up on, for example with www."

speed() { # speed COOKIE AT_ONCE -> pages in a second, failed pages, time of the slowest in a hundred
  local pages=$(($2 > 4 ? $2 : 4)) start took
  while :; do # enough pages for the time that one round should take
    start="$(now)"; visit "$1" "$pages" "$2" > "$TMP/out"; took=$((($(now) - start) / 1000000 + 1))
    ((took * 2 >= SECONDS_EACH * 1000 || pages >= 200000)) && break
    pages=$((pages * SECONDS_EACH * 1000 / took)); ((pages <= 200000)) || pages=200000
  done
  sort -k2,2n "$TMP/out" | awk -v ms="$took" '{t[NR]=$2; if ($1 != 200) bad++} END {if (!NR) {print "0 0 0"; exit} i=int(NR*0.99); if (i<1) i=1; printf "%.1f %d %d\n", (NR-bad)*1000/ms, bad, t[i]*1000}'
}
median() { sort -n | awk '{v[NR]=$1} END {print v[int((NR+1)/2)]}'; }
free_mb() { awk '/^MemAvailable/ {print int($2/1024)}' /proc/meminfo; }

panel="unknown"
[[ ! -x /usr/local/bin/hostq-panel ]] || panel="hostQ $(hostq version 2>/dev/null | head -n1)"
[[ ! -d /usr/local/hestia ]] || panel="HestiaCP"
[[ ! -d /home/clp ]] || panel="CloudPanel"
[[ ! -d /usr/local/CyberCP ]] || panel="CyberPanel"
command -v mpn >/dev/null && panel="Mini Panel"
[[ ! -d /usr/local/directadmin ]] || panel="DirectAdmin"
[[ ! -d /usr/local/cpanel ]] || panel="cPanel"
system="$(. /etc/os-release 2>/dev/null; echo "${PRETTY_NAME:-Linux}")"
load="$(cut -d' ' -f1 /proc/loadavg)"

echo "Measuring for about two minutes. Better at a quiet time." >&2
rest="$(free_mb)"
start="$(now)"; head -c 300000000 /dev/zero | sha256sum >/dev/null; cpu=$((($(now) - start) / 1000000))
(while :; do free_mb; sleep 0.5; done) > "$TMP/free" & WATCH=$!
visit "" 20 1 >/dev/null # fills the page cache, if there is one

declare -A all
names=("Pages made by PHP, 1 visitor" "Pages made by PHP, 10 at once" "Pages made by PHP, 50 at once" "Usual visitors, 50 at once ¹")
for ((round = 1; round <= ROUNDS; round++)); do
  i=0
  for test in "$FRESH 1" "$FRESH 10" "$FRESH 50" "- 50"; do
    read -r cookie many <<<"$test"; [[ "$cookie" != - ]] || cookie=""
    echo "Round $round of $ROUNDS: ${names[i]}" >&2
    all[$i]+="$(speed "$cookie" "$many")"$'\n'
    i=$((i + 1))
  done
done
kill "$WATCH" 2>/dev/null; wait "$WATCH" 2>/dev/null; WATCH=""

echo
echo "| Test | Pages per second | 99 of 100 were faster than | Failed |"
echo "|---|---|---|---|"
for i in 0 1 2 3; do
  col() { printf '%s' "${all[$i]}" | awk -v c="$1" 'NF {print $c}'; }
  echo "| ${names[i]} | $(col 1 | median) | $(col 3 | median) ms | $(col 2 | awk '{s+=$1} END {print s+0}') |"
done
echo
echo "- Panel: $panel"
echo "- Server: $system, $(nproc) CPU, $(awk '/^MemTotal/ {print int($2/1024)}' /proc/meminfo) MB of memory"
echo "- Free memory: $rest MB before, $(sort -n "$TMP/free" | head -n1) MB at the lowest"
echo "- Processor: $cpu ms for a fixed calculation (less is faster). Load before: $load"
echo "- Middle value of $ROUNDS round(s), visitors on the same server, ${URL%%:*}"
echo
echo "¹ This row shows whether a page cache works. It cannot show which panel is fastest"
echo "at stored pages: this test itself reaches only about a thousand in a second."
awk -v p="$(printf '%s' "${all[1]}" | awk 'NF {print $1}' | median)" -v u="$(printf '%s' "${all[3]}" | awk 'NF {print $1}' | median)" 'BEGIN {exit !(u < 2*p)}' &&
  echo "Both kinds of pages were about equally fast here: either this website has no page cache, or the cache also answered the first three rows."
for i in 0 1 2 3; do
  if printf '%s' "${all[$i]}" | awk 'NF {ok+=$1; bad+=$2} END {exit !(bad > 20)}'; then
    echo "Many pages failed, so these numbers say nothing. Perhaps a firewall or an attack filter refuses so many visits from one address. Turn it off for the test, and on again afterwards."
    break
  fi
done
exit 0

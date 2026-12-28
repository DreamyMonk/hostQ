#!/bin/bash
# Checks a server on which hostQ was just installed. It changes nothing.
set -uo pipefail
bad=0
check() { # name, command...
  local name="$1"; shift
  if "$@" >/tmp/hostq-check 2>&1; then echo "[ok]   $name"; else echo "[bad]  $name"; tail -n 5 /tmp/hostq-check; bad=1; fi
}

cron=cron; pma=/usr/share/phpmyadmin; dot=.
if [[ -x /usr/bin/dnf && ! -e /etc/debian_version ]]; then cron=crond; pma=/usr/share/phpMyAdmin; dot=""; fi
for unit in hostq-panel nginx mariadb "$cron"; do check "$unit runs" systemctl is-active --quiet "$unit"; done
for v in 8.2 8.3 8.4 8.5; do check "PHP $v is installed" "php${v/./$dot}" -v; done
check "the panel answers" bash -c 'curl -fsSk -m 20 https://127.0.0.1:8090/login | grep -q "<h1>Sign in</h1>"'
check "the panel asks who you are" bash -c '[[ "$(curl -sk -m 20 -o /dev/null -w "%{http_code}" https://127.0.0.1:8090/sites)" == 303 ]]'
check "the public part is not root" bash -c 'ps -eo user:32,args | grep -v grep | grep -q "^hostq-web .*hostq-front"'
check "Nginx and PHP accept their settings" hostq validate
check "WP-CLI is there" test -x /usr/local/bin/wp
check "phpMyAdmin is there" test -d "$pma"
if [[ -n "$dot" ]]; then check "the firewall is on" bash -c 'LC_ALL=C ufw status | grep -q "^Status: active"'
else check "the firewall is on" firewall-cmd --state; fi
check "MariaDB answers only here" bash -c '! ss -Hltn "sport = :3306" | grep -vE "127\.0\.0\.1:|\[::1\]:"'
[[ "$bad" == 0 ]] || journalctl -u hostq-panel -n 25 --no-pager -o short-precise | grep -vi password
exit "$bad"

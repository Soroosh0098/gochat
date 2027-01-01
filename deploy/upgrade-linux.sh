#!/usr/bin/env bash
# Upgrade an existing v0.4+ native installation without changing proxy or unit configuration.
# Usage: sudo bash deploy/upgrade-linux.sh path/to/gochat expected_sha256 [health_url] [data_dir]
set -euo pipefail
umask 077
if [[ $# -lt 2 || $# -gt 4 || $EUID -ne 0 ]]; then
  echo 'Usage (root): upgrade-linux.sh new_binary sha256 [health_url] [data_dir]' >&2; exit 2
fi
new="$(realpath -- "$1")"
sum="$2"
health="${3:-http://127.0.0.1:8080/healthz}"
data="${4:-/var/lib/gochat}"
target=/usr/local/lib/gochat/gochat
unit=gochat.service
[[ "$sum" =~ ^[0-9a-f]{64}$ ]]
[[ -f "$new" && ! -L "$target" && -f "$target" && -d "$data" ]]
[[ "$(sha256sum "$new" | awk '{print $1}')" == "$sum" ]]
[[ "$("$target" version)" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
version="$("$new" version)"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
systemctl is-active --quiet "$unit"
curl -fsS --connect-timeout 3 --max-time 8 "$health" >/dev/null
install -d -m 700 /var/backups/gochat
backup="$(mktemp -d /var/backups/gochat/upgrade.XXXXXX)"
cp -p -- "$target" "$backup/gochat"
stage="$(mktemp /usr/local/lib/gochat/.upgrade.XXXXXX)"
install -m 755 -o root -g root "$new" "$stage"
stopped=0
replaced=0
complete=0
rollback(){
  rc=$?
  if [[ "$complete" != 1 && "$stopped" == 1 ]]; then
    systemctl stop "$unit" || true
    if [[ "$replaced" == 1 ]]; then
      install -m 755 -o root -g root "$backup/gochat" "$target.rollback"
      mv -fT -- "$target.rollback" "$target"
    fi
    systemctl start "$unit" || echo 'Manual recovery required' >&2
    echo "Previous executable restored; database preserved. Backup: $backup" >&2
  fi
  rm -f -- "$stage"
  return "$rc"
}
trap rollback EXIT
stopped=1
systemctl stop "$unit"
! systemctl is-active --quiet "$unit"
"$target" backup --data-dir "$data" --out "$backup/gochat.sqlite"
"$target" verify-backup --from "$backup/gochat.sqlite"
mv -fT -- "$stage" "$target"
replaced=1
systemctl start "$unit"
for i in $(seq 1 20); do
  if curl -fsS --connect-timeout 2 --max-time 4 "$health" 2>/dev/null | grep -Fq "\"version\":\"$version\""; then
    complete=1
    echo "Installed GoChat $version; verified backup at $backup"
    exit 0
  fi
  sleep 2
done
echo 'New version failed its health check' >&2
exit 1

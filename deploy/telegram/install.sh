#!/usr/bin/env bash
set -euo pipefail

if [[ $(id -u) -ne 0 ]]; then
  echo 'Run this installer as root.' >&2
  exit 1
fi

repo_root=$(cd -- "$(dirname -- "$0")/../.." && pwd)
binary="${1-}"
credential=/etc/vaultdash/telegram-api-hash.cred

if [[ -z "$binary" || ! -x "$binary" ]]; then
  echo 'Usage: install.sh /path/to/telegram-bot-api' >&2
  exit 2
fi
if [[ ! -r "$credential" ]]; then
  echo 'Provision /etc/vaultdash/telegram-api-hash.cred before installing.' >&2
  exit 2
fi
if ! command -v systemd-creds >/dev/null || ! systemd-creds decrypt --name=telegram-api-hash "$credential" - >/dev/null; then
  echo 'The committed credential cannot be decrypted with this host key.' >&2
  echo 'Provision a host-encrypted telegram-api-hash.cred before installing on another host.' >&2
  exit 2
fi

install -D -o root -g root -m 0755 "$binary" /usr/local/bin/telegram-bot-api
install -D -o root -g root -m 0755 "$repo_root/deploy/telegram/vaultdash-telegram" /usr/local/libexec/vaultdash-telegram
install -D -o root -g root -m 0644 "$repo_root/deploy/telegram/vaultdash-telegram.service" /etc/systemd/system/vaultdash-telegram.service
chmod 0600 "$credential"
install -D -o root -g root -m 0644 "$repo_root/deploy/telegram/telegram.conf" /etc/systemd/system/vaultdash-api.service.d/telegram.conf

systemd-analyze verify /etc/systemd/system/vaultdash-telegram.service
systemctl daemon-reload
systemctl enable --now vaultdash-telegram.service
for _ in {1..20}; do
  if curl --silent --output /dev/null --max-time 1 --write-out '%{http_code}' http://127.0.0.1:8081/ | grep -qx 404; then
    echo 'Local Telegram Bot API is responding on 127.0.0.1:8081.'
    systemctl restart vaultdash-api.service
    exit 0
  fi
  sleep 1
done

echo 'The Telegram Bot API did not become ready. Check journalctl -u vaultdash-telegram.service.' >&2
exit 1

# Local Telegram Bot API

The local Bot API runs on loopback port 8081. The separate upload listener defaults to 127.0.0.1:9034 and accepts only loopback or private bind addresses. Do not bind either service to a public address.

## Build

Build the official tdlib/telegram-bot-api source with CMake and Ninja, then pass its telegram-bot-api executable to install.sh.

    sudo ./deploy/telegram/install.sh /absolute/path/to/telegram-bot-api

The installer verifies the host-encrypted credential, installs the binary and systemd files, starts the local service, adds the API environment to vaultdash-api, restarts VaultDash, and probes the loopback listener. It does not switch any Bot from cloud mode.

## Credentials

telegram-api-hash.cred is encrypted with the host's systemd credential key and stays under /etc, outside the repository. On a new host, place the API hash in a root-only environment file, then create a host-specific credential without printing it:

    sudo install -d -m 0700 /etc/vaultdash
    sudo sh -c 'umask 077; sed -n "s/^TELEGRAM_API_HASH=//p" /etc/vaultdash/telegram-bot-api.env | systemd-creds encrypt --with-key=host --name=telegram-api-hash - /etc/vaultdash/telegram-api-hash.cred'

The installer reads /etc/vaultdash/telegram-api-hash.cred. Keep both the source environment file and encrypted host credential out of Git.

## Network scope

The API service binds to 127.0.0.1:8081. The upload listener binds to 127.0.0.1:9034 unless VAULTDASH_TG_UPLOAD_LISTEN is changed in the VaultDash service drop-in. To allow another machine, use a private VPN or private interface and bind to that private address. The application rejects public bind addresses and checks each caller against the key's private-IP allowlist.

## Bot migration

Starting this service leaves existing Bots on the cloud API. Switching is a separate action in TG File Management, under the Interface Management tab. Stop the Bot receiver first. Telegram's logout flow imposes a 10-minute delay before switching that Bot back to the cloud API.

# Install the server

Themis runs as one program, `themis`, with all its data in one folder. It serves the web app, the API and the devices' live connection on one port.

## Debian 13 / Ubuntu

```sh
curl -fsSL https://raw.githubusercontent.com/Cerothen/themis/main/deploy/install.sh | sudo bash
```

This installs the .deb from the latest GitHub release, creates the `themis` user and starts the `themis` systemd service. Run it again to update. Settings are in `/etc/themis/themis.yaml`, data in `/var/lib/themis`.

## Docker

```sh
curl -fsSLO https://raw.githubusercontent.com/Cerothen/themis/main/deploy/docker/compose.yaml
docker compose up -d
```

The image is `ghcr.io/cerothen/themis` (amd64, arm64, armv7). Data lives in the `/data` volume.

## Windows and other platforms

Download the zip for your platform from the [GitHub releases](https://github.com/Cerothen/themis/releases) and run:

```sh
themis serve --data-dir C:\themis-data
```

There are no macOS server builds; use Docker or build from source (`make web server`).

## HTTPS and reverse proxy

Devices talk to the server over HTTPS and a WebSocket, so it must be reachable from wherever they go (home Wi-Fi, mobile data).

- **Recommended:** put your own reverse proxy (Caddy, nginx, Traefik) with a real certificate in front, forward WebSockets, and set `publicUrl` and `trustedProxies` in the config.
- **Quick LAN setup:** set `listen.tls: self-signed`. The server makes its own certificate, and the setup code tells the app to trust it.

All settings, flags and environment variables are in [spec/server-config.md](../spec/server-config.md).

## First login

Open the server's address in a browser. The first visit asks you to create the admin account. You can also sign in through your own identity provider (OIDC) or a forward-auth proxy; see [spec/auth.md](../spec/auth.md).

The web app installs as an app (PWA) on phones and computers. Allow notifications in your personal settings to get requests and alerts on your phone.

## Backups

**Settings › Server** takes backups daily or weekly and can encrypt them with a passphrase. `themis backup` writes one by hand and `themis restore --force <file>` puts it back with the server stopped (set `THEMIS_BACKUP_PASSPHRASE` for an encrypted one). A backup holds the keys devices trust: keep a copy somewhere else, and set a passphrase.

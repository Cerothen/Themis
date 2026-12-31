# Install the server

You need a computer that is always on: a small home server, a NAS with Docker, a Raspberry Pi 4 or better, or a rented server. Themis is light; a family needs little memory and a few gigabytes of disk.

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

There are no macOS server builds; use Docker or build from source (`make`).

## HTTPS and reverse proxy

Devices talk to the server over HTTPS and a WebSocket, so it must be reachable from wherever they go (home Wi-Fi, mobile data).

- **Recommended:** put your own reverse proxy (Caddy, nginx, Traefik) with a real certificate in front, forward WebSockets, and set `publicUrl` and `trustedProxies` in the config.
- **With fail2ban or CrowdSec:** count only `401` and `403`, not every `4xx`. `425 Too Early` in particular comes from the proxy itself when a browser reconnects over HTTP/3 (0-RTT) and says nothing about the visitor. Themis locks out wrong passwords by itself (`security.loginMaxFailures`).
- **Quick LAN setup:** set `listen.tls: self-signed`. The server makes its own certificate, and the setup code tells the app to trust it.

An example for Caddy, which gets a certificate by itself and forwards WebSockets:

```
themis.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

If the proxy asks people to sign in, let `/api/device/`, `/app` and `/healthz` through without it: devices use certificates of their own.

All settings, flags and environment variables are in [Configuration file](configuration.md).

## First login

Open the server's address in a browser. The first visit asks you to create the admin account, and then [the setup](getting-started.md#the-setup) helps with the first child, the apps and the first device. You can also sign in through your own identity provider (OIDC) or a forward-auth proxy; see [Sign-in](sign-in.md).

The web app installs as an app (PWA) on phones and computers. Allow notifications in your personal settings to get requests and alerts on your phone.

## Backups

**Settings › Server** takes backups daily or weekly and can encrypt them with a passphrase ([Backups](server-settings.md#backups)). A backup holds the keys devices trust: keep a copy somewhere else, and set a passphrase.

## Next

[Getting started](getting-started.md) goes from here to the first device with rules. Later versions install from the web app ([Updates](updates.md)).

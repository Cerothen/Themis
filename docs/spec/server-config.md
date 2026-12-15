# Server configuration

Core settings come from a YAML file, CLI flags or environment variables, in that order of increasing priority. Everything else (children, schedules, devices, branding) lives in the database and is edited through the API.

## Example `themis.yaml`

```yaml
dataDir: /var/lib/themis        # required; everything Themis stores goes here

listen:
  address: ":8080"
  # "proxy": plain HTTP behind the user's reverse proxy (default)
  # "self-signed": serve HTTPS with a certificate generated in dataDir/tls
  # "files": serve HTTPS with the cert/key below
  tls: proxy
  certFile: ""
  keyFile: ""

publicUrl: https://themis.example.com   # used in QR codes, APK stamping, OIDC redirects

trustedProxies:                 # only these may set X-Forwarded-* and forward-auth headers
  - 10.0.0.0/8
  - 192.168.0.0/16

auth:
  builtin:
    enabled: true
  forwardAuth:
    enabled: false
    userHeader: Remote-User
    emailHeader: Remote-Email
    groupsHeader: Remote-Groups
    nameHeader: Remote-Name
  oidc:
    enabled: false
    issuer: https://auth.example.com
    clientId: themis
    clientSecretFile: /etc/themis/oidc-secret
    scopes: [openid, profile, email, groups]
    groupsClaim: groups
  roles:                        # map IdP groups to Themis roles
    admin: [themis-admins]
    approver: [themis-parents]
    viewer: []

log:
  level: info                   # debug, info, warn, error
  format: text                  # text or json

metrics:
  enabled: false
  address: ":9090"
alerts:
  silentMinutes: 60      # tell admins when a tablet is not heard from this long; 0 = off
```

Silent tablets: every minute the server looks for tablets with no check-in or live connection for `alerts.silentMinutes`. Each one is marked (`silentSince` on the device), logged as `device.silent`, sent to the web app as an event and to admins as a Web Push, once. When it is heard from again the mark is cleared and `device.back` follows the same way. Tablets check in at least every 20 minutes, so the default leaves room for two missed check-ins.

## Flags and environment

Every key has a flag and an environment variable: `dataDir` is `--data-dir` and `THEMIS_DATA_DIR`; `auth.oidc.issuer` is `--auth-oidc-issuer` and `THEMIS_AUTH_OIDC_ISSUER`. `--config` points at the YAML file (default `/etc/themis/themis.yaml`, then `./themis.yaml`). Secrets can always be given as `...File` paths so they stay out of the process list.

Subcommands: `themis serve`, `themis migrate`, `themis user create|reset-password`, `themis backup [-o file] [--media]`, `themis restore [--force] <archive>`, `themis version`.

## Data directory

```
dataDir/
  themis.db            SQLite (WAL mode)
  tls/                 generated CA + server certificate (self-signed mode)
  secret.key           key that seals stored secrets (override PINs, WireGuard configs)
  vapid.json           Web Push keys
  apk/                 release APKs and stamped copies
  media/apks/          app library for installing on tablets
  media/screenshots/   on-demand screenshots (30-day retention)
```

## Backup and restore

A backup is one `.tar.gz`: `manifest.json` (format, server version, time), a consistent copy of the database made with `VACUUM INTO`, and every other file in the data directory. Screenshots are left out unless asked for (`--media`, or `media=true` on `GET /api/v1/system/backup`, admin only, also in Settings › Server). Backups can be taken while the server runs; schedule `themis backup` with cron or a systemd timer.

`themis restore` needs the server stopped. It refuses a data directory that already has a database unless `--force`, which moves the files already there into `<dataDir>/.before-restore-<time>/` instead of deleting them (inside the data directory, so it works when that is a Docker volume; backups skip it). A failed restore puts them back. Archive paths are checked (no absolute paths or `..`). Migrations bring an older backup up to date on the next start. Tablets keep their identity keys, so they reconnect without re-enrolling.

## Self-signed mode

On first start the server creates a small CA and a server certificate for `publicUrl`'s host plus any `listen` IPs. The web UI shows the CA fingerprint, and the enrollment QR code carries it, so the tablet's admin mode can pin and trust it without installing anything system-wide.

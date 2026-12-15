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
```

## Flags and environment

Every key has a flag and an environment variable: `dataDir` is `--data-dir` and `THEMIS_DATA_DIR`; `auth.oidc.issuer` is `--auth-oidc-issuer` and `THEMIS_AUTH_OIDC_ISSUER`. `--config` points at the YAML file (default `/etc/themis/themis.yaml`, then `./themis.yaml`). Secrets can always be given as `...File` paths so they stay out of the process list.

Subcommands: `themis serve`, `themis migrate`, `themis user create|reset-password`, `themis backup`, `themis version`.

## Data directory

```
dataDir/
  themis.db            SQLite (WAL mode)
  tls/                 generated CA + server certificate (self-signed mode)
  keys/                VAPID keys, session secret, device-signing key
  apk/                 release APKs and stamped copies
  media/screenshots/   on-demand screenshots (30-day default retention)
  backups/             scheduled snapshots
```

## Self-signed mode

On first start the server creates a small CA and a server certificate for `publicUrl`'s host plus any `listen` IPs. The web UI shows the CA fingerprint, and the enrollment QR code carries it, so the tablet's admin mode can pin and trust it without installing anything system-wide.

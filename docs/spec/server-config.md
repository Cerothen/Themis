# Server configuration

Core settings come from a YAML file, CLI flags or environment variables, in that order of increasing priority. Everything else (children, policies, devices, retention) lives in the database and is edited through the API.

## Example `themis.yaml`

```yaml
dataDir: /var/lib/themis        # required; everything Themis stores goes here

listen:
  address: ":8080"
  # "proxy": plain HTTP behind the user's reverse proxy (default)
  # "self-signed": serve HTTPS with a certificate generated in dataDir/tls (made anew at a start with less than a year left; devices trust its authority)
  # "files": serve HTTPS with the cert/key below
  tls: proxy
  certFile: ""
  keyFile: ""

publicUrl: https://themis.example.com   # used in QR codes, APK stamping, OIDC redirects

trustedProxies:                 # only these may set X-Forwarded-* and forward-auth headers
  - 10.0.0.0/8
  - 192.168.0.0/16

auth:                           # oidc and forwardAuth can be set in the web app instead (Settings › Sign-in); only one of them can be on
  builtin:
    enabled: true
  forwardAuth:
    enabled: false
    userHeader: Remote-User
    emailHeader: Remote-Email
    groupsHeader: Remote-Groups
    nameHeader: Remote-Name
    trustedProxies: []          # more addresses that may set these headers
  oidc:
    enabled: false
    issuer: https://auth.example.com
    clientId: themis
    clientSecretFile: /etc/themis/oidc-secret
    scopes: [openid, profile, email, groups]
    groupsClaim: groups
    usernameClaim: preferred_username
    emailClaim: email
    buttonLabel: Sign in with single sign-on
    autoCreateUsers: false      # create an account at first sign-in (no permissions until a group matches)
    linkByEmail: false          # link to an existing account with the same verified email
    allowedEmailDomains: []
    endSessionLogout: false     # also sign out of the identity provider

security:
  allowUntrustedCerts: false    # see auth.md
  allowPrivateFetch: false      # let the server reach private addresses (local ntfy, lists)
  loginMaxFailures: 5

log:
  level: info                   # debug, info, warn, error
  format: text                  # text or json

metrics:
  enabled: false
  address: ":9090"

alerts:
  silentMinutes: 60      # tell parents when a device is not heard from this long; 0 = off

storage:
  maxGB: 20              # screenshots and file transfers together; the oldest go first; 0 = no limit

transfers:
  maxMB: 500             # largest file sent to or fetched from a device

maps:
  tileUrl: https://tile.openstreetmap.org/{z}/{x}/{y}.png       # loaded by the browser
  searchUrl: https://nominatim.openstreetmap.org/search         # called by the server when someone searches; empty = off

updates:
  releasesUrl: https://api.github.com/repos/Cerothen/themis/releases?per_page=30   # GitHub, Gitea or Forgejo release list; empty = no updates from the web app

branding:
  name: Themis           # the product's name; Settings > Branding puts another in its place
  appPrefix: app.themis  # what the Android app's id starts with; the server adds .uid and its UUID

wake:                    # wake sleeping devices between check-ins (check-ins stay the fallback)
  unifiedPush: true      # accept UnifiedPush endpoints from devices that have a distributor app (e.g. ntfy)
  fcm:                   # your own Firebase project; off until every field is set
    credentialsFile: ""  # service-account JSON key (Firebase > Project settings > Service accounts)
    projectId: ""        # from google-services.json: project_info.project_id
    appId: ""            # client[].client_info.mobilesdk_app_id (the Android app registered with the name from Settings > Agents)
    apiKey: ""           # client[].api_key[].current_key
    senderId: ""         # project_info.project_number
```

Quiet devices: every minute the server looks for devices with no check-in or live connection for `alerts.silentMinutes`. Each is marked once (`silentSince`), logged, and sent as the `device.quiet` notification. Hearing from it again clears the mark. Sleeping devices check in rarely (after 20, 40, 80, then every 160 minutes) and announce the next time, so the count starts when that check-in was due, if that is later. A sleeping device that lost power is therefore reported after up to 160 minutes plus `alerts.silentMinutes`.

Wake-ups: a device whose screen is off may hold no live connection, so a queued command (ring, locate, screenshot, message, unlock…) would wait for its next check-in. When `wake` is set up the device registers a wake target with `PUT /api/device/v1/wake`: an FCM token if `wake.fcm` is filled in and Google Play services are present, else (or when FCM gives no token) a UnifiedPush endpoint if a distributor app is installed. The rules never suspend a distributor app in use, see [rules-and-time.md](rules-and-time.md). A device on UnifiedPush moves to FCM at the next check-in after it is set up. When a command is queued for a device with no live connection, the server sends one small high-priority message (`{"wake":1}`, no other data, kept by the push service for 3 hours, at most one every 30 seconds per device; one that comes sooner is sent later, not dropped) and the device checks in at once. A change of the rules does the same, one minute after the first change so that editing sends one push, not many. UnifiedPush messages are Web Push encrypted and signed with the server's VAPID key; FCM messages are data-only. Nothing about children or rules goes through Google or the push provider. A target the push service rejects as gone is deleted. In the web app a device shows as **asleep**, not offline (`connection` on the device), until 65 minutes after its last contact or the check-in it announced, whichever is later.

## Updates

Settings › Updates (administrators, `/api/v1/updates`) shows this version, the newest release with its notes, and installs it. An administrator chooses: off (only when asked), tell me (default, checks once a day and sends the `server.update` notification to administrators, with an Install button in browsers), or install by itself. Releases marked as a preview count from the start, because every beta release is one.

`internal/updater` reads the release list (`updates.releasesUrl`), downloads the file for this system and checks it against the release's `checksums.txt`. Only https is accepted, except from the same machine. Before an install it writes a backup; if that fails nothing is installed. Older releases are never installed, because they can't read a newer database: restore a backup with the older version instead. How the new version gets in place:

| Installed as | What happens |
|---|---|
| .deb or `install.sh` with systemd | The service can't change programs. It writes the version, and nothing else, to `/var/spool/themis-update/request`. `themis-update.path` then starts `themis-update.service` as root, which runs `themis update --requested`: it fetches that release itself, checks it, installs the package (or the program), restarts the service and reports in `/var/lib/themis-update/status.json`. `systemctl mask --now themis-update.path` turns this off |
| A program in a folder it may write to (Windows, or run by hand) | It checks that the new program starts and says the right version, replaces itself and starts again with the same arguments. The old one is deleted at the next start |
| Container | Only tells. Pull the new image and recreate the container |

`themis update [--check] [--to VERSION] [--stable]` does the same on the command line, without the backup.

A server installed before this existed gets the helper with its next .deb or run of `install.sh`. While the repository is private, the check says that there are no releases to read.

## Flags and environment

Every key has a flag and an environment variable: `dataDir` is `--data-dir` and `THEMIS_DATA_DIR`; `auth.oidc.issuer` is `--auth-oidc-issuer` and `THEMIS_AUTH_OIDC_ISSUER`. `--config` points at the YAML file (default `/etc/themis/themis.yaml`, then `./themis.yaml`). Secrets can always be given as `...File` paths so they stay out of the process list.

Subcommands: `themis serve`, `themis migrate`, `themis user create|reset-password`, `themis backup [-o file] [--media]`, `themis update [--check]`, `themis restore [--force] <archive>`, `themis demo` (fills an empty data directory with made-up data; user `demo`), `themis openapi`, `themis version`.

`GET /healthz` answers `ok` without signing in, for load balancers and containers. Settings › Server has a health card with more.

## Data directory

```
dataDir/
  themis.db            SQLite (WAL mode)
  secret.key           key that seals stored secrets
  ca/                  the certificate authority devices trust (keys sealed)
  tls/                 server certificate (self-signed mode)
  vapid.json           Web Push keys
  agents/              app packages served at /app
  lists/               fetched domain lists, by hash
  games/               custom game packages
  media/               screenshots and files on their way (24 hours)
  backups/             scheduled backups
```

## App packages

Settings › Agents holds the packages devices install and update from. The default for each system is public at `/app/{os}`; `/app` picks by the browser asking.

## Backup and restore

A backup is one `.tar.gz`: a manifest, a consistent copy of the database (`VACUUM INTO`) and the other files in the data directory, `secret.key` and `ca/` included. Screenshots and files are left out unless asked for. Take one with `themis backup` or in Settings › Server, which can also run them daily or weekly, keep a number of them, and encrypt them with a passphrase ([age](https://age-encryption.org)). **Without a passphrase, anyone holding a backup can read everything in it.**

`themis restore` needs the server stopped. For an encrypted backup set `THEMIS_BACKUP_PASSPHRASE`. It refuses a data directory that already has a database unless `--force`, which moves those files into `<dataDir>/.before-restore-<time>/` and puts them back if the restore fails. Archive paths are checked. Devices keep their certificates, so they reconnect without enrolling again.

## Self-signed mode

On first start the server creates a small CA and a server certificate for `publicUrl`'s host plus any `listen` IPs. The enrolment ticket carries its fingerprint (`tls`), so the app pins it and nothing is installed system-wide.

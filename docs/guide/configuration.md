# Configuration file

What the server must know before it starts. Everything else is set in the web app.

| Installed as | File |
| --- | --- |
| .deb, install script | `/etc/themis/themis.yaml` |
| Docker | Environment variables in `compose.yaml`, or a file at `/etc/themis/themis.yaml` in the container |
| By hand | `themis.yaml` in the folder it starts in, or `--config <file>` |

Every key can also be an environment variable or a flag, which wins over the file: `auth.oidc.issuer` is `THEMIS_AUTH_OIDC_ISSUER` and `--auth-oidc-issuer`. Restart the server after a change (`sudo systemctl restart themis`).

A usual file behind a reverse proxy:

```yaml
dataDir: /var/lib/themis
listen:
  address: ":8080"
publicUrl: https://themis.example.com
trustedProxies: [127.0.0.1]
```

## Address and TLS

| Key | Default | Meaning |
| --- | --- | --- |
| `dataDir` | none, needed | The folder for everything the server stores |
| `publicUrl` | the address the browser used | The address devices use. It goes into QR codes and app downloads, so set it |
| `listen.address` | `:8080` | Port, or address and port |
| `listen.tls` | `proxy` | `proxy`: plain HTTP behind your reverse proxy. `self-signed`: HTTPS with a certificate the server makes, which devices trust through the setup code. `files`: HTTPS with your certificate |
| `listen.certFile`, `listen.keyFile` | | Your certificate and key, for `files` |
| `trustedProxies` | | Addresses or networks of your proxy. Only these may say where a request came from |

## Auth

| Key | Default | Meaning |
| --- | --- | --- |
| `auth.builtin.enabled` | `true` | Accounts with a password |
| `auth.oidc.*` | off | Single sign-on. The same settings as under [Sign-in](sign-in.md); set here, they are locked in the web app. `clientSecretFile` reads the secret from a file |
| `auth.forwardAuth.*` | off | `enabled`, the four header names and `trustedProxies`; locked in the web app when set here |

## Security

| Key | Default | Meaning |
| --- | --- | --- |
| `security.loginMaxFailures` | `5` | Wrong passwords before an account or address has to wait |
| `security.allowPrivateFetch` | `false` | Lets the server reach addresses on your own network for block lists and notifications, such as a ntfy server at home |
| `security.allowUntrustedCerts` | `false` | Accepts devices without a certificate and lets devices accept any TLS certificate. For experiments only; the web app shows a warning |

## Alerts

`alerts.silentMinutes` (60): how long after a device should have made contact you are told. 0 turns it off. A sleeping device says when it will check in next, so the count starts then.

## Storage and transfers

`storage.maxGB` (20): room for screenshots and files; the oldest go first, 0 is no limit. `transfers.maxMB` (500): the largest file sent to or fetched from a device.

## Maps

`maps.tileUrl`: where the browser loads map pictures. `maps.searchUrl`: where the server looks up an address when somebody searches; empty turns that off. Both are OpenStreetMap to begin with.

## Updates

`updates.releasesUrl`: the list of releases that [Updates](updates.md) reads. GitHub, Gitea and Forgejo work. Empty turns updates from the web app off.

`branding.name` (`Themis`): the product's name wherever [Branding](branding.md) sets no other.

`branding.appPrefix` (`app.themis`): what the [package name of the Android app](agents.md#name-of-the-android-app) begins with. Set it before the first device; a change makes another app of it, like a change of the name.

## Waking devices

A push makes a sleeping device connect at once ([why](add-a-device.md#4-let-the-server-wake-it)). It carries nothing about children or rules.

- `wake.unifiedPush` (`true`): use a push app on the device, such as ntfy, where Firebase isn't set up or doesn't work.
- `wake.fcm.*`: your own Firebase project. Once every field is set, devices with Google Play services use it instead of a push app. In Firebase, add an Android app with the package name from **Settings › Agents** ([every server has its own](agents.md#name-of-the-android-app); after a change of the name, add another app there), and download `google-services.json` and a service account key (Project settings, Service accounts):

| Key | From |
| --- | --- |
| `credentialsFile` | Path of the service account key |
| `projectId` | `project_info.project_id` |
| `senderId` | `project_info.project_number` |
| `appId` | `client[].client_info.mobilesdk_app_id` |
| `apiKey` | `client[].api_key[].current_key` |

## Logs and health

`log.level`: `debug`, `info` (default), `warn` or `error`. `log.format`: `text` or `json`. `GET /healthz` on the normal port answers `ok` without signing in, for monitoring and load balancers. The `metrics` keys are reserved and do nothing yet.

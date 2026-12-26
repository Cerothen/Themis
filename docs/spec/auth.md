# Authentication and permissions

## People

| Way in | How | Notes |
| --- | --- | --- |
| Built-in | Username and password (argon2id) | The first visit creates the first administrator. Wrong tries lock the account or address after `security.loginMaxFailures` |
| OIDC | Authorization code with PKCE, discovery from `issuer` | Standard claims only. `autoCreateUsers`, `linkByEmail` (verified addresses), `allowedEmailDomains`, `endSessionLogout` |
| Forward auth | `Remote-User` style headers from the reverse proxy | Trusted only from `trustedProxies` and the proxies named in its own settings |

**Where it is set.** Administrators set up OIDC and forward auth under Settings › Sign-in (`/api/v1/settings/sign-in`); it takes effect at once. When the YAML file, the environment or a flag sets anything under `auth.oidc` or `auth.forwardAuth` (other than `enabled: false` alone), that block is locked: the page shows it and the API refuses changes. Only one of the two is on: saving one as enabled turns the other off in the same step, and is refused (409 `other_in_file`) when the file has the other one on. Where both are found on at the start, the file wins over the web app, else OIDC, with a warning in the log. The client secret is stored sealed and never sent back.

**An identity provider can't stop the server.** It is looked up when first needed, not at the start. A provider that is down, a wrong issuer or an unreadable `clientSecretFile` shows on the settings page and in the log, and the sign-in page says that it didn't work. A missing or extra slash in the issuer is put right, scopes that the provider doesn't list are left out, and claims missing from the ID token are read from the userinfo endpoint. Without `publicUrl` the return address is the one the browser used.

**Second step.** Built-in accounts can add an authenticator app (TOTP, `pquerna/otp`) and passkeys (WebAuthn, `go-webauthn/webauthn` and `@simplewebauthn/browser`). People from an identity provider have theirs there.

- With either, `POST /auth/login` answers `secondStep` and signs nobody in. The session remembers for ten minutes whose password was right; `POST /auth/second-step` takes a code from the app or a recovery code. Every code works once, and wrong ones count per account like wrong passwords.
- A passkey is two things already (`userVerification: required`), so `POST /auth/passkey` signs in with or without the password. It belongs to the host of `publicUrl`, or the one the browser uses; `passkeyHost` in `/auth/config` says which, and is empty without HTTPS or at an IP address.
- The first of them brings ten recovery codes and signs the other browsers out. Removing the last one ends the second step.
- Changing any of it takes the password again (`POST /me/confirm`, good for ten minutes) and never works with an access token.
- Changing the app's name (`POST /app-id`) asks for the same proof. Who signed in with OIDC goes through the provider again (`GET /auth/oidc/start?confirm=true`, sent with `prompt=login` and `max_age=0`); it counts only if the ID token's `auth_time` shows a new sign-in by the same person. Behind forward auth there is nobody to ask, so the typed UUID has to do.
- `DELETE /users/{id}/second-step` helps somebody who lost everything, under the same rule as setting their password, and so does `themis user reset-second-step`.
- App secrets are sealed, recovery codes hashed.

Sessions are kept on the server (cookie `HttpOnly`, `SameSite=Lax`, `Secure` over HTTPS). Personal settings list them and can sign the others out.

**Requests from other pages.** A request that changes something and comes with a session must come from the web app's own origin (`Sec-Fetch-Site` or `Origin`, also for the WebSocket). A reverse proxy that changes the host name must send `X-Forwarded-Host`, or `publicUrl` must be set.

**Guessing.** A try counts before the password is checked, so many at the same moment don't get past the limit. At most four passwords are checked at once, since each takes 64 MB.

**Access tokens** (`thm_…`, shown once) let scripts use the API as a bearer token. A token can hold fewer permissions than its owner, never more. One that was narrowed never has administrator powers and can't touch its owner's account (`Principal.Admin`, not `IsAdmin`). No token can make another token or change a password.

**What only administrators do**, whatever a group allows: sign-in settings, the certificate authority, the key that signs the apps, fetching a backup and changing its passphrase (a backup holds every key and password hash), other administrators.

## Permission groups

There are no roles. The permissions are listed in `shared/permissions.yaml`. A group allows or denies each of them, or leaves it unset, and is linked to children and to devices. `applies` in that file says what a permission is about:

- `child` and `device`: only the children or devices linked to the same group. The user accounts on a device go with it.
- `server`: neither.

A user has groups in order. For one child, one device or the server, the first group that is about it and has a rule for the permission decides; none means no. Administrators have every permission. In code: `CanChild`, `CanDevice` and, for "any at all" and the server, `Can` (`internal/auth`); routes about one item use `mayChild` and `mayDevice` (`internal/api/v1`). `/me` has `permissions` (held for at least one item) and `itemPermissions` (by child or device id), so that the web app offers only what will work.

Creating a child needs `children.edit` anywhere and adding a device `devices.enroll`; the new item is linked to the groups of the person who added it. The location history of a device goes with `reports.view` for a child who uses it.

**Nobody can give more than they have.** Whoever has `users.manage` can change people and groups only as far as their own rights go (`Principal.Covers`): no new rule, child, device or membership that would give somebody something that they don't have themselves, no password for somebody who may do more, and no address either, since single sign-on may find an account by it. What somebody had already may stay. This is checked on the result of a change, inside its transaction, for single saves, bulk changes and deletions (`Def.Guard` in `internal/api/crud`).

With `linkByEmail` on, people who are not administrators can't change their own address.

**What is open follows the permissions.** Live events carry ids only for those who see the item, and a socket asks every 30 seconds who it belongs to. A terminal checks `devices.terminal` for its device at every key press.

A group's `idpClaim` matches a group name from OIDC or forward auth, and membership then follows the identity provider at each sign-in.

People see only the children and devices their groups are linked to. Anything else answers 404; one that they see but may not change answers 403. Migration 00017 linked the devices and kept everyone's access from the time when groups had children only.

## Devices

Devices never use a person's credentials, so `/api/device/*` can bypass the proxy's forward auth.

- **Certificate authority.** The server has its own (`dataDir/ca`, keys sealed), shown in Settings › Server with its fingerprint, a download and "Rotate now". Rotation is cross-signed, so devices follow it by themselves.
- **Enrolment.** A single-use ticket (30 minutes) is shown as a QR code or built into the app download. The device makes a key in the Android Keystore, sends a signing request and gets a certificate for a year, renewed by itself.
- **Sessions.** The device proves its key by signing a challenge (`POST /session`) and gets a bearer token for an hour. This happens above TLS, so it works behind a reverse proxy.
- **The device checks the server too.** The ticket carries the authority's fingerprint. Every answer is signed over method, path, body, the request's nonce and the time, and the app ignores anything that doesn't check out. The child is told to tell a parent, and parents get a notice.
- **Unknown device, valid certificate:** waits under "Waiting to reconnect" until someone approves or rejects it.
- **Stop managing, Erase and Reject** revoke the certificate. **Force delete** doesn't, so a device that turns up again can ask to reconnect.
- `security.allowUntrustedCerts` (default off) accepts devices without such a certificate, and lets the app accept any TLS certificate. The answer signature is still checked. Settings shows a warning while it is on.

A device accepts as the server's identity only a leaf of the pinned CA without an extended key usage: device certificates, which name one, can't stand in for the server.

### Ticket (version 2)

`{"v":2,"server":"https://…","token":"…","ca":"<sha256>"}`, plus `"tls":"<sha256>"` when the server uses its own TLS certificate, or `"anyCert":true`. `server` is `publicUrl`, or the address the parent has open when that isn't set.

## Versions

The app and server exchange versions at every session. The server refuses apps older than its minimum (`internal/version`), and the app says "the server needs an update" below its own (`BuildConfig.MIN_SERVER`).

## Override PIN

A random 6-digit PIN per device, sealed on the server so people with `devices.pin` can show it, with a new one on request. The device holds a salted hash, so it works offline and never expires. Debug builds also accept `123456`; release builds never do.

## Outbound requests

Everything the server fetches or posts to an address someone typed (domain lists, notification services) goes through `internal/guard`: http(s) only, size limits, and no private or loopback addresses unless `security.allowPrivateFetch`. `themis serve` puts the same check on Go's default transport (`guard.Default`), so a library that brings its own requests can't get around it; with a proxy in the environment, the proxy decides instead. Wake-ups by UnifiedPush may go to a private address, since many run ntfy at home, but never to the server's own computer (`NoLocal`). The identity provider may have a private address: only administrators can name it, and at home it usually does.

# Authentication and authorisation

All human logins resolve to one internal `Guardian` with a role, so the API never depends on how someone signed in.

## Human login modes

| Mode | How it works | Notes |
| --- | --- | --- |
| Built-in | Username + password (argon2id), optional TOTP and passkeys | Always available to the first admin as break-glass, unless disabled in config |
| OIDC | Authorization code flow with PKCE, discovery from `issuer` | Standard claims only (`sub`, `email`, `name`, `groups`); works with any compliant IdP (tested with VoidAuth) |
| Forward auth | Reads `Remote-User` style headers set by the reverse proxy | Headers trusted only from `trustedProxies`; ignored otherwise |

Accounts are linked by (provider, subject). An OIDC or forward-auth user that maps to no role gets no access until an admin assigns one. Sessions are server-side (cookie, `HttpOnly`, `Secure`, `SameSite=Lax`), with CSRF protection on state-changing requests.

## Roles

| Role | Can |
| --- | --- |
| admin | Everything, including server settings, guardians and device removal |
| approver | Manage children, schedules and devices; approve time requests; view override PINs |
| viewer | Read-only dashboards and reports |

## Devices

Devices never use human auth.

1. An admin creates an enrollment token (single use, 30-minute default expiry) shown as a QR code or stamped into an APK.
2. The tablet generates a key pair in Android Keystore and calls `POST /api/device/v1/enroll` with the token and its public key.
3. The server returns a device id. Later requests are signed or use a short-lived token obtained by signing a challenge.

Because device routes use their own credentials, `/api/device/*` can bypass the proxy's forward auth.

## Override PIN

Each device has a random 6 to 8 digit PIN, stored encrypted so approvers can view it, and rotatable. The tablet holds only a salted hash, so it works offline. Each use is logged and reported.

## Which children a guardian sees

Admins see everything. Approvers and viewers see only the children linked to them (`guardian_child`, set by an admin under Settings › Accounts), and nothing when they have none. That covers children, schedules (one that applies to any of their children), child app groups, earning, reports (filtered to their children), time requests (list, decide, Web Push and live events), and tablets used by their children (assignment, default child or the latest "now" report), including commands, screenshots and live share on those tablets. Anything outside their scope answers 404.

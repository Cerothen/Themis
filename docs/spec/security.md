# Security

Themis can watch, lock and erase a family's devices. This page says what it defends against, where each defence is, and which risks are accepted. The details of sign-in and certificates are in [auth.md](auth.md). To report a hole, see [SECURITY.md](../../SECURITY.md).

## Who might attack

| Who | Wants | Must not get |
| --- | --- | --- |
| Somebody on the internet | In, or the server down | Anything but the sign-in page, `/healthz`, the app download and the devices' own sign-in |
| Somebody between a device and the server | To give a device other rules | A device that believes them |
| Another web page, open in a parent's browser | To act with the parent's session | A request that counts |
| A child on a managed device | More time, an app, freedom | Another child's data, time that nobody gave, the service's rights |
| An adult with few permissions | To see or do more | A child, device or right that isn't theirs, also in the answers' side details |
| The maker of a game package | The parent's session, the child's data, the camera | Anything outside the game's sandbox that a parent didn't allow |
| A stolen backup, token or device | Everything | More than that one thing holds |

## Choices that protect the family

- **Everything stays at home.** There is no account with the makers of Themis, no telemetry, and no service in the middle.
- **The child is told.** Screenshots and live view always show a notice, which also says when a parent hears the sound. The microphone is never sent, and the app lists what parents can see.
- **Emergency calls always work**, whatever the rules, and alert the parents.
- **Nobody is locked out for good.** A device releases its rules after a long silence of the server, the device PIN works offline, and no device erases itself over a lost server without a person confirming it there ([anti-lockout](rules-and-time.md#anti-lockout)).
- **Each family signs its own apps.** Apps in GitHub releases are unsigned on purpose. A server signs them with a key that no other has, so devices take updates from their own server only. Where an administrator asks for it, the server fetches them from the release by itself, checks them against its checksums and signs them (`updater/agents.go`).
- **Least by default.** Nobody has a permission until a group gives it, nothing is collected until a policy turns it on, and reports are deleted after a time.

## Server

| Against | Defence | In |
| --- | --- | --- |
| Guessed passwords | argon2id; tries count before the check, per account and address; four checks at once at most; a second step (TOTP, passkeys) with one-time codes | `internal/auth`, `api/v1/secondstep.go` |
| Acting without a right | Each route names its permission; strangers are refused before a body is read; one item is checked with `mayChild` or `mayDevice`; what one can't see answers 404 | `api/v1/api.go` (`gate`) |
| Giving oneself rights | Nobody can give more than they have, checked on the result of a change inside its transaction | `Principal.Covers`, `crud.Def.Guard` |
| Hints in lists, counts, reports and events | "Used by" and the usage report name only what one may see; events carry ids only to those who see the item | `crud.Known`, `api/v1/reports.go`, `internal/hub` |
| Stolen access tokens | Shown once and stored hashed; never more than the owner's rights; can't make tokens or change a sign-in | `internal/auth` |
| Other web pages | `SameSite` cookie and a check of the origin on every change and WebSocket; no framing | `internal/app/headers.go`, `internal/auth` |
| Scripts in the web app | Content Security Policy without inline scripts; pictures and files are sent with `nosniff` and a type of their own | `internal/app/headers.go` |
| Requests to the inside | Every address somebody typed goes through one guard: http(s) only, no private or loopback address, also after a redirect or a changed DNS answer, and a size limit | `internal/guard` |
| Archives | No links, absolute paths or `..`; limits on files and size after unpacking | `internal/games`, `internal/backup`, the agents |
| Apps made to break their reader | The library that reads an APK trusts its numbers, so what it would build is counted first; one that is damaged or too large is refused | `internal/release/check.go` |
| Filling memory or connections | Limits on bodies, sockets per person and messages waiting, and on what a live view keeps of changed parts; large files are streamed from the disk | `internal/hub`, `internal/live`, `internal/api` |
| A copy of the database | Secrets are sealed with a key outside of it; passwords, PINs and tokens are hashed | `internal/seal` |
| A hole in the server itself | The systemd unit has its own user, a read-only system and few system calls; the container has no shell and isn't root; updates run in a separate unit that is told a version and nothing else | `deploy/` |
| Text of database errors | Kept in the log; the answer says only that something went wrong | `api/v1/api.go` (`hideInternals`) |

## Between device and server

- A device proves itself with a key made on it, and the server with its own certificate authority, whose fingerprint came with the enrolment code. Every answer is signed over the request it belongs to, so it can't be changed, swapped or played again. This holds above TLS, also behind a proxy that opens it.
- A device that is let go of, deleted or set up again loses its open connection at once, so an old app never gets what is meant for the new one. Over that connection a device sends only pictures and sound; everything else goes through the API and its checks.
- What a device says about itself counts for that device only. The name under which its app says it is installed protects that app there and nowhere else.
- A device can speak only for itself and its own children. What it reports is limited in number, and can't be dated into the future.

## Agents

**Android.** With full control the system itself refuses to remove the app, and policy settings block safe mode, a factory reset and extra users. Only the parts that the system must call are exported. The PIN is limited to five tries a minute, together with the children's sign-ins. Only debug builds know the development PIN; releases hold release builds only. The log that every build keeps stays in the app's private storage, opens only from the admin pages or for people with `devices.logs`, and never gets PINs, passwords, tokens or phone numbers.

**Windows.** The service runs as the system; the part in a child's session has the child's rights and decides nothing. Both talk through a pipe open to that one user, and the service checks which process is at the other end. The service never starts, as the system, a program that an ordinary account could have placed or changed, reads shortcuts and icons only from local drives, and looks at the running programs itself. File management can't change the service's program or its data, nor delete a folder above them.

**iOS.** Apple's Screen Time does the enforcing, so the app holds no rights of its own.

**Games** run at an address of their own without cookies, file access or the network, except for hosts that a parent allowed. They never decide what they earn. `shared/games/probe` is a game that tries to break out, in the browser tests and on the emulator.

## Accepted risks

These are known and stay, because closing them would take away a function or isn't possible.

- **"Accept any certificate"** (`security.allowUntrustedCerts`, off by default) lets somebody in between read what a device sends and use its session for up to an hour. They still can't give it other rules. Settings warns while it is on.
- **A code typed by hand without the fingerprint** makes the device trust the first server that answers. The page says so; the QR code, USB setup and downloads carry the fingerprint.
- **A backup without a passphrase**, or the whole data folder, holds everything.
- **An enrolled device is trusted about itself.** Someone who takes the app apart on their own device can report wrong screen time or learning results for the children of that device.
- **An app backed up from a device** is what that device sends. The server checks its package name, not who signed it, so a device that was tampered with can hand over a changed app. Only a person can ask for a backup, and Android refuses such a file where the real app is installed.
- **A device holds hashes** of its PIN and its children's sign-ins, so that they work offline. Someone who gets full access to its storage can try all six-digit PINs. Each device has its own.
- **After the device PIN** the admin pages stay open for ten minutes.
- **Triggers can be imitated.** A phone's hotspot can carry the name of the home Wi-Fi, and turning a radio off ends a trigger. The guide says so, and advises an address and policy settings that keep the radios on.
- **Time nobody touches** isn't counted, so a film without sound on Android, or in a program that a child listed among Windows' games, is free after the wait. Browsers never count as games.
- **Managing files on Windows** (`devices.files.write`) happens with the rights of the system, so who has it could replace other programs there. Give it like administrator rights.
- **While the app uses a device's own debugging**, for an installation or a terminal, Android's block of debugging is lifted. It comes back at the end and ends every connection.
- **On Windows** a child whose account is an administrator can remove anything. A program can be disguised by changing its file; rules by publisher or folder are harder to fool than rules by name.
- **The app download at `/app` is public**, so that a new device can get it. It holds no secrets; an enrolment code is separate, works once and for 30 minutes.
- **A person with "Manage agents"** decides which program all devices install. Give it like administrator rights.
- **Server updates** trust the project's releases on GitHub: they are fetched over HTTPS and compared with the checksums published beside them.
- **WebRTC** isn't covered by a Content Security Policy. The host script takes it away from games.
- **A self-signed certificate** is protected for devices, which know its fingerprint, but a browser can't tell it from a false one. Use a real certificate for the web app.

## How it is checked

- `make test-security`: the attacks in `server/internal/app/security_test.go` on a running server, thousands of odd requests on every route, the race detector on what stays open, `govulncheck`, and `npm audit`. Part of CI and of every release.
- CodeQL (`.github/workflows/codeql.yml`, `security-extended`) on Go, TypeScript, Kotlin and the workflows, also with every release.
- Workflows name every action by its commit, and run with read rights except where they publish.
- `web/e2e/limited.spec.ts` uses the web app with several sets of permissions.

A new route needs its permission in the operation's metadata. `TestAccessFile` and the odd-request test find routes without one. A new kind of attack gets a test in `security_test.go`.

# Other platforms: Windows, macOS, iOS

Android is the first and primary target; Windows is the second and is built. This file explains how the Windows app works and keeps the plan for macOS and iOS. Per-feature support is in `shared/capabilities/capabilities.yaml` (`ios`, `windows`, `macos`).

## Phones as well as tablets

The agent may run on Android phones (and later iPhones), not just tablets. Every screen in the app, the earning games included, lays itself out for the space it gets, from a small portrait phone to a large landscape tablet, without scrolling inside a game.

## What stays the same everywhere

- One child, one time pool, whichever device or computer they use. A user account of the computer or tablet can have a child linked to it; another child can always sign in instead.
- Devices enroll with the same token flow, key and certificate, and talk to the same `/api/device/v1` API and WebSocket.
- Every agent reports the accounts of its device (`users` in the status: a key that is never reused, name, kind, whether it is managed). The web app links a child and an app list to each. On Android each account is enrolled as a device of its own under its parent ([device-onboarding.md](device-onboarding.md#user-accounts-on-a-device)); on Windows and macOS one privileged agent serves every account and gets the links in its bundle (`device.accounts`).
- Rules bundles, ledger events and check-in intervals are platform-neutral JSON. The device's `os` field picks which capability column applies.
- Rules behaviour is pinned by shared conformance fixtures (`shared/fixtures/bundle-v2/`, inputs and expected decisions as JSON) that every agent implementation must pass.

## Windows

`agents/windows` is one Go program, `app-setup.exe`, for Windows 10 and later on 64-bit PCs.

| Part | What it does |
| --- | --- |
| `rules` | The rules engine: windows, limits, bank, apps, domains. Tested against the shared fixtures |
| `api` | The device protocol: enrolment, signed answers, sessions, the live connection |
| `core` | Everything that isn't Windows: counting time, check-ins, commands, games, the DNS filter and the child's pages. It reaches the system through the `Platform` interface only, so it runs and is tested on any computer |
| `ui` | The child's pages (Preact). Their texts come from the Android app's `strings.xml` at build time, plus `texts.yaml` for what only Windows needs |
| `win` | `Platform` for Windows: service, helper, installer |
| `fake` | `Platform` for tests, and the real server run for them |

### Service and helper

- The **service** runs as SYSTEM and holds the rules, the keys and the server connection. Its folder `%ProgramData%\Themis` opens for SYSTEM and administrators only. Windows starts it again when it stops, and in safe mode too.
- In each signed-in account the service starts a **helper** as that user, the same program, which shows the pages, sees which program is in front, and takes screenshots. A standard user can't end it: its process only allows that to SYSTEM and administrators. If it goes away anyway, the service starts it again within a second or two.
- Both talk over a named pipe with a random name, open to that user only; the service checks that the process at the other end is the one it started. The helper never decides anything. A child who controlled it could hide which program is in front, so the service also looks at the running programs itself.
- The pages are served on `127.0.0.1` by the service. A window only gets answers with the key it was opened with, any other host name is refused, and every game has an origin of its own.

### Accounts

One service serves every account of the computer, unlike Android. It reports them (key: the SID) and gets a list back in its bundle: the child linked to each, an app list, and whether the account is exempt from rules. Accounts of administrators are exempt when they are first reported, because an administrator can remove any program, this one included; the web app says so. A child needs a standard account. An account without a link uses the device's default child, or asks who is there. Another child can always sign in on the page; the account goes back to its usual child when the screen is locked.

### Time and apps

- Time counts while the account is in front, unlocked and somebody uses it: after 10 minutes without a key, the mouse or a program that keeps the screen on, it stops. A computer that sleeps doesn't count.
- When time is up, a **full-screen page** covers every monitor, on top of everything. It says why, offers earning, asking and the bank, lists the programs that are still allowed, and always has **Lock** and **Sign out**. Programs aren't closed, so nothing unsaved is lost.
- A program that a parent turned off, that used up its own limit, or that isn't on the account's app list, is closed when it starts: first politely, then by force after a few seconds. The page says what was closed and lets the child ask for it.
- Programs are named by file name or the name in their version details (renaming doesn't help), Store apps by their package family name. A software group may also hold a folder (`C:\Games\*`) or `publisher:Name`. Windows itself, sign-in, accessibility tools and Themis always run.
- AppLocker isn't used: it needs a service that Home editions only have since version 2004, and a mistake in its rules can lock everyone out.

### Web

- With **DNS filter**, the service answers the computer's DNS and points the network adapters to itself, whatever network they join. With the lockdown setting, the firewall also stops the child's account from asking other DNS servers.
- Browser policies in the child's account turn off encrypted DNS inside Chrome, Edge, Firefox, Brave, Opera and Vivaldi, and private windows unless allowed. Other browsers can be blocked with a software group.
- Web history comes from the address bar of the browser in front, read through UI Automation. It has addresses, no titles, and misses pages in the background.
- **WireGuard** uses WireGuard for Windows when it is installed; Themis doesn't bring it.

### Setting up, signing, updating

- A parent downloads the program under Add device. The server puts its address, its CA's fingerprint and a single-use ticket into it and signs it (`internal/exestamp`); or it is downloaded plain from `/app/windows` and the address and code are typed in.
- Running it asks for administrator rights once, copies it to `%ProgramFiles%\Themis`, registers the service and enrols.
- Signed with the server's own key, it is unknown to Windows, so SmartScreen says "unrecognised app" once: More info, Run anyway. Smart App Control (some new Windows 11 installs) refuses such programs until it is turned off. After setup the certificate is added to the computer's trusted publishers.
- An update is downloaded, checked against the SHA-256 and the signing certificate the server announced, and must have a valid signature by it. The service then swaps the file and restarts.
- **Removing:** from the web app, with the PIN on the computer, or by an administrator under Installed apps. All restrictions are undone first.

### Known gaps

- A standard account can change the time zone. Windows has no per-user switch for that; a change shows in the device's status.
- The computer isn't woken for a command; it gets it when it wakes. PCs with ARM processors run the program in emulation, which wasn't tried.
- A child who knows an administrator's password can remove everything.

## macOS (planned)

The same Go program with another `Platform`: a launchd daemon as root, a LaunchAgent in each session, a notarised .pkg. `rules`, `api`, `core` and `ui` stay as they are. Safari history needs a Safari Web Extension signed with an Apple developer account. Screenshots need the Screen Recording permission, approved once by an administrator.

## iOS and iPadOS

iPhones and iPads have one user, so there are no accounts to report or link.

Apple's Screen Time API (FamilyControls, ManagedSettings, DeviceActivity) is the only supported route without supervision.

- Can do: block apps and categories, schedules, time limits per software group and device, web domain blocking, earning screens inside the app.
- Can't do: screenshots, live view, browsing history, remote install or uninstall, and raw usage numbers can't leave the device (reports render on the device only).
- Needs Apple's Family Controls distribution entitlement, which Apple grants per developer team on request. Distribution would be through the App Store or TestFlight under one team, which is the main open question for a self-hosted project.
- Supervised devices (Apple Configurator, needs an erase) plus a self-hosted MDM would add app install and single-app mode later if wanted.

The Android `domain` modules stay free of Android imports, so the rules engine can move to Kotlin Multiplatform for an iOS app.

## Order after Android

1. macOS agent (same Go codebase as Windows).
2. iOS app (depends on the Apple entitlement).


## Rules every agent follows

- Banked time is never spent automatically. Near the end of a window that allows the bank, ask the child how much to use (slider, 0 to all), then draw from the bank only as time is used. See rules-and-time.md.
- Call restrictions never block emergency numbers.

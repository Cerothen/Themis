# Other platforms: iOS, Windows, macOS

Android is the first and primary target. This file keeps the plan for the other platforms so today's design doesn't block them. Per-feature support is in `shared/capabilities/capabilities.yaml` (`ios`, `windows`, `macos`); this file explains the approach behind it.

## Phones as well as tablets

The agent may run on Android phones (and later iPhones), not just tablets. Every screen in the app, the earning games included, lays itself out for the space it gets, from a small portrait phone to a large landscape tablet, without scrolling inside a game.

## What stays the same everywhere

- One child, one time pool, whichever device or computer they use. A user account of the computer or tablet can have a child linked to it; another child can always sign in instead.
- Devices enroll with the same token flow, key and certificate, and talk to the same `/api/device/v1` API and WebSocket.
- Every agent reports the accounts of its device (`users` in the status: a key that is never reused, name, kind, whether it is managed). The web app links a child and an app list to each. On Android each account is enrolled as a device of its own under its parent ([device-onboarding.md](device-onboarding.md#user-accounts-on-a-device)); on Windows and macOS one privileged agent serves every account and gets the links in its bundle.
- Rules bundles, ledger events and check-in intervals are platform-neutral JSON. The device's `os` field picks which capability column applies.
- Rules behaviour is pinned by shared conformance fixtures (`shared/fixtures/bundle-v2/`, inputs and expected decisions as JSON) that every agent implementation must pass.

## Windows and macOS: one desktop agent in Go

| Part | Windows | macOS |
| --- | --- | --- |
| Privileged part | Windows service running as SYSTEM | launchd daemon running as root |
| Per-user part | Tray agent in each signed-in session | LaunchAgent in each GUI session (menu bar item) |
| Install | Signed MSI | Signed, notarised .pkg |
| Requirement | Child uses a standard (non-admin) account | Child uses a standard account |

Go is the planned language: the server's rules engine and API client are Go packages the agent can share, it cross-compiles to both platforms, and `kardianos/service` plus `golang.org/x/sys` cover service setup. The per-user part talks to the privileged part over a local named pipe (Windows) or Unix socket (macOS).

### Time limits

- The per-user agent samples the foreground app every few seconds (foreground window process on Windows, frontmost application on macOS) and reports session lock, unlock and idle.
- The privileged part runs the rules engine and enforces: warnings at 10, 5 and 1 minutes, then locks the session or signs the child out when time is up. Blocked apps are closed as soon as they start; Windows can also use AppLocker for hard blocks, with rules for each account, which is how an account's app list is enforced; before Windows 10 version 2004 the Home edition ignores them, and the agent closes the apps instead. Windows itself, sign-in and the agent are always allowed.
- Schedules use the computer's time zone. Standard accounts can't change the clock, and usage is measured on a monotonic clock anyway.
- Earning time works the same way, with the same HTML games in the system's web view ([game-packages.md](game-packages.md)).

### Browsing history

| Approach | Covers | Notes |
| --- | --- | --- |
| Browser extension (main) | Full URLs and titles in Chrome, Edge, Firefox | Force-installed by policy: registry policies on Windows, managed preferences on macOS, `policies.json` for Firefox. Policies also disable private browsing and block other browsers. Chrome and Edge only force-install extensions from their stores on unmanaged machines, so the extension is published there |
| Safari Web Extension (macOS) | Safari | Must be built and signed with an Apple developer account |
| DNS (supplement) | Domains for every app | Local DNS proxy in the service, or DNS pointed at a self-hosted resolver |

### Screenshots and live view

Windows: captured by the per-user agent, no prompt. macOS: needs the Screen Recording permission approved once by an admin (it cannot be pre-granted without MDM). The child is notified either way.

## iOS and iPadOS

iPhones and iPads have one user, so there are no accounts to report or link.

Apple's Screen Time API (FamilyControls, ManagedSettings, DeviceActivity) is the only supported route without supervision.

- Can do: block apps and categories, schedules, time limits per software group and device, web domain blocking, earning screens inside the app.
- Can't do: screenshots, live view, browsing history, remote install or uninstall, and raw usage numbers can't leave the device (reports render on the device only).
- Needs Apple's Family Controls distribution entitlement, which Apple grants per developer team on request. Distribution would be through the App Store or TestFlight under one team, which is the main open question for a self-hosted project.
- Supervised devices (Apple Configurator, needs an erase) plus a self-hosted MDM would add app install and single-app mode later if wanted.

The Android `domain` modules stay free of Android imports, so the rules engine can move to Kotlin Multiplatform for an iOS app.

## Order after Android

1. Windows agent (largest gain: full time limits and browsing history).
2. macOS agent (same Go codebase).
3. iOS app (depends on the Apple entitlement).


## Rules every agent follows

- Banked time is never spent automatically. Near the end of a window that allows the bank, ask the child how much to use (slider, 0 to all), then draw from the bank only as time is used. See rules-and-time.md.
- Call restrictions never block emergency numbers.

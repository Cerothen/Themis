# Themis spec

Themis is self-hosted parental control for Android tablets and phones: a Go server, a React PWA admin console, and a Kotlin device agent. This folder is the design spec that the code follows. Change the spec in the same commit as any code that departs from it.

| Document | Covers |
| --- | --- |
| [architecture.md](architecture.md) | Components, repo layout, libraries, how the parts talk |
| [server-config.md](server-config.md) | YAML file, CLI flags, data directory, TLS |
| [auth.md](auth.md) | Sign-in, permission groups, device certificates, override PIN |
| [security.md](security.md) | What is defended against, where, and which risks are accepted |
| [data-model.md](data-model.md) | Entities and their relationships |
| [api.md](api.md) | Map of the REST and WebSocket API, conventions, commands |
| [rules-and-time.md](rules-and-time.md) | Policies, how a value is found, schedules, time, offline, anti-lockout |
| [earning.md](earning.md) | Earning time, the built-in games and what a round pays |
| [device-onboarding.md](device-onboarding.md) | Control types, Device Owner promotion, WebUSB wizard, preconfigured APKs |
| [branding.md](branding.md) | The look all apps share, and what a server can replace |
| [web-ui.md](web-ui.md) | Pages, editors, device window, component kit, translations |
| [versioning.md](versioning.md) | Version format and branches |
| [platforms.md](platforms.md) | Windows and iOS apps, plan for macOS |
| [custom-games.md](custom-games.md) | How games are stored, delivered, sandboxed and replayed |
| [../../shared/capabilities/](../../shared/capabilities/) | Machine-readable capability matrix |

## Decisions log

| Topic | Decision |
| --- | --- |
| Server language | Go |
| License | Apache 2.0 |
| Main control tier | Device Owner set over ADB without a factory reset; lower tiers chosen at onboarding |
| Android range | App min SDK 26 (Android 8.0); every feature labelled with tier and version support |
| Rules | Three tiers: children and devices, ordered policies, reusable groups. The first policy that sets a value wins |
| Limits | Belong to the child. A device has a default child or asks who is using it |
| Time zone | Schedules run in the device's current time zone |
| Push | Check-in every 5 min with the screen on; asleep after 20, 40, 80, then every 160 min (every 30 without push); WebSocket while the screen is on. Optional wake-ups by UnifiedPush or your own Firebase project |
| Screen | Screenshots on demand only, plus live view; the child is always told |
| Lost server | Restrictions lift after 90 days without contact (a setting) |
| Device identity | The server's own certificate authority; both sides check each other above TLS |
| Languages | English, French, German, Italian |
| Retention | Set per kind of data |
| Branding | Product name Themis; name, logo, wordmark, color, background and sign-in text can be changed in Settings › Branding |
| Platforms | Android first and primary. Windows built, iOS written but untried, macOS planned (platforms.md), tracked in the capability matrix |
| Packaging | Linux and Windows binaries, .deb, Docker image, curl \| bash installer, hardened systemd unit |

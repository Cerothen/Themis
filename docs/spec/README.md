# Themis spec

Themis is self-hosted parental control for Android tablets: a Go server, a React PWA admin console, and a Kotlin device agent. This folder is the design spec that the code follows. Change the spec in the same commit as any code that departs from it.

| Document | Covers |
| --- | --- |
| [architecture.md](architecture.md) | Components, repo layout, libraries, how the parts talk |
| [server-config.md](server-config.md) | YAML file, CLI flags, data directory, TLS |
| [auth.md](auth.md) | Forward auth, OIDC, built-in accounts, device credentials, roles |
| [data-model.md](data-model.md) | Entities and their relationships |
| [api.md](api.md) | REST and WebSocket outline, OpenAPI conventions |
| [rules-and-time.md](rules-and-time.md) | Schedules, modes, time pools, offline sync, override PIN |
| [earning.md](earning.md) | Earning-time minigames and question generation |
| [device-onboarding.md](device-onboarding.md) | Control types, Device Owner promotion, WebUSB wizard, preconfigured APKs |
| [web-ui.md](web-ui.md) | Shell, component kit, settings tree format, theming |
| [versioning.md](versioning.md) | Version format and branches |
| [platforms.md](platforms.md) | Plan for iOS, Windows and macOS after Android |
| [../../shared/capabilities/](../../shared/capabilities/) | Machine-readable capability matrix |

## Scope by build step

1. Spec and capability matrix (this folder).
2. Server and admin shell.
3. Android agent MVP on Device Owner, including onboarding.
4. Earning time, remote actions (install, update, screenshots, live share), browser history, "Ask for more time", lower control types.

After Android: Windows agent, macOS agent, then iOS (see platforms.md).

## Decisions log

| Topic | Decision |
| --- | --- |
| Server language | Go |
| License | Apache 2.0 |
| Main control tier | Device Owner set over ADB without a factory reset; lower tiers chosen at onboarding |
| Android range | App min SDK 26 (Android 8.0); every feature labelled with tier and version support |
| Limits | Belong to the child. A device has a default child or asks who is using it |
| Time zone | Schedules run in the device's current time zone |
| Push | No Firebase. Check-in every 20 min screen off, 5 min screen on; WebSocket while live |
| Screen | Screenshots on demand only, plus live share; the child is always notified |
| Retention | Screenshots and browsing history: 30 days default |
| Branding | Product name Themis; all branding configurable |
| Platforms | Android first and primary. Windows, macOS and iOS planned (platforms.md), tracked in the capability matrix |
| Packaging | Linux, Windows, macOS binaries, .deb, Docker image, curl \| bash installer, hardened systemd unit |
